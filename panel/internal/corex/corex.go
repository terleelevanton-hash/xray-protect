// Package corex embeds the Xray-protect core in-process and manages
// its lifecycle, traffic counters and captured logs.
package corex

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	xraycore "github.com/xray-protect/xray-protect/core"
	"github.com/xray-protect/xray-protect/features/stats"
	"github.com/xray-protect/xray-protect/infra/conf/serial"
	// Register all protocols, transports and outbounds (same as the
	// xray-protect binary does).
	_ "github.com/xray-protect/xray-protect/main/distro/all"
	"github.com/xray-protect/xray-protect/panel/internal/store"
)

// LogRing is a bounded in-memory log buffer.
type LogRing struct {
	mu  sync.Mutex
	buf []string
	cap int
}

func NewLogRing(capacity int) *LogRing {
	if capacity <= 0 {
		capacity = 1000
	}
	return &LogRing{cap: capacity}
}

func (r *LogRing) Add(line string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.buf = append(r.buf, line)
	if len(r.buf) > r.cap {
		r.buf = r.buf[len(r.buf)-r.cap:]
	}
}

// Tail returns the last n lines (oldest first).
func (r *LogRing) Tail(n int) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if n <= 0 || n > len(r.buf) {
		n = len(r.buf)
	}
	out := make([]string, n)
	copy(out, r.buf[len(r.buf)-n:])
	return out
}

// Status describes the current core state.
type Status struct {
	Running   bool   `json:"running"`
	Uptime    int64  `json:"uptime"`
	StartedAt int64  `json:"started_at"`
	LastError string `json:"last_error"`
	Version   string `json:"version"`
}

// TrafficRow holds per-inbound traffic counters.
type TrafficRow struct {
	Tag      string `json:"tag"`
	Uplink   int64  `json:"uplink"`
	Downlink int64  `json:"downlink"`
}

// Core controls an embedded Xray-protect instance.
type Core struct {
	st   *store.Store
	ring *LogRing

	mu        sync.Mutex
	inst      *xraycore.Instance
	startedAt time.Time
	lastErr   string
}

func New(st *store.Store, ring *LogRing) *Core {
	return &Core{st: st, ring: ring}
}

// Validate parses a config without starting anything.
func Validate(raw []byte) error {
	if _, err := serial.LoadJSONConfig(bytes.NewReader(raw)); err != nil {
		return fmt.Errorf("невалидная конфигурация: %w", err)
	}
	return nil
}

// EnsureManaged injects sections owned by the panel (stats counters and
// the policy switches that enable them) when absent.
func EnsureManaged(raw []byte) ([]byte, error) {
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	if _, ok := m["stats"]; !ok {
		m["stats"] = map[string]any{}
	}
	// Traffic counters are recorded only when the policy enables them.
	pol, _ := m["policy"].(map[string]any)
	if pol == nil {
		pol = map[string]any{}
		m["policy"] = pol
	}
	sys, _ := pol["system"].(map[string]any)
	if sys == nil {
		sys = map[string]any{}
		pol["system"] = sys
	}
	if _, ok := sys["statsInboundUplink"]; !ok {
		sys["statsInboundUplink"] = true
	}
	if _, ok := sys["statsInboundDownlink"]; !ok {
		sys["statsInboundDownlink"] = true
	}
	levels, _ := pol["levels"].(map[string]any)
	if levels == nil {
		levels = map[string]any{}
		pol["levels"] = levels
	}
	lv0, _ := levels["0"].(map[string]any)
	if lv0 == nil {
		lv0 = map[string]any{}
		levels["0"] = lv0
	}
	if _, ok := lv0["statsUserUplink"]; !ok {
		lv0["statsUserUplink"] = true
	}
	if _, ok := lv0["statsUserDownlink"]; !ok {
		lv0["statsUserDownlink"] = true
	}
	out, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

// Apply validates raw config and (re)starts the embedded core with it.
func (c *Core) Apply(raw []byte) error {
	raw, err := EnsureManaged(raw)
	if err != nil {
		return err
	}
	cfg, err := serial.LoadJSONConfig(bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("невалидная конфигурация: %w", err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stopLocked()
	inst, err := xraycore.New(cfg)
	if err != nil {
		c.lastErr = err.Error()
		c.ring.Add("[panel] ошибка запуска ядра: " + err.Error())
		return err
	}
	if err := inst.Start(); err != nil {
		_ = inst.Close()
		c.lastErr = err.Error()
		c.ring.Add("[panel] ошибка запуска ядра: " + err.Error())
		return err
	}
	c.inst = inst
	c.startedAt = time.Now()
	c.lastErr = ""
	c.ring.Add("[panel] ядро запущено, версия " + xraycore.Version())
	return nil
}

// StartFromDisk loads data/config.json and starts the core.
func (c *Core) StartFromDisk() error {
	raw, err := c.st.ReadConfig()
	if err != nil {
		return err
	}
	return c.Apply(raw)
}

// Stop shuts the embedded core down.
func (c *Core) Stop() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stopLocked()
}

func (c *Core) stopLocked() {
	if c.inst == nil {
		return
	}
	if err := c.inst.Close(); err != nil {
		c.ring.Add("[panel] ядро остановлено с ошибкой: " + err.Error())
	} else {
		c.ring.Add("[panel] ядро остановлено")
	}
	c.inst = nil
}

// Status returns the current core state.
func (c *Core) Status() Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	st := Status{Version: xraycore.Version(), LastError: c.lastErr, Running: c.inst != nil}
	if c.inst != nil && !c.startedAt.IsZero() {
		st.StartedAt = c.startedAt.Unix()
		st.Uptime = int64(time.Since(c.startedAt).Seconds())
	}
	return st
}

// Traffic aggregates inbound counters from the stats manager.
func (c *Core) Traffic() []TrafficRow {
	c.mu.Lock()
	inst := c.inst
	c.mu.Unlock()
	if inst == nil {
		return nil
	}
	f := inst.GetFeature(stats.ManagerType())
	if f == nil {
		return nil
	}
	m, ok := f.(stats.Manager)
	if !ok || m == nil {
		return nil
	}
	agg := map[string]*TrafficRow{}
	m.VisitCounters(func(name string, counter stats.Counter) bool {
		// inbound>>>TAG>>>traffic>>>uplink|downlink
		if !strings.HasPrefix(name, "inbound>>>") {
			return true
		}
		parts := strings.Split(strings.TrimPrefix(name, "inbound>>>"), ">>>")
		if len(parts) < 3 {
			return true
		}
		kind := parts[len(parts)-2]
		dir := parts[len(parts)-1]
		if kind != "traffic" {
			return true
		}
		tag := strings.Join(parts[:len(parts)-2], ">>>")
		row := agg[tag]
		if row == nil {
			row = &TrafficRow{Tag: tag}
			agg[tag] = row
		}
		switch dir {
		case "uplink":
			row.Uplink = counter.Value()
		case "downlink":
			row.Downlink = counter.Value()
		}
		return true
	})
	rows := make([]TrafficRow, 0, len(agg))
	for _, r := range agg {
		rows = append(rows, *r)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Tag < rows[j].Tag })
	return rows
}
