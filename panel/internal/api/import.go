package api

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// --- import of external share-link configs by URL ---
//
// GET    /api/import           — current library (source URL + parsed items)
// POST   /api/import {url}     — download, parse and store vless/vmess/trojan/ss links
// DELETE /api/import           — clear the library

type extConfig struct {
	Raw       string `json:"raw"`
	Proto     string `json:"proto"`
	Name      string `json:"name"`
	Host      string `json:"host"`
	Port      string `json:"port"`
	Security  string `json:"security,omitempty"`
	Transport string `json:"transport,omitempty"`
}

type importState struct {
	URL       string      `json:"url"`
	FetchedAt time.Time   `json:"fetched_at"`
	Items     []extConfig `json:"items"`
}

func (s *Server) importPath() string {
	return filepath.Join(s.st.Dir, "imports.json")
}

func (s *Server) loadImportState() importState {
	var st importState
	if b, err := os.ReadFile(s.importPath()); err == nil {
		_ = json.Unmarshal(b, &st)
	}
	if st.Items == nil {
		st.Items = []extConfig{}
	}
	return st
}

func (s *Server) saveImportState(st importState) error {
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.importPath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.importPath())
}

func (s *Server) handleImportGet(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.loadImportState())
}

func (s *Server) handleImportDelete(w http.ResponseWriter, r *http.Request) {
	st := importState{Items: []extConfig{}}
	if err := s.saveImportState(st); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleImportPost(w http.ResponseWriter, r *http.Request) {
	var req struct {
		URL string `json:"url"`
	}
	if err := s.decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "некорректный JSON")
		return
	}
	rawURL := strings.TrimSpace(req.URL)
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		writeErr(w, http.StatusBadRequest, "нужна прямая ссылка http:// или https://")
		return
	}

	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Get(rawURL)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "не удалось скачать: "+err.Error())
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		writeErr(w, http.StatusBadGateway, fmt.Sprintf("сервер ответил HTTP %d", resp.StatusCode))
		return
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		writeErr(w, http.StatusBadGateway, "ошибка чтения ответа: "+err.Error())
		return
	}

	items := parseShareLinks(string(body))
	if len(items) == 0 {
		writeErr(w, http.StatusUnprocessableEntity,
			"в файле не найдено конфигов (vless://, vmess://, trojan://, ss://)")
		return
	}
	st := importState{URL: rawURL, FetchedAt: time.Now(), Items: items}
	if err := s.saveImportState(st); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// --- parsing ---

func parseShareLinks(body string) []extConfig {
	items := collectLinks(body)
	if len(items) == 0 {
		// subscription bodies are often a single base64 blob
		if b, ok := decodeB64(strings.Join(strings.Fields(body), "")); ok {
			items = collectLinks(string(b))
		}
	}
	return items
}

func collectLinks(s string) []extConfig {
	var out []extConfig
	seen := make(map[string]bool)
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		var it *extConfig
		switch {
		case strings.HasPrefix(line, "vless://"):
			it = parseURI(line, "vless")
		case strings.HasPrefix(line, "trojan://"):
			it = parseURI(line, "trojan")
		case strings.HasPrefix(line, "vmess://"):
			it = parseVmess(line)
		case strings.HasPrefix(line, "ss://"):
			it = parseSS(line)
		case strings.HasPrefix(line, "hysteria2://"), strings.HasPrefix(line, "hy2://"):
			it = parseURI(line, "hysteria2")
		}
		if it == nil || seen[it.Raw] {
			continue
		}
		seen[it.Raw] = true
		if it.Name == "" {
			it.Name = it.Host
		}
		out = append(out, *it)
	}
	return out
}

func parseURI(line, proto string) *extConfig {
	u, err := url.Parse(line)
	if err != nil || u.Hostname() == "" {
		return nil
	}
	q := u.Query()
	sec := q.Get("security")
	if sec == "" && proto == "trojan" {
		sec = "tls"
	}
	tr := q.Get("type")
	if tr == "" {
		tr = "tcp"
	}
	return &extConfig{
		Raw:       line,
		Proto:     proto,
		Name:      strings.TrimSpace(u.Fragment),
		Host:      u.Hostname(),
		Port:      u.Port(),
		Security:  sec,
		Transport: tr,
	}
}

func parseVmess(line string) *extConfig {
	b, ok := decodeB64(strings.TrimPrefix(line, "vmess://"))
	if !ok {
		return nil
	}
	var v struct {
		Add  string      `json:"add"`
		Port interface{} `json:"port"`
		PS   string      `json:"ps"`
		TLS  string      `json:"tls"`
		Net  string      `json:"net"`
	}
	if err := json.Unmarshal(b, &v); err != nil || v.Add == "" {
		return nil
	}
	port := ""
	switch p := v.Port.(type) {
	case string:
		port = p
	case float64:
		port = fmt.Sprintf("%.0f", p)
	}
	tr := v.Net
	if tr == "" {
		tr = "tcp"
	}
	return &extConfig{
		Raw:       line,
		Proto:     "vmess",
		Name:      strings.TrimSpace(v.PS),
		Host:      v.Add,
		Port:      port,
		Security:  v.TLS,
		Transport: tr,
	}
}

func parseSS(line string) *extConfig {
	rest := strings.TrimPrefix(line, "ss://")
	name := ""
	if i := strings.Index(rest, "#"); i >= 0 {
		if dec, err := url.PathUnescape(rest[i+1:]); err == nil {
			name = dec
		} else {
			name = rest[i+1:]
		}
		rest = rest[:i]
	}
	userinfo, hostport := "", rest
	if i := strings.LastIndex(rest, "@"); i >= 0 {
		userinfo, hostport = rest[:i], rest[i+1:]
	} else if b, ok := decodeB64(rest); ok {
		// legacy form: entire body is base64("method:pass@host:port")
		if j := strings.LastIndex(string(b), "@"); j >= 0 {
			userinfo, hostport = string(b)[:j], string(b)[j+1:]
		} else {
			return nil
		}
	}
	if userinfo == "" || hostport == "" {
		return nil
	}
	if b, ok := decodeB64(userinfo); ok && !strings.Contains(string(b), ":") {
		return nil // decoded junk
	}
	host := hostport
	port := ""
	if h, p, err := splitHostPort(hostport); err == nil {
		host, port = h, p
	}
	return &extConfig{
		Raw:   line,
		Proto: "ss",
		Name:  name,
		Host:  host,
		Port:  port,
	}
}

func splitHostPort(hp string) (host, port string, err error) {
	i := strings.LastIndex(hp, ":")
	if i < 0 {
		return "", "", fmt.Errorf("no port")
	}
	return hp[:i], hp[i+1:], nil
}

func decodeB64(s string) ([]byte, bool) {
	s = strings.NewReplacer("\n", "", "\r", "", " ", "").Replace(s)
	for _, enc := range []*base64.Encoding{
		base64.StdEncoding, base64.RawStdEncoding,
		base64.URLEncoding, base64.RawURLEncoding,
	} {
		if b, err := enc.DecodeString(s); err == nil {
			return b, true
		}
	}
	if m := len(s) % 4; m != 0 {
		if b, err := base64.StdEncoding.DecodeString(s + strings.Repeat("=", 4-m)); err == nil {
			return b, true
		}
	}
	return nil, false
}
