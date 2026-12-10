// Package store persists panel settings and the core configuration
// as plain JSON files inside a data directory.
package store

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const SettingsVersion = 1

// Settings is the persisted panel state (data/settings.json).
type Settings struct {
	Version       int    `json:"version"`
	AdminHash     string `json:"admin_hash"`
	SessionSecret string `json:"session_secret"`
	Listen        string `json:"listen"`
	ServerAddr    string `json:"server_addr"`
	SubToken      string `json:"sub_token"`
	AutostartCore bool   `json:"autostart_core"`
	LogLevel      string `json:"loglevel"`
}

// DefaultConfig is the initial core configuration written on first run.
const DefaultConfig = `{
  "log": {
    "loglevel": "info"
  },
  "stats": {},
  "inbounds": [
    {
      "listen": "127.0.0.1",
      "port": 10808,
      "protocol": "socks",
      "settings": {
        "auth": "noauth",
        "udp": true
      },
      "tag": "local-socks"
    }
  ],
  "outbounds": [
    {
      "protocol": "freedom",
      "tag": "direct"
    }
  ]
}
`

type Store struct {
	Dir string
	mu  sync.Mutex
	s   Settings
}

// Open loads (or initialises) the data directory.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	st := &Store{Dir: dir}
	sp := filepath.Join(dir, "settings.json")
	if b, err := os.ReadFile(sp); err == nil {
		if err := json.Unmarshal(b, &st.s); err != nil {
			return nil, fmt.Errorf("settings.json: %w", err)
		}
	} else if errors.Is(err, os.ErrNotExist) {
		st.s = Settings{
			Version:       SettingsVersion,
			SessionSecret: randomHex(32),
			Listen:        "0.0.0.0:2096",
			SubToken:      randomHex(16),
			AutostartCore: true,
			LogLevel:      "info",
		}
		if err := st.saveLocked(); err != nil {
			return nil, err
		}
	} else {
		return nil, err
	}
	cp := filepath.Join(dir, "config.json")
	if _, err := os.Stat(cp); errors.Is(err, os.ErrNotExist) {
		if err := os.WriteFile(cp, []byte(DefaultConfig), 0o600); err != nil {
			return nil, err
		}
	}
	return st, nil
}

// Get returns a copy of the current settings.
func (st *Store) Get() Settings {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.s
}

// Update applies fn to the settings and persists them atomically.
func (st *Store) Update(fn func(*Settings)) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	fn(&st.s)
	return st.saveLocked()
}

func (st *Store) saveLocked() error {
	b, err := json.MarshalIndent(st.s, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(filepath.Join(st.Dir, "settings.json"), b)
}

// HasAdmin reports whether an administrator password is already set.
func (st *Store) HasAdmin() bool { return st.Get().AdminHash != "" }

// --- core config file ---

func (st *Store) ConfigPath() string { return filepath.Join(st.Dir, "config.json") }

func (st *Store) ReadConfig() ([]byte, error) { return os.ReadFile(st.ConfigPath()) }

func (st *Store) WriteConfig(raw []byte) error { return atomicWrite(st.ConfigPath(), raw) }

func atomicWrite(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// --- passwords (PBKDF2-SHA256, stdlib only) ---

const pbkdf2Iter = 120_000

func HashPassword(pw string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	dk := pbkdf2SHA256([]byte(pw), salt, pbkdf2Iter, 32)
	return fmt.Sprintf("pbkdf2$%d$%s$%s", pbkdf2Iter, hex.EncodeToString(salt), hex.EncodeToString(dk)), nil
}

func CheckPassword(pw, stored string) bool {
	parts := strings.Split(stored, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2" {
		return false
	}
	iter, err := strconv.Atoi(parts[1])
	if err != nil || iter < 1 || iter > 10_000_000 {
		return false
	}
	salt, err := hex.DecodeString(parts[2])
	if err != nil {
		return false
	}
	want, err := hex.DecodeString(parts[3])
	if err != nil {
		return false
	}
	got := pbkdf2SHA256([]byte(pw), salt, iter, len(want))
	return hmac.Equal(got, want)
}

func pbkdf2SHA256(password, salt []byte, iter, keyLen int) []byte {
	prf := hmac.New(sha256.New, password)
	hashLen := prf.Size()
	numBlocks := (keyLen + hashLen - 1) / hashLen
	var buf [4]byte
	dk := make([]byte, 0, numBlocks*hashLen)
	u := make([]byte, hashLen)
	for block := 1; block <= numBlocks; block++ {
		prf.Reset()
		prf.Write(salt)
		buf[0], buf[1], buf[2], buf[3] = byte(block>>24), byte(block>>16), byte(block>>8), byte(block)
		prf.Write(buf[:4])
		dk = prf.Sum(dk)
		t := dk[len(dk)-hashLen:]
		copy(u, t)
		for n := 2; n <= iter; n++ {
			prf.Reset()
			prf.Write(u)
			u = u[:0]
			u = prf.Sum(u)
			for i := range u {
				t[i] ^= u[i]
			}
		}
	}
	return dk[:keyLen]
}

// --- session cookies ---

// IssueSession creates a signed session token valid for 30 days.
func (st *Store) IssueSession() string {
	exp := time.Now().Add(30 * 24 * time.Hour).Unix()
	return fmt.Sprintf("%d.%s", exp, st.mac(fmt.Sprintf("xp-sess:%d", exp)))
}

// ValidSession verifies a token produced by IssueSession.
func (st *Store) ValidSession(token string) bool {
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return false
	}
	exp, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || time.Now().Unix() > exp {
		return false
	}
	want := st.mac(fmt.Sprintf("xp-sess:%d", exp))
	got, err := hex.DecodeString(parts[1])
	if err != nil {
		return false
	}
	wantBytes, _ := hex.DecodeString(want)
	return hmac.Equal(got, wantBytes)
}

func (st *Store) mac(data string) string {
	sec := st.Get().SessionSecret
	m := hmac.New(sha256.New, []byte(sec))
	m.Write([]byte(data))
	return hex.EncodeToString(m.Sum(nil))
}

// RandomHex returns n random bytes as hex.
func RandomHex(n int) string { return randomHex(n) }

func randomHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}
