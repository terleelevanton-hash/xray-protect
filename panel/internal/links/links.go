// Package links generates client share links (vless://, vmess://, ...)
// and subscriptions from the core configuration.
package links

import (
	"crypto/ecdh"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

type ClientLink struct {
	Email string `json:"email"`
	Link  string `json:"link"`
}

type InboundLinks struct {
	Tag      string       `json:"tag"`
	Protocol string       `json:"protocol"`
	Port     string       `json:"port"`
	Links    []ClientLink `json:"links"`
	Note     string       `json:"note,omitempty"`
}

// Build generates links for every client of every eligible inbound.
func Build(configJSON []byte, addr string) ([]InboundLinks, error) {
	var cfg struct {
		Inbounds []map[string]any `json:"inbounds"`
	}
	if err := json.Unmarshal(configJSON, &cfg); err != nil {
		return nil, fmt.Errorf("не удалось разобрать конфиг: %w", err)
	}
	if strings.TrimSpace(addr) == "" {
		addr = "127.0.0.1"
	}
	var out []InboundLinks
	for _, inb := range cfg.Inbounds {
		protocol, _ := inb["protocol"].(string)
		tag, _ := inb["tag"].(string)
		settings, _ := inb["settings"].(map[string]any)
		stream, _ := inb["streamSettings"].(map[string]any)
		port := portString(inb["port"])
		row := InboundLinks{Tag: tag, Protocol: protocol, Port: port}
		switch protocol {
		case "vless":
			row.Links = vlessLinks(settings, stream, addr, port, tag)
		case "vmess":
			row.Links = vmessLinks(settings, stream, addr, port, tag)
		case "trojan":
			row.Links = trojanLinks(settings, stream, addr, port, tag)
		case "shadowsocks":
			row.Links = ssLinks(settings, addr, port, tag)
		default:
			row.Note = "серверный протокол — ссылки не генерируются"
		}
		if len(row.Links) > 0 || row.Note != "" {
			out = append(out, row)
		}
	}
	return out, nil
}

// AllLines flattens Build output into subscription lines.
func AllLines(configJSON []byte, addr string) ([]string, error) {
	rows, err := Build(configJSON, addr)
	if err != nil {
		return nil, err
	}
	var lines []string
	for _, r := range rows {
		for _, l := range r.Links {
			lines = append(lines, l.Link)
		}
	}
	return lines, nil
}

// --- per-protocol builders ---

func vlessLinks(settings, stream map[string]any, addr, port, tag string) []ClientLink {
	clients := arr(settings["clients"])
	if len(clients) == 0 {
		return nil
	}
	q := url.Values{}
	network := str(stream["network"], "tcp")
	q.Set("type", network)
	security := str(stream["security"], "none")
	sni := addr
	switch security {
	case "reality":
		rs, _ := stream["realitySettings"].(map[string]any)
		pub, err := realityPub(str(rs["privateKey"], ""))
		if err == nil && pub != "" {
			q.Set("pbk", pub)
		}
		if names := arr(rs["serverNames"]); len(names) > 0 {
			sni = str(names[0], addr)
			q.Set("sni", sni)
		}
		if ids := arr(rs["shortIds"]); len(ids) > 0 {
			if sid := str(ids[0], ""); sid != "" {
				q.Set("sid", sid)
			}
		}
		q.Set("security", "reality")
		q.Set("fp", "chrome")
	case "tls":
		q.Set("security", "tls")
		ts, _ := stream["tlsSettings"].(map[string]any)
		if s := str(ts["serverName"], ""); s != "" {
			sni = s
		}
		q.Set("sni", sni)
	}
	if network == "ws" {
		ws, _ := stream["wsSettings"].(map[string]any)
		path := str(ws["path"], "/")
		q.Set("path", path)
		headers, _ := ws["headers"].(map[string]any)
		if host := str(headers["Host"], str(ws["host"], "")); host != "" {
			q.Set("host", host)
		}
	}
	var out []ClientLink
	for _, c := range clients {
		cm, _ := c.(map[string]any)
		id := str(cm["id"], "")
		if id == "" {
			continue
		}
		email := str(cm["email"], "")
		params := cloneValues(q)
		if flow := str(cm["flow"], ""); flow != "" {
			params.Set("flow", flow)
		}
		label := labelFor(tag, email)
		link := fmt.Sprintf("vless://%s@%s:%s?%s#%s", id, addr, port, params.Encode(), url.QueryEscape(label))
		out = append(out, ClientLink{Email: email, Link: link})
	}
	return out
}

func vmessLinks(settings, stream map[string]any, addr, port, tag string) []ClientLink {
	clients := arr(settings["clients"])
	if len(clients) == 0 {
		return nil
	}
	network := str(stream["network"], "tcp")
	security := str(stream["security"], "none")
	host, path := "", ""
	if network == "ws" {
		ws, _ := stream["wsSettings"].(map[string]any)
		path = str(ws["path"], "/")
		headers, _ := ws["headers"].(map[string]any)
		host = str(headers["Host"], str(ws["host"], ""))
	}
	sni := addr
	tlsOn := ""
	if security == "tls" {
		tlsOn = "tls"
		ts, _ := stream["tlsSettings"].(map[string]any)
		if s := str(ts["serverName"], ""); s != "" {
			sni = s
		}
	}
	var out []ClientLink
	for _, c := range clients {
		cm, _ := c.(map[string]any)
		id := str(cm["id"], "")
		if id == "" {
			continue
		}
		email := str(cm["email"], "")
		alterId := intOf(cm["alterId"], 0)
		obj := map[string]any{
			"v":    "2",
			"ps":   labelFor(tag, email),
			"add":  addr,
			"port": port,
			"id":   id,
			"aid":  fmt.Sprintf("%d", alterId),
			"scy":  str(cm["security"], "auto"),
			"net":  network,
			"type": "none",
			"host": host,
			"path": path,
			"tls":  tlsOn,
			"sni":  sni,
			"alpn": "",
		}
		b, _ := json.Marshal(obj)
		link := "vmess://" + base64.StdEncoding.EncodeToString(b)
		out = append(out, ClientLink{Email: email, Link: link})
	}
	return out
}

func trojanLinks(settings, stream map[string]any, addr, port, tag string) []ClientLink {
	clients := arr(settings["clients"])
	if len(clients) == 0 {
		return nil
	}
	q := url.Values{}
	network := str(stream["network"], "tcp")
	q.Set("type", network)
	sni := addr
	if security := str(stream["security"], "tls"); security == "tls" {
		q.Set("security", "tls")
		ts, _ := stream["tlsSettings"].(map[string]any)
		if s := str(ts["serverName"], ""); s != "" {
			sni = s
		}
		q.Set("sni", sni)
	}
	if network == "ws" {
		ws, _ := stream["wsSettings"].(map[string]any)
		q.Set("path", str(ws["path"], "/"))
		headers, _ := ws["headers"].(map[string]any)
		if host := str(headers["Host"], str(ws["host"], "")); host != "" {
			q.Set("host", host)
		}
	}
	var out []ClientLink
	for _, c := range clients {
		cm, _ := c.(map[string]any)
		pass := str(cm["password"], "")
		if pass == "" {
			continue
		}
		email := str(cm["email"], "")
		query := q.Encode()
		if query != "" {
			query = "?" + query
		}
		link := fmt.Sprintf("trojan://%s@%s:%s%s#%s",
			url.QueryEscape(pass), addr, port, query, url.QueryEscape(labelFor(tag, email)))
		out = append(out, ClientLink{Email: email, Link: link})
	}
	return out
}

func ssLinks(settings map[string]any, addr, port, tag string) []ClientLink {
	method := str(settings["method"], "chacha20-ietf-poly1305")
	pass := str(settings["password"], "")
	if pass == "" {
		return nil
	}
	userinfo := base64.RawURLEncoding.EncodeToString([]byte(method + ":" + pass))
	link := fmt.Sprintf("ss://%s@%s:%s#%s", userinfo, addr, port, url.QueryEscape(labelFor(tag, "")))
	return []ClientLink{{Link: link}}
}

// --- helpers ---

func labelFor(tag, email string) string {
	if email != "" {
		return "Xray-protect " + tag + " (" + email + ")"
	}
	return "Xray-protect " + tag
}

// realityPub derives the public key (base64.RawURLEncoding) from a
// Reality private key.
func realityPub(priv string) (string, error) {
	priv = strings.TrimSpace(priv)
	if priv == "" {
		return "", fmt.Errorf("пустой privateKey")
	}
	for _, enc := range []*base64.Encoding{base64.RawURLEncoding, base64.RawStdEncoding, base64.StdEncoding} {
		b, err := enc.DecodeString(strings.TrimRight(priv, "="))
		if err != nil || len(b) != 32 {
			continue
		}
		key, err := ecdh.X25519().NewPrivateKey(b)
		if err != nil {
			continue
		}
		return base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()), nil
	}
	return "", fmt.Errorf("некорректный privateKey Reality")
}

func portString(p any) string {
	switch v := p.(type) {
	case string:
		return v
	case float64:
		if v == float64(int64(v)) {
			return fmt.Sprintf("%d", int64(v))
		}
		return fmt.Sprintf("%v", v)
	default:
		return fmt.Sprintf("%v", p)
	}
}

func str(v any, def string) string {
	if s, ok := v.(string); ok {
		return s
	}
	return def
}

func arr(v any) []any {
	if a, ok := v.([]any); ok {
		return a
	}
	return nil
}

func intOf(v any, def int) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case string:
		var out int
		if _, err := fmt.Sscanf(n, "%d", &out); err == nil {
			return out
		}
	}
	return def
}

func cloneValues(src url.Values) url.Values {
	out := url.Values{}
	for k, vs := range src {
		out[k] = append([]string(nil), vs...)
	}
	return out
}
