package admin

import (
	"fmt"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jpillora/sizestr"
)

// LogEntry represents a single captured log line
type LogEntry struct {
	Timestamp time.Time `json:"timestamp"`
	Message   string    `json:"message"`
}

// SessionInfo represents an active connection to the chisel server
type SessionInfo struct {
	ID           int32     `json:"id"`
	RemoteAddr   string    `json:"remoteAddr"`
	User         string    `json:"user"`
	ConnectedAt  time.Time `json:"connectedAt"`
	Remotes      []string  `json:"remotes"`
	BytesSent    int64     `json:"bytesSent"`
	BytesRecv    int64     `json:"bytesRecv"`
	ActiveConns  int32     `json:"activeConns"`
	CancelFn      func()       `json:"-"`
	BytesSentFn   func() int64 `json:"-"`
	BytesRecvFn   func() int64 `json:"-"`
	ActiveConnsFn func() int32 `json:"-"`
}

// TunnelInfo represents a configured or running tunnel/remote
type TunnelInfo struct {
	ID          string        `json:"id"`
	Route       string        `json:"route,omitempty"`
	User        string        `json:"user,omitempty"`
	Type        string        `json:"type"` // "forward", "reverse", "socks"
	Local       string        `json:"local"`
	Remote      string        `json:"remote"`
	Protocol    string        `json:"protocol"` // "tcp", "udp"
	ActiveConns int32         `json:"activeConns"`
	BytesSent   int64         `json:"bytesSent"`
	BytesRecv   int64         `json:"bytesRecv"`
	Fallback    *FallbackRule `json:"fallback,omitempty"`
}

// ServerState provides state for server-mode telemetry
type ServerState struct {
	Sessions []*SessionInfo `json:"sessions"`
	Tunnels  []*TunnelInfo  `json:"tunnels"`
}

// ClientState provides state for client-mode telemetry
type ClientState struct {
	ServerURL       string        `json:"serverUrl"`
	ConnectionState string        `json:"connectionState"` // "disconnected", "connecting", "connected"
	ConnectedAt     *time.Time    `json:"connectedAt,omitempty"`
	Fingerprint     string        `json:"fingerprint"`
	RetryAttempt    int           `json:"retryAttempt"`
	NextRetryIn     time.Duration `json:"nextRetryIn"`
	Latency         string        `json:"latency"`
	Tunnels         []*TunnelInfo `json:"tunnels"`
}

// SystemStatus represents the high-level system telemetry
type SystemStatus struct {
	Mode            string       `json:"mode"` // "server" or "client"
	Version         string       `json:"version"`
	GoVersion       string       `json:"goVersion"`
	UptimeSeconds   int64        `json:"uptimeSeconds"`
	TotalBytesSent  int64        `json:"totalBytesSent"`
	TotalBytesRecv  int64        `json:"totalBytesRecv"`
	RateSentSec     int64        `json:"rateSentSec"`
	RateRecvSec     int64        `json:"rateRecvSec"`
	ActiveSessions   int          `json:"activeSessions"`
	ActiveTunnels    int          `json:"activeTunnels"`
	CapturedRequests int          `json:"capturedRequests"`
	Server           *ServerState `json:"server,omitempty"`
	Client           *ClientState `json:"client,omitempty"`
}

// Hub coordinates real-time telemetry, session lists, bandwidth tracking, and logs
type Hub struct {
	mu           sync.RWMutex
	startTime    time.Time
	mode         string
	version      string
	goVersion    string

	// Counters
	totalSent atomic.Int64
	totalRecv atomic.Int64
	lastSent  atomic.Int64
	lastRecv  atomic.Int64
	rateSent  atomic.Int64
	rateRecv  atomic.Int64

	// Log buffer
	logs        []LogEntry
	maxLogs     int
	subscribers map[chan string]struct{}

	// HTTP/Modbus traffic inspector buffers (per route)
	captureEnabled   atomic.Bool
	nextExchangeID   atomic.Int64
	exchangesByRoute map[string][]*HTTPExchange
	exchangesByID    map[int64]*HTTPExchange

	// Offline fallback response cache & per-route rules
	fallbackEnabled atomic.Bool
	fallbackCache   map[string]*fallbackEntry
	fallbackOrder   []string
	fallbackRules   map[string]*FallbackRule
	rulesFilePath   string
	rulesSaveMu     sync.Mutex

	// Callbacks to query live server or client state
	serverStateFn func() *ServerState
	clientStateFn func() *ClientState
	disconnectFn  func(id int32) bool
	reconnectFn   func()
}

// NewHub creates a new Telemetry Hub
func NewHub(mode, version, goVersion string) *Hub {
	h := &Hub{
		startTime:     time.Now(),
		mode:          mode,
		version:       version,
		goVersion:     goVersion,
		maxLogs:       150,
		logs:          make([]LogEntry, 0, 150),
		subscribers:      make(map[chan string]struct{}),
		exchangesByRoute: make(map[string][]*HTTPExchange),
		exchangesByID:    make(map[int64]*HTTPExchange),
		fallbackCache:    make(map[string]*fallbackEntry),
		fallbackOrder: make([]string, 0, maxFallbackEntries),
		fallbackRules: make(map[string]*FallbackRule),
	}
	h.captureEnabled.Store(true)
	h.fallbackEnabled.Store(false)
	go h.meterLoop()
	return h
}

func (h *Hub) SetServerStateProvider(fn func() *ServerState, disconn func(id int32) bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.serverStateFn = fn
	h.disconnectFn = disconn
}

func (h *Hub) SetClientStateProvider(fn func() *ClientState, reconn func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.clientStateFn = fn
	h.reconnectFn = reconn
}

// AddTraffic increments total sent and received byte counters
func (h *Hub) AddTraffic(sent, recv int64) {
	if sent > 0 {
		h.totalSent.Add(sent)
	}
	if recv > 0 {
		h.totalRecv.Add(recv)
	}
}

// AddLog appends a message to the in-memory ring buffer and notifies subscribers
func (h *Hub) AddLog(msg string) {
	entry := LogEntry{
		Timestamp: time.Now(),
		Message:   msg,
	}

	h.mu.Lock()
	if len(h.logs) >= h.maxLogs {
		h.logs = h.logs[1:]
	}
	h.logs = append(h.logs, entry)

	line := fmt.Sprintf("[%s] %s", entry.Timestamp.Format("15:04:05"), msg)
	for ch := range h.subscribers {
		select {
		case ch <- line:
		default:
		}
	}
	h.mu.Unlock()
}

func (h *Hub) GetLogs() []LogEntry {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := make([]LogEntry, len(h.logs))
	copy(out, h.logs)
	return out
}

func (h *Hub) SubscribeLogs() (chan string, func()) {
	h.mu.Lock()
	ch := make(chan string, 50)
	h.subscribers[ch] = struct{}{}
	h.mu.Unlock()

	unsubscribe := func() {
		h.mu.Lock()
		delete(h.subscribers, ch)
		close(ch)
		h.mu.Unlock()
	}
	return ch, unsubscribe
}

func (h *Hub) meterLoop() {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for range ticker.C {
		s := h.totalSent.Load()
		r := h.totalRecv.Load()
		ls := h.lastSent.Swap(s)
		lr := h.lastRecv.Swap(r)
		h.rateSent.Store(s - ls)
		h.rateRecv.Store(r - lr)
	}
}

// Status builds the complete system status response
func (h *Hub) Status() *SystemStatus {
	sent := h.totalSent.Load()
	recv := h.totalRecv.Load()
	rs := h.rateSent.Load()
	rr := h.rateRecv.Load()

	st := &SystemStatus{
		Mode:           h.mode,
		Version:        h.version,
		GoVersion:      h.goVersion,
		UptimeSeconds:  int64(time.Since(h.startTime).Seconds()),
		TotalBytesSent: sent,
		TotalBytesRecv: recv,
		RateSentSec:    rs,
		RateRecvSec:    rr,
	}

	h.mu.RLock()
	defer h.mu.RUnlock()

	st.CapturedRequests = len(h.exchangesByID)

	if h.serverStateFn != nil {
		st.Server = h.serverStateFn()
		if st.Server != nil {
			st.ActiveSessions = len(st.Server.Sessions)
			st.ActiveTunnels = len(st.Server.Tunnels)
			h.enrichTunnelFallbacksLocked(st.Server.Tunnels)
		}
	} else if h.clientStateFn != nil {
		st.Client = h.clientStateFn()
		if st.Client != nil {
			st.ActiveTunnels = len(st.Client.Tunnels)
			h.enrichTunnelFallbacksLocked(st.Client.Tunnels)
			if st.Client.ConnectionState == "connected" {
				st.ActiveSessions = 1
			}
		}
	}

	return st
}

func (h *Hub) DisconnectSession(id int32) bool {
	h.mu.RLock()
	fn := h.disconnectFn
	h.mu.RUnlock()
	if fn != nil {
		return fn(id)
	}
	return false
}

func (h *Hub) TriggerReconnect() bool {
	h.mu.RLock()
	fn := h.reconnectFn
	h.mu.RUnlock()
	if fn != nil {
		fn()
		return true
	}
	return false
}

// FormatBytes returns human readable string for bytes
func FormatBytes(b int64) string {
	return sizestr.ToString(b)
}

// IsCaptureEnabled reports whether passive HTTP inspection is active.
func (h *Hub) IsCaptureEnabled() bool {
	return h.captureEnabled.Load()
}

// SetCaptureEnabled turns passive HTTP inspection on or off.
func (h *Hub) SetCaptureEnabled(enabled bool) {
	h.captureEnabled.Store(enabled)
}

// AddExchange assigns an ID and stores a captured exchange in that route's ring buffer.
func (h *Hub) AddExchange(ex *HTTPExchange) {
	if ex == nil {
		return
	}
	if ex.ID == 0 {
		ex.ID = h.nextExchangeID.Add(1)
	}
	routeKey := ex.Tunnel
	if routeKey == "" {
		routeKey = ex.TargetAddr
	}
	if routeKey == "" {
		routeKey = "_default"
	}
	h.mu.Lock()
	buf := h.exchangesByRoute[routeKey]
	if len(buf) >= maxExchangesPerRoute {
		evicted := buf[0]
		copy(buf, buf[1:])
		buf[len(buf)-1] = ex
		if evicted != nil {
			delete(h.exchangesByID, evicted.ID)
		}
	} else {
		buf = append(buf, ex)
	}
	h.exchangesByRoute[routeKey] = buf
	h.exchangesByID[ex.ID] = ex
	h.mu.Unlock()
}

// GetExchangeSummaries returns lightweight summaries of captured exchanges, newest first.
func (h *Hub) GetExchangeSummaries() []HTTPExchangeSummary {
	h.mu.RLock()
	out := make([]HTTPExchangeSummary, 0, len(h.exchangesByID))
	for _, ex := range h.exchangesByID {
		if ex != nil {
			out = append(out, ex.summary())
		}
	}
	h.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool {
		return out[i].ID > out[j].ID
	})
	return out
}

// GetExchange returns a copy of the full captured exchange by ID, or nil if missing.
func (h *Hub) GetExchange(id int64) *HTTPExchange {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if ex, ok := h.exchangesByID[id]; ok && ex != nil {
		cp := *ex
		return &cp
	}
	return nil
}

// ClearExchanges empties the captured exchange buffers for all routes.
func (h *Hub) ClearExchanges() {
	h.mu.Lock()
	h.exchangesByRoute = make(map[string][]*HTTPExchange)
	h.exchangesByID = make(map[int64]*HTTPExchange)
	h.mu.Unlock()
}

// IsFallbackEnabled reports whether cached fallback responses are served when targets are unreachable.
func (h *Hub) IsFallbackEnabled() bool {
	return h.fallbackEnabled.Load()
}

// SetFallbackEnabled turns offline fallback caching/serving on or off.
func (h *Hub) SetFallbackEnabled(enabled bool) {
	h.fallbackEnabled.Store(enabled)
}

// FallbackCacheCount returns the number of unique cached fallback responses.
func (h *Hub) FallbackCacheCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.fallbackCache)
}

// ClearFallbackCache empties the offline fallback response cache.
func (h *Hub) ClearFallbackCache() {
	h.mu.Lock()
	h.fallbackCache = make(map[string]*fallbackEntry)
	h.fallbackOrder = h.fallbackOrder[:0]
	h.mu.Unlock()
}

// GetFallbackCacheItems returns summaries of all cached fallback entries, newest first.
func (h *Hub) GetFallbackCacheItems() []FallbackCacheItem {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := make([]FallbackCacheItem, 0, len(h.fallbackOrder))
	for i := len(h.fallbackOrder) - 1; i >= 0; i-- {
		key := h.fallbackOrder[i]
		e, ok := h.fallbackCache[key]
		if !ok || e == nil {
			continue
		}
		sz := len(e.RawBody)
		if e.Protocol == "modbus" {
			sz = len(e.RawFrame)
		}
		out = append(out, FallbackCacheItem{
			Key:       key,
			Route:     e.Route,
			Protocol:  e.Protocol,
			Summary:   e.Summary,
			Size:      sz,
			UpdatedAt: e.UpdatedAt,
		})
	}
	return out
}

// DeleteFallbackCacheEntry removes a single cached fallback response by key.
func (h *Hub) DeleteFallbackCacheEntry(key string) {
	if key == "" {
		return
	}
	h.mu.Lock()
	delete(h.fallbackCache, key)
	for i, k := range h.fallbackOrder {
		if k == key {
			h.fallbackOrder = append(h.fallbackOrder[:i], h.fallbackOrder[i+1:]...)
			break
		}
	}
	h.mu.Unlock()
}

func (h *Hub) putFallback(key string, entry *fallbackEntry) {
	if key == "" || entry == nil {
		return
	}
	h.mu.Lock()
	if _, exists := h.fallbackCache[key]; !exists {
		if len(h.fallbackOrder) >= maxFallbackEntries {
			oldest := h.fallbackOrder[0]
			h.fallbackOrder = h.fallbackOrder[1:]
			delete(h.fallbackCache, oldest)
		}
		h.fallbackOrder = append(h.fallbackOrder, key)
	}
	h.fallbackCache[key] = entry
	h.mu.Unlock()
}

func (h *Hub) getFallback(key string) *fallbackEntry {
	if key == "" {
		return nil
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.fallbackCache[key]
}

func (h *Hub) enrichTunnelFallbacksLocked(tunnels []*TunnelInfo) {
	for _, t := range tunnels {
		if t == nil {
			continue
		}
		key := t.Route
		if key == "" {
			key = t.ID
		}
		if r, ok := h.fallbackRules[key]; ok && r != nil {
			t.Fallback = r.clone()
		}
	}
}

// SetFallbackRule creates or updates a per-route offline fallback rule and persists it if configured.
func (h *Hub) SetFallbackRule(rule FallbackRule) error {
	if rule.Route == "" {
		return nil
	}
	switch rule.Mode {
	case "last_valid", "zero", "custom":
	default:
		rule.Mode = "last_valid"
	}
	cp := rule.clone()
	h.mu.Lock()
	h.fallbackRules[rule.Route] = cp
	h.mu.Unlock()
	if err := h.saveFallbackRules(); err != nil {
		h.AddLog(fmt.Sprintf("admin: failed to save fallback rules: %v", err))
		return err
	}
	return nil
}

// GetFallbackRule returns a copy of the configured rule for route, or nil.
func (h *Hub) GetFallbackRule(route string) *FallbackRule {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if r, ok := h.fallbackRules[route]; ok && r != nil {
		return r.clone()
	}
	return nil
}

// GetAllFallbackRules returns a copy of all configured per-route fallback rules.
func (h *Hub) GetAllFallbackRules() map[string]*FallbackRule {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := make(map[string]*FallbackRule, len(h.fallbackRules))
	for k, v := range h.fallbackRules {
		if v != nil {
			out[k] = v.clone()
		}
	}
	return out
}

// DeleteFallbackRule removes any per-route fallback configuration for route and persists the change.
func (h *Hub) DeleteFallbackRule(route string) error {
	h.mu.Lock()
	delete(h.fallbackRules, route)
	h.mu.Unlock()
	if err := h.saveFallbackRules(); err != nil {
		h.AddLog(fmt.Sprintf("admin: failed to save fallback rules: %v", err))
		return err
	}
	return nil
}

// resolveFallbackRule returns the effective fallback rule for route, falling back
// to an implicit "last_valid" rule if global fallback is enabled and no route rule exists.
func (h *Hub) resolveFallbackRule(route string) *FallbackRule {
	h.mu.RLock()
	r, ok := h.fallbackRules[route]
	var cp *FallbackRule
	if ok && r != nil {
		cp = r.clone()
	}
	h.mu.RUnlock()

	if cp != nil {
		return cp
	}
	if h.IsFallbackEnabled() {
		return &FallbackRule{
			Route:   route,
			Enabled: true,
			Mode:    "last_valid",
		}
	}
	return nil
}
