// Package api implements the panel's HTTP API and serves the web UI.
package api

import (
	"crypto/ecdh"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/xray-protect/xray-protect/panel/internal/corex"
	"github.com/xray-protect/xray-protect/panel/internal/links"
	"github.com/xray-protect/xray-protect/panel/internal/store"
	"github.com/xray-protect/xray-protect/panel/web"
)

// PanelVersion is injected at build time via -ldflags "-X .../api.PanelVersion=vX.Y.Z".
var PanelVersion = "0.1.0"

type Server struct {
	st   *store.Store
	core *corex.Core
	ring *corex.LogRing
	mux  *http.ServeMux

	mu         sync.Mutex
	loginFails map[string]*loginState
}

type loginState struct {
	fails  int
	locked time.Time
}

func New(st *store.Store, core *corex.Core, ring *corex.LogRing) *Server {
	s := &Server{st: st, core: core, ring: ring, mux: http.NewServeMux(), loginFails: map[string]*loginState{}}
	s.routes()
	return s
}

func (s *Server) routes() {
	m := s.mux
	m.HandleFunc("GET /api/setup", s.handleSetupStatus)
	m.HandleFunc("POST /api/setup", s.handleSetup)
	m.HandleFunc("POST /api/login", s.handleLogin)
	m.HandleFunc("POST /api/logout", s.handleLogout)
	m.HandleFunc("GET /api/session", s.handleSession)
	m.HandleFunc("GET /api/dashboard", s.handleDashboard)
	m.HandleFunc("GET /api/inbounds", s.handleInboundsList)
	m.HandleFunc("POST /api/inbounds", s.handleInboundCreate)
	m.HandleFunc("PUT /api/inbounds/{tag}", s.handleInboundUpdate)
	m.HandleFunc("DELETE /api/inbounds/{tag}", s.handleInboundDelete)
	m.HandleFunc("GET /api/inbounds/{tag}/links", s.handleInboundLinks)
	m.HandleFunc("GET /api/generate", s.handleGenerate)
	m.HandleFunc("GET /api/import", s.handleImportGet)
	m.HandleFunc("POST /api/import", s.handleImportPost)
	m.HandleFunc("DELETE /api/import", s.handleImportDelete)
	m.HandleFunc("GET /api/config", s.handleConfigGet)
	m.HandleFunc("POST /api/config", s.handleConfigSet)
	m.HandleFunc("POST /api/core/{action}", s.handleCoreAction)
	m.HandleFunc("GET /api/logs", s.handleLogs)
	m.HandleFunc("GET /api/settings", s.handleSettingsGet)
	m.HandleFunc("PUT /api/settings", s.handleSettingsPut)
	m.HandleFunc("GET /sub/{token}", s.handleSub)
	m.HandleFunc("GET /", s.handleStatic)
}

// Handler wraps the mux with auth and origin checks.
func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if strings.HasPrefix(path, "/api/") && !s.isOpenAPI(path) {
			cookie, err := r.Cookie("xp_sess")
			if err != nil || !s.st.ValidSession(cookie.Value) {
				writeErr(w, http.StatusUnauthorized, "требуется вход")
				return
			}
			if r.Method != http.MethodGet && !s.sameOrigin(r) {
				writeErr(w, http.StatusForbidden, "запрос с чужого origin")
				return
			}
		}
		s.mux.ServeHTTP(w, r)
	})
}

func (s *Server) isOpenAPI(path string) bool {
	switch path {
	case "/api/login", "/api/setup", "/api/session":
		return true
	}
	return false
}

func (s *Server) sameOrigin(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		return true
	}
	u, err := url.Parse(o)
	if err != nil {
		return false
	}
	return u.Host == r.Host
}

// --- helpers ---

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (s *Server) decode(r *http.Request, v any) error {
	body, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		return err
	}
	return json.Unmarshal(body, v)
}

func (s *Server) setSession(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     "xp_sess",
		Value:    s.st.IssueSession(),
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   30 * 24 * 3600,
	})
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// --- auth ---

func (s *Server) handleSetupStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"needed": !s.st.HasAdmin()})
}

func (s *Server) handleSetup(w http.ResponseWriter, r *http.Request) {
	if s.st.HasAdmin() {
		writeErr(w, http.StatusConflict, "настройка уже выполнена")
		return
	}
	var body struct {
		Password string `json:"password"`
	}
	if err := s.decode(r, &body); err != nil || len(body.Password) < 8 {
		writeErr(w, http.StatusBadRequest, "пароль должен содержать минимум 8 символов")
		return
	}
	hash, err := store.HashPassword(body.Password)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "ошибка хеширования")
		return
	}
	if err := s.st.Update(func(st *store.Settings) { st.AdminHash = hash }); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.ring.Add("[panel] администратор создан")
	s.setSession(w)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if !s.st.HasAdmin() {
		writeErr(w, http.StatusBadRequest, "сначала выполните первичную настройку")
		return
	}
	ip := clientIP(r)
	s.mu.Lock()
	st := s.loginFails[ip]
	if st != nil && time.Now().Before(st.locked) {
		s.mu.Unlock()
		writeErr(w, http.StatusTooManyRequests, "слишком много попыток, подождите")
		return
	}
	s.mu.Unlock()

	var body struct {
		Password string `json:"password"`
	}
	if err := s.decode(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "некорректный запрос")
		return
	}
	if !store.CheckPassword(body.Password, s.st.Get().AdminHash) {
		s.mu.Lock()
		if st == nil {
			st = &loginState{}
			s.loginFails[ip] = st
		}
		st.fails++
		if st.fails >= 5 {
			st.locked = time.Now().Add(60 * time.Second)
			st.fails = 0
		}
		s.mu.Unlock()
		time.Sleep(300 * time.Millisecond)
		writeErr(w, http.StatusUnauthorized, "неверный пароль")
		return
	}
	s.mu.Lock()
	delete(s.loginFails, ip)
	s.mu.Unlock()
	s.setSession(w)
	s.ring.Add("[panel] выполнен вход: " + ip)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: "xp_sess", Value: "", Path: "/", MaxAge: -1})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	setup := !s.st.HasAdmin()
	authed := false
	if !setup {
		if c, err := r.Cookie("xp_sess"); err == nil {
			authed = s.st.ValidSession(c.Value)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"setup": setup, "authed": authed})
}

// --- dashboard ---

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.readCfg()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	inbounds, _ := cfg["inbounds"].([]any)
	clients := 0
	for _, ib := range inbounds {
		m, _ := ib.(map[string]any)
		if set, ok := m["settings"].(map[string]any); ok {
			if cs, ok := set["clients"].([]any); ok {
				clients += len(cs)
			}
		}
	}
	traffic := s.core.Traffic()
	var totalUp, totalDown int64
	for _, t := range traffic {
		totalUp += t.Uplink
		totalDown += t.Downlink
	}
	settings := s.st.Get()
	writeJSON(w, http.StatusOK, map[string]any{
		"panel_version": PanelVersion,
		"core":          s.core.Status(),
		"traffic":       traffic,
		"total_up":      totalUp,
		"total_down":    totalDown,
		"counts":        map[string]int{"inbounds": len(inbounds), "clients": clients},
		"server_addr":   settings.ServerAddr,
		"sub_url":       "/sub/" + settings.SubToken,
	})
}

// --- config access ---

func (s *Server) readCfg() (map[string]any, error) {
	raw, err := s.st.ReadConfig()
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("конфигурация повреждена: %w", err)
	}
	return m, nil
}

func (s *Server) writeCfg(m map[string]any) error {
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	managed, err := corex.EnsureManaged(raw)
	if err != nil {
		return err
	}
	if err := corex.Validate(managed); err != nil {
		return err
	}
	return s.st.WriteConfig(managed)
}

// applyIfRunning re-applies the on-disk config when the core runs.
func (s *Server) applyIfRunning() error {
	if !s.core.Status().Running {
		return nil
	}
	raw, err := s.st.ReadConfig()
	if err != nil {
		return err
	}
	return s.core.Apply(raw)
}

// --- inbounds ---

func (s *Server) handleInboundsList(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.readCfg()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	inbounds, _ := cfg["inbounds"].([]any)
	if inbounds == nil {
		inbounds = []any{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"inbounds": inbounds})
}

func (s *Server) handleInboundCreate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Inbound map[string]any `json:"inbound"`
	}
	if err := s.decode(r, &body); err != nil || body.Inbound == nil {
		writeErr(w, http.StatusBadRequest, "некорректное тело запроса")
		return
	}
	cfg, err := s.readCfg()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	inbounds, _ := cfg["inbounds"].([]any)
	tag, _ := body.Inbound["tag"].(string)
	if tag == "" {
		writeErr(w, http.StatusBadRequest, "не указан tag")
		return
	}
	for _, ib := range inbounds {
		m, _ := ib.(map[string]any)
		if t, _ := m["tag"].(string); t == tag {
			writeErr(w, http.StatusConflict, "инбаунд с tag уже существует: "+tag)
			return
		}
	}
	if err := checkPortFree(inbounds, body.Inbound); err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	cfg["inbounds"] = append(inbounds, body.Inbound)
	if err := s.writeCfg(cfg); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.applyIfRunning(); err != nil {
		writeErr(w, http.StatusInternalServerError, "конфиг сохранён, но ядро не перезапустилось: "+err.Error())
		return
	}
	s.ring.Add("[panel] добавлен инбаунд " + tag)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleInboundUpdate(w http.ResponseWriter, r *http.Request) {
	tag := r.PathValue("tag")
	var body struct {
		Inbound map[string]any `json:"inbound"`
	}
	if err := s.decode(r, &body); err != nil || body.Inbound == nil {
		writeErr(w, http.StatusBadRequest, "некорректное тело запроса")
		return
	}
	cfg, err := s.readCfg()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	inbounds, _ := cfg["inbounds"].([]any)
	idx := -1
	for i, ib := range inbounds {
		m, _ := ib.(map[string]any)
		if t, _ := m["tag"].(string); t == tag {
			idx = i
			break
		}
	}
	if idx < 0 {
		writeErr(w, http.StatusNotFound, "инбаунд не найден: "+tag)
		return
	}
	newTag, _ := body.Inbound["tag"].(string)
	if newTag == "" {
		writeErr(w, http.StatusBadRequest, "не указан tag")
		return
	}
	if newTag != tag {
		for _, ib := range inbounds {
			m, _ := ib.(map[string]any)
			if t, _ := m["tag"].(string); t == newTag {
				writeErr(w, http.StatusConflict, "инбаунд с tag уже существует: "+newTag)
				return
			}
		}
	}
	others := append([]any{}, inbounds[:idx]...)
	others = append(others, inbounds[idx+1:]...)
	if err := checkPortFree(others, body.Inbound); err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	inbounds[idx] = body.Inbound
	cfg["inbounds"] = inbounds
	if err := s.writeCfg(cfg); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.applyIfRunning(); err != nil {
		writeErr(w, http.StatusInternalServerError, "конфиг сохранён, но ядро не перезапустилось: "+err.Error())
		return
	}
	s.ring.Add("[panel] изменён инбаунд " + tag)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleInboundDelete(w http.ResponseWriter, r *http.Request) {
	tag := r.PathValue("tag")
	cfg, err := s.readCfg()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	inbounds, _ := cfg["inbounds"].([]any)
	out := make([]any, 0, len(inbounds))
	found := false
	for _, ib := range inbounds {
		m, _ := ib.(map[string]any)
		if t, _ := m["tag"].(string); t == tag {
			found = true
			continue
		}
		out = append(out, ib)
	}
	if !found {
		writeErr(w, http.StatusNotFound, "инбаунд не найден: "+tag)
		return
	}
	cfg["inbounds"] = out
	if err := s.writeCfg(cfg); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.applyIfRunning(); err != nil {
		writeErr(w, http.StatusInternalServerError, "конфиг сохранён, но ядро не перезапустилось: "+err.Error())
		return
	}
	s.ring.Add("[panel] удалён инбаунд " + tag)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func checkPortFree(inbounds []any, candidate map[string]any) error {
	port := fmt.Sprintf("%v", candidate["port"])
	listen, _ := candidate["listen"].(string)
	for _, ib := range inbounds {
		m, _ := ib.(map[string]any)
		if fmt.Sprintf("%v", m["port"]) != port {
			continue
		}
		l, _ := m["listen"].(string)
		if l == listen {
			return fmt.Errorf("порт %s уже занят инбаундом %v", port, m["tag"])
		}
	}
	return nil
}

func (s *Server) handleInboundLinks(w http.ResponseWriter, r *http.Request) {
	tag := r.PathValue("tag")
	raw, err := s.st.ReadConfig()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	rows, err := links.Build(raw, s.st.Get().ServerAddr)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	for _, row := range rows {
		if row.Tag == tag {
			writeJSON(w, http.StatusOK, row)
			return
		}
	}
	writeJSON(w, http.StatusOK, links.InboundLinks{Tag: tag, Note: "нет клиентов для генерации ссылок"})
}

func (s *Server) handleGenerate(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("kind")
	switch kind {
	case "uuid":
		writeJSON(w, http.StatusOK, map[string]string{"value": genUUID()})
	case "password":
		writeJSON(w, http.StatusOK, map[string]string{"value": randomPassword(16)})
	case "shortid":
		writeJSON(w, http.StatusOK, map[string]string{"value": randomHex(8)})
	case "reality":
		priv, pub, err := genReality()
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"private": priv, "public": pub})
	default:
		writeErr(w, http.StatusBadRequest, "неизвестный kind")
	}
}

// --- raw config editor ---

func (s *Server) handleConfigGet(w http.ResponseWriter, r *http.Request) {
	raw, err := s.st.ReadConfig()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"config": string(raw)})
}

func (s *Server) handleConfigSet(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Config string `json:"config"`
		DryRun bool   `json:"dry_run"`
	}
	if err := s.decode(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "некорректное тело запроса")
		return
	}
	managed, err := corex.EnsureManaged([]byte(body.Config))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "некорректный JSON: "+err.Error())
		return
	}
	if err := corex.Validate(managed); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if body.DryRun {
		writeJSON(w, http.StatusOK, map[string]bool{"valid": true})
		return
	}
	if err := s.st.WriteConfig(managed); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.applyIfRunning(); err != nil {
		writeErr(w, http.StatusInternalServerError, "конфиг сохранён, но ядро не перезапустилось: "+err.Error())
		return
	}
	s.ring.Add("[panel] конфигурация применена")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// --- core lifecycle ---

func (s *Server) handleCoreAction(w http.ResponseWriter, r *http.Request) {
	switch r.PathValue("action") {
	case "start":
		if err := s.core.StartFromDisk(); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	case "stop":
		s.core.Stop()
	case "restart":
		s.core.Stop()
		if err := s.core.StartFromDisk(); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	default:
		writeErr(w, http.StatusBadRequest, "неизвестное действие")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "core": s.core.Status()})
}

// --- logs ---

func (s *Server) handleLogs(w http.ResponseWriter, r *http.Request) {
	n := 300
	fmt.Sscanf(r.URL.Query().Get("n"), "%d", &n)
	writeJSON(w, http.StatusOK, map[string]any{"lines": s.ring.Tail(n)})
}

// --- settings ---

func (s *Server) handleSettingsGet(w http.ResponseWriter, r *http.Request) {
	st := s.st.Get()
	writeJSON(w, http.StatusOK, map[string]any{
		"listen":         st.Listen,
		"server_addr":    st.ServerAddr,
		"autostart_core": st.AutostartCore,
		"loglevel":       st.LogLevel,
		"sub_token":      st.SubToken,
		"data_dir":       s.st.Dir,
		"panel_version":  PanelVersion,
	})
}

func (s *Server) handleSettingsPut(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Listen        *string `json:"listen"`
		ServerAddr    *string `json:"server_addr"`
		AutostartCore *bool   `json:"autostart_core"`
		LogLevel      *string `json:"loglevel"`
		RotateSub     *bool   `json:"rotate_sub_token"`
		CurrentPass   string  `json:"current_password"`
		NewPass       string  `json:"new_password"`
	}
	if err := s.decode(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "некорректное тело запроса")
		return
	}
	restartNote := ""
	if body.NewPass != "" {
		if len(body.NewPass) < 8 {
			writeErr(w, http.StatusBadRequest, "новый пароль должен содержать минимум 8 символов")
			return
		}
		if !store.CheckPassword(body.CurrentPass, s.st.Get().AdminHash) {
			writeErr(w, http.StatusUnauthorized, "текущий пароль неверен")
			return
		}
		hash, err := store.HashPassword(body.NewPass)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		if err := s.st.Update(func(st *store.Settings) { st.AdminHash = hash }); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		s.ring.Add("[panel] пароль администратора изменён")
	}
	if body.Listen != nil && *body.Listen != "" {
		if _, _, err := net.SplitHostPort(*body.Listen); err != nil {
			writeErr(w, http.StatusBadRequest, "некорректный адрес: "+err.Error())
			return
		}
		if err := s.st.Update(func(st *store.Settings) { st.Listen = *body.Listen }); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		restartNote = "адрес панели вступит в силу после перезапуска"
	}
	if body.ServerAddr != nil {
		if err := s.st.Update(func(st *store.Settings) { st.ServerAddr = *body.ServerAddr }); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	if body.AutostartCore != nil {
		if err := s.st.Update(func(st *store.Settings) { st.AutostartCore = *body.AutostartCore }); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	if body.RotateSub != nil && *body.RotateSub {
		token := store.RandomHex(16)
		if err := s.st.Update(func(st *store.Settings) { st.SubToken = token }); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	logLevelChanged := false
	if body.LogLevel != nil && *body.LogLevel != "" {
		lv := *body.LogLevel
		switch lv {
		case "debug", "info", "warning", "error", "none":
		default:
			writeErr(w, http.StatusBadRequest, "неизвестный уровень логирования")
			return
		}
		if err := s.st.Update(func(st *store.Settings) { st.LogLevel = lv }); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		// reflect into core config
		cfg, err := s.readCfg()
		if err == nil {
			logSec, _ := cfg["log"].(map[string]any)
			if logSec == nil {
				logSec = map[string]any{}
				cfg["log"] = logSec
			}
			if logSec["loglevel"] != lv {
				logSec["loglevel"] = lv
				if err := s.writeCfg(cfg); err == nil {
					logLevelChanged = true
				}
			}
		}
	}
	if logLevelChanged {
		if err := s.applyIfRunning(); err != nil {
			writeErr(w, http.StatusInternalServerError, "настройки сохранены, но ядро не перезапустилось: "+err.Error())
			return
		}
	}
	st := s.st.Get()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"note":        restartNote,
		"sub_url":     "/sub/" + st.SubToken,
		"listen":      st.Listen,
		"server_addr": st.ServerAddr,
		"autostart":   st.AutostartCore,
		"loglevel":    st.LogLevel,
		"sub_token":   st.SubToken,
	})
}

// --- subscription ---

func (s *Server) handleSub(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	want := s.st.Get().SubToken
	if want == "" || subtle.ConstantTimeCompare([]byte(token), []byte(want)) != 1 {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	raw, err := s.st.ReadConfig()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	lines, err := links.AllLines(raw, s.st.Get().ServerAddr)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	body := strings.Join(lines, "\n")
	encoded := base64.StdEncoding.EncodeToString([]byte(body))
	title := base64.StdEncoding.EncodeToString([]byte("Xray-protect"))
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Profile-Title", title)
	w.Header().Set("Profile-Update-Interval", "6")
	w.Header().Set("Subscription-Userinfo", fmt.Sprintf("upload=0; download=%d; total=0", s.totalTraffic()))
	io.WriteString(w, encoded)
}

func (s *Server) totalTraffic() int64 {
	var total int64
	for _, t := range s.core.Traffic() {
		total += t.Uplink + t.Downlink
	}
	return total
}

// --- static ---

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/")
	if name == "" {
		name = "index.html"
	}
	switch name {
	case "index.html", "app.js", "style.css", "manifest.webmanifest", "sw.js",
		"icon-192.png", "icon-512.png", "icon-180.png":
	default:
		http.NotFound(w, r)
		return
	}
	data, err := fs.ReadFile(web.FS, name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	switch {
	case strings.HasSuffix(name, ".html"):
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	case strings.HasSuffix(name, ".js"):
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	case strings.HasSuffix(name, ".css"):
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	case strings.HasSuffix(name, ".webmanifest"):
		w.Header().Set("Content-Type", "application/manifest+json; charset=utf-8")
	case strings.HasSuffix(name, ".png"):
		w.Header().Set("Content-Type", "image/png")
	}
	// The UI is embedded in the binary: every new build ships a new UI.
	// Without no-cache a browser may keep serving a stale app.js and hide
	// sections that were added in a later build.
	w.Header().Set("Cache-Control", "no-cache")
	w.Write(data)
}

// --- generators ---

func genUUID() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func randomHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return fmt.Sprintf("%x", b)
}

func randomPassword(n int) string {
	const alphabet = "abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, n)
	rand.Read(b)
	for i := range b {
		b[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return string(b)
}

func genReality() (string, string, error) {
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return "", "", err
	}
	priv := base64.RawURLEncoding.EncodeToString(key.Bytes())
	pub := base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes())
	return priv, pub, nil
}
