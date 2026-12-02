package admin

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	maxCaptureBody       = 64 * 1024 // 64 KiB cap per captured request/response body
	maxExchangesPerRoute = 100       // Ring buffer limit per route for captured exchanges
	maxFallbackEntries   = 500       // Max cached fallback responses
	streamQueueCap       = 64        // Max queued chunks per direction before non-blocking drop
)

var httpMethods = []string{
	"GET ",
	"POST ",
	"PUT ",
	"DELETE ",
	"PATCH ",
	"HEAD ",
	"OPTIONS ",
	"CONNECT ",
	"TRACE ",
}

var errStreamAborted = errors.New("inspection stream aborted")

// ModbusOverride defines a static fallback value for a specific Modbus unit/FC/register.
type ModbusOverride struct {
	UnitID       int    `json:"unitId"`             // -1 = any unit, 0..255 = exact unit
	FunctionCode int    `json:"functionCode"`       // 0 = any read FC, 1..4 = exact FC
	Address      int    `json:"address"`            // start register/coil address
	Quantity     int    `json:"quantity,omitempty"` // 0 = any quantity
	RegIndex     *int   `json:"regIndex,omitempty"` // optional 0-based register index inside response to patch
	Value        string `json:"value"`              // decimal(s) e.g. "0", "0, 0", or "hex:..."
	Label        string `json:"label,omitempty"`    // optional description e.g. "Momentanleistung"
}

// FallbackRule configures per-route offline fallback behavior when the target host is unreachable.
type FallbackRule struct {
	Route           string           `json:"route"`
	Enabled         bool             `json:"enabled"`
	Mode            string           `json:"mode"` // "last_valid", "zero", "custom"
	ModbusValue     string           `json:"modbusValue,omitempty"`
	ModbusOverrides []ModbusOverride `json:"modbusOverrides,omitempty"`
	HTTPStatusCode  int              `json:"httpStatusCode,omitempty"`
	HTTPContentType string           `json:"httpContentType,omitempty"`
	HTTPBody        string           `json:"httpBody,omitempty"`
}

func (r *FallbackRule) clone() *FallbackRule {
	if r == nil {
		return nil
	}
	cp := *r
	if len(r.ModbusOverrides) > 0 {
		cp.ModbusOverrides = make([]ModbusOverride, len(r.ModbusOverrides))
		for i, ov := range r.ModbusOverrides {
			if ov.RegIndex != nil {
				idx := *ov.RegIndex
				ov.RegIndex = &idx
			}
			cp.ModbusOverrides[i] = ov
		}
	}
	return &cp
}

// fallbackEntry stores the last valid response for offline fallback serving.
type fallbackEntry struct {
	Route      string
	Protocol   string
	Summary    string
	UpdatedAt  time.Time
	StatusCode int
	Status     string
	Headers    map[string][]string
	RawBody    []byte
	BodyText   string
	BodySize   int64
	Binary     bool
	RawFrame   []byte // Modbus TCP full ADU
}

// FallbackCacheItem is a lightweight JSON summary of a cached fallback response.
type FallbackCacheItem struct {
	Key       string    `json:"key"`
	Route     string    `json:"route"`
	Protocol  string    `json:"protocol"`
	Summary   string    `json:"summary"`
	Size      int       `json:"size"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// HTTPExchange represents a captured HTTP/1.1 or Modbus TCP request/response pair or stream error.
type HTTPExchange struct {
	ID              int64               `json:"id"`
	Timestamp       time.Time           `json:"timestamp"`
	User            string              `json:"user,omitempty"`
	Tunnel          string              `json:"tunnel"`
	Direction       string              `json:"direction"`
	TargetAddr      string              `json:"targetAddr"`
	Protocol        string              `json:"protocol,omitempty"`
	Method          string              `json:"method"`
	Host            string              `json:"host"`
	Path            string              `json:"path"`
	Proto           string              `json:"proto"`
	ReqHeaders      map[string][]string `json:"reqHeaders"`
	ReqParsed       string              `json:"reqParsed,omitempty"`
	ReqBody         string              `json:"reqBody"`
	ReqBodySize     int64               `json:"reqBodySize"`
	ReqTruncated    bool                `json:"reqTruncated"`
	ReqBinary       bool                `json:"reqBinary"`
	StatusCode      int                 `json:"statusCode"`
	Status          string              `json:"status"`
	RespHeaders     map[string][]string `json:"respHeaders"`
	RespParsed      string              `json:"respParsed,omitempty"`
	RespBody        string              `json:"respBody"`
	RespBodySize    int64               `json:"respBodySize"`
	RespTruncated   bool                `json:"respTruncated"`
	RespBinary      bool                `json:"respBinary"`
	DurationMs      int64               `json:"durationMs"`
	ReplayedFrom    int64               `json:"replayedFrom,omitempty"`
	Error           string              `json:"error,omitempty"`
	ServedFromCache bool                `json:"servedFromCache,omitempty"`
}

// HTTPExchangeSummary is a lightweight view for polling the request list.
type HTTPExchangeSummary struct {
	ID              int64     `json:"id"`
	Timestamp       time.Time `json:"timestamp"`
	User            string    `json:"user,omitempty"`
	Tunnel          string    `json:"tunnel"`
	Direction       string    `json:"direction"`
	Protocol        string    `json:"protocol,omitempty"`
	Method          string    `json:"method"`
	Host            string    `json:"host"`
	Path            string    `json:"path"`
	StatusCode      int       `json:"statusCode"`
	DurationMs      int64     `json:"durationMs"`
	ReqBodySize     int64     `json:"reqBodySize"`
	RespBodySize    int64     `json:"respBodySize"`
	ReplayedFrom    int64     `json:"replayedFrom,omitempty"`
	Error           string    `json:"error,omitempty"`
	ServedFromCache bool      `json:"servedFromCache,omitempty"`
}

// ReplayOptions allows overriding fields when replaying a captured request.
type ReplayOptions struct {
	Method  string              `json:"method,omitempty"`
	Path    string              `json:"path,omitempty"`
	Headers map[string][]string `json:"headers,omitempty"`
	Body    *string             `json:"body,omitempty"`
}

func (e *HTTPExchange) summary() HTTPExchangeSummary {
	return HTTPExchangeSummary{
		ID:              e.ID,
		Timestamp:       e.Timestamp,
		User:            e.User,
		Tunnel:          e.Tunnel,
		Direction:       e.Direction,
		Protocol:        e.Protocol,
		Method:          e.Method,
		Host:            e.Host,
		Path:            e.Path,
		StatusCode:      e.StatusCode,
		DurationMs:      e.DurationMs,
		ReqBodySize:     e.ReqBodySize,
		RespBodySize:    e.RespBodySize,
		ReplayedFrom:    e.ReplayedFrom,
		Error:           e.Error,
		ServedFromCache: e.ServedFromCache,
	}
}

// chunkStream is a non-blocking, bounded byte-slice stream for passive inspection.
// If the parser falls behind, Feed drops new chunks and aborts the stream rather
// than ever stalling tunnel I/O.
type chunkStream struct {
	mu      sync.Mutex
	ch      chan []byte
	closed  bool
	aborted bool
	buf     []byte
}

func newChunkStream() *chunkStream {
	return &chunkStream{
		ch: make(chan []byte, streamQueueCap),
	}
}

func (s *chunkStream) Feed(p []byte) {
	if len(p) == 0 {
		return
	}
	s.mu.Lock()
	if s.closed || s.aborted {
		s.mu.Unlock()
		return
	}
	cp := make([]byte, len(p))
	copy(cp, p)
	select {
	case s.ch <- cp:
	default:
		s.aborted = true
		s.closeLocked()
	}
	s.mu.Unlock()
}

func (s *chunkStream) Abort() {
	s.mu.Lock()
	s.aborted = true
	s.closeLocked()
	s.mu.Unlock()
}

func (s *chunkStream) Close() {
	s.mu.Lock()
	s.closeLocked()
	s.mu.Unlock()
}

func (s *chunkStream) closeLocked() {
	if !s.closed {
		s.closed = true
		close(s.ch)
	}
}

func (s *chunkStream) Read(p []byte) (int, error) {
	if len(s.buf) == 0 {
		chunk, ok := <-s.ch
		if !ok {
			s.mu.Lock()
			aborted := s.aborted
			s.mu.Unlock()
			if aborted {
				return 0, errStreamAborted
			}
			return 0, io.EOF
		}
		s.buf = chunk
	}
	n := copy(p, s.buf)
	s.buf = s.buf[n:]
	return n, nil
}

type closeWriter interface {
	CloseWrite() error
}

// inspectRWC tees Read() bytes into a chunkStream without altering Write/Close/CloseWrite.
type inspectRWC struct {
	inner  io.ReadWriteCloser
	stream *chunkStream
}

func (r *inspectRWC) Read(p []byte) (int, error) {
	n, err := r.inner.Read(p)
	if n > 0 {
		r.stream.Feed(p[:n])
	}
	if err != nil {
		r.stream.Close()
	}
	return n, err
}

func (r *inspectRWC) Write(p []byte) (int, error) {
	return r.inner.Write(p)
}

func (r *inspectRWC) Close() error {
	r.stream.Close()
	return r.inner.Close()
}

func (r *inspectRWC) CloseWrite() error {
	if cw, ok := r.inner.(closeWriter); ok {
		return cw.CloseWrite()
	}
	return r.inner.Close()
}

// WrapPipe wraps src and dst for passive HTTP/1.1 & Modbus TCP inspection if capture is enabled.
func (h *Hub) WrapPipe(direction, tunnelLabel, targetAddr string, src, dst io.ReadWriteCloser) (io.ReadWriteCloser, io.ReadWriteCloser, func()) {
	return h.WrapPipeForUser("")(direction, tunnelLabel, targetAddr, src, dst)
}

// WrapPipeForUser returns a PipeInspector callback tagged with the authenticated Chisel user.
func (h *Hub) WrapPipeForUser(user string) func(direction, tunnelLabel, targetAddr string, src, dst io.ReadWriteCloser) (io.ReadWriteCloser, io.ReadWriteCloser, func()) {
	return func(direction, tunnelLabel, targetAddr string, src, dst io.ReadWriteCloser) (io.ReadWriteCloser, io.ReadWriteCloser, func()) {
		if !h.IsCaptureEnabled() {
			return src, dst, nil
		}
		reqStream := newChunkStream()
		respStream := newChunkStream()

		go h.inspectStream(user, direction, tunnelLabel, targetAddr, reqStream, respStream)

		wrappedSrc := &inspectRWC{inner: src, stream: reqStream}
		wrappedDst := &inspectRWC{inner: dst, stream: respStream}
		cleanup := func() {
			reqStream.Close()
			respStream.Close()
		}
		return wrappedSrc, wrappedDst, cleanup
	}
}

func looksLikeModbusPrefix(b []byte) bool {
	if len(b) >= 3 && b[2] != 0x00 {
		return false
	}
	if len(b) >= 4 && b[3] != 0x00 {
		return false
	}
	if len(b) >= 6 {
		length := binary.BigEndian.Uint16(b[4:6])
		if length < 2 || length > 260 {
			return false
		}
	}
	if len(b) >= 8 {
		fc := b[7]
		if fc == 0 || fc > 127 {
			return false
		}
	}
	return true
}

// sniffStreamProtocol reads initial bytes and classifies the stream as "http",
// "modbus", or "" (other protocols such as TLS/SSH, rejected ASAP).
func sniffStreamProtocol(r io.Reader) (string, []byte) {
	var prefix []byte
	buf := make([]byte, 8)
	for len(prefix) < 8 {
		n, err := r.Read(buf[:8-len(prefix)])
		if n > 0 {
			prefix = append(prefix, buf[:n]...)
			s := string(prefix)

			httpFull := false
			httpPossible := false
			for _, m := range httpMethods {
				if strings.HasPrefix(s, m) {
					httpFull = true
					break
				}
				if strings.HasPrefix(m, s) {
					httpPossible = true
				}
			}
			if httpFull {
				return "http", prefix
			}

			modbusPossible := looksLikeModbusPrefix(prefix)
			if len(prefix) == 8 && modbusPossible {
				return "modbus", prefix
			}
			if !httpPossible && !modbusPossible {
				return "", prefix
			}
		}
		if err != nil {
			return "", prefix
		}
	}
	return "", prefix
}

func (h *Hub) inspectStream(user, direction, tunnelLabel, targetAddr string, reqStream, respStream *chunkStream) {
	defer reqStream.Abort()
	defer respStream.Abort()

	proto, prefix := sniffStreamProtocol(reqStream)
	switch proto {
	case "http":
		h.inspectHTTPStream(user, direction, tunnelLabel, targetAddr, prefix, reqStream, respStream)
	case "modbus":
		h.inspectModbusStream(user, direction, tunnelLabel, targetAddr, prefix, reqStream, respStream)
	}
}

func (h *Hub) inspectHTTPStream(user, direction, tunnelLabel, targetAddr string, prefix []byte, reqStream, respStream *chunkStream) {
	reqReader := io.MultiReader(bytes.NewReader(prefix), reqStream)
	reqBR := bufio.NewReaderSize(reqReader, 8192)
	respBR := bufio.NewReaderSize(respStream, 8192)

	for {
		if _, err := reqBR.Peek(1); err != nil {
			return
		}
		reqStart := time.Now()

		req, err := http.ReadRequest(reqBR)
		if err != nil {
			return
		}

		reqBody, _, reqSize, reqTrunc, reqBin, err := readLimitedBody(req.Body, maxCaptureBody)
		_ = req.Body.Close()
		if err != nil {
			return
		}

		resp, err := http.ReadResponse(respBR, req)
		if err != nil {
			return
		}

		respBody, respRaw, respSize, respTrunc, respBin, err := readLimitedBody(resp.Body, maxCaptureBody)
		_ = resp.Body.Close()
		if err != nil {
			return
		}

		durationMs := time.Since(reqStart).Milliseconds()
		if durationMs < 0 {
			durationMs = 0
		}

		path := req.URL.RequestURI()
		if path == "" {
			path = "/"
		}

		respHeaders := cloneHeader(resp.Header)
		ex := &HTTPExchange{
			Timestamp:     reqStart,
			User:          user,
			Tunnel:        tunnelLabel,
			Direction:     direction,
			TargetAddr:    targetAddr,
			Protocol:      "http",
			Method:        req.Method,
			Host:          req.Host,
			Path:          path,
			Proto:         req.Proto,
			ReqHeaders:    cloneHeader(req.Header),
			ReqBody:       reqBody,
			ReqBodySize:   reqSize,
			ReqTruncated:  reqTrunc,
			ReqBinary:     reqBin,
			StatusCode:    resp.StatusCode,
			Status:        resp.Status,
			RespHeaders:   respHeaders,
			RespBody:      respBody,
			RespBodySize:  respSize,
			RespTruncated: respTrunc,
			RespBinary:    respBin,
			DurationMs:    durationMs,
		}
		h.AddExchange(ex)

		if resp.StatusCode >= 200 && resp.StatusCode < 500 && !respTrunc {
			key := httpCacheKey(tunnelLabel, req.Method, path)
			h.putFallback(key, &fallbackEntry{
				Route:      tunnelLabel,
				Protocol:   "http",
				Summary:    fmt.Sprintf("%s %s (%d)", req.Method, path, resp.StatusCode),
				UpdatedAt:  time.Now(),
				StatusCode: resp.StatusCode,
				Status:     resp.Status,
				Headers:    respHeaders,
				RawBody:    respRaw,
				BodyText:   respBody,
				BodySize:   respSize,
				Binary:     respBin,
			})
		}

		if req.Close || resp.Close {
			return
		}
	}
}

func (h *Hub) inspectModbusStream(user, direction, tunnelLabel, targetAddr string, prefix []byte, reqStream, respStream *chunkStream) {
	reqReader := io.MultiReader(bytes.NewReader(prefix), reqStream)
	for {
		reqFrame, err := readModbusFrame(reqReader)
		if err != nil {
			return
		}
		reqStart := time.Now()

		respFrame, err := readModbusFrame(respStream)
		if err != nil {
			return
		}

		durationMs := time.Since(reqStart).Milliseconds()
		if durationMs < 0 {
			durationMs = 0
		}

		isException := len(respFrame) >= 8 && (respFrame[7]&0x80) != 0
		statusCode := 200
		statusText := "200 Modbus OK"
		if isException {
			statusCode = 500
			statusText = fmt.Sprintf("500 Modbus Exception (0x%02X)", respFrame[7])
		}

		reqHex := formatHexBytes(reqFrame)
		respHex := formatHexBytes(respFrame)
		reqHeaders, reqParsed := parseModbusRequest(reqFrame)
		respHeaders, respParsed := parseModbusResponse(reqFrame, respFrame)
		ex := &HTTPExchange{
			Timestamp:    reqStart,
			User:         user,
			Tunnel:       tunnelLabel,
			Direction:    direction,
			TargetAddr:   targetAddr,
			Protocol:     "modbus",
			Method:       "MODBUS",
			Host:         targetAddr,
			Path:         formatModbusSummary(reqFrame),
			Proto:        "Modbus/TCP",
			ReqHeaders:   reqHeaders,
			ReqParsed:    reqParsed,
			ReqBody:      reqHex,
			ReqBodySize:  int64(len(reqFrame)),
			StatusCode:   statusCode,
			Status:       statusText,
			RespHeaders:  respHeaders,
			RespParsed:   respParsed,
			RespBody:     respHex,
			RespBodySize: int64(len(respFrame)),
			DurationMs:   durationMs,
		}
		h.AddExchange(ex)

		if !isException && isModbusCacheableFC(reqFrame[7]) {
			rawCopy := make([]byte, len(respFrame))
			copy(rawCopy, respFrame)
			h.putFallback(modbusCacheKey(tunnelLabel, reqFrame), &fallbackEntry{
				Route:     tunnelLabel,
				Protocol:  "modbus",
				Summary:   formatModbusSummary(reqFrame),
				UpdatedAt: time.Now(),
				RawFrame:  rawCopy,
			})
		}
	}
}

func readModbusFrame(r io.Reader) ([]byte, error) {
	var hdr [6]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return nil, err
	}
	if binary.BigEndian.Uint16(hdr[2:4]) != 0 {
		return nil, errors.New("invalid modbus protocol id")
	}
	length := int(binary.BigEndian.Uint16(hdr[4:6]))
	if length < 2 || length > 260 {
		return nil, errors.New("invalid modbus length")
	}
	frame := make([]byte, 6+length)
	copy(frame[:6], hdr[:])
	if _, err := io.ReadFull(r, frame[6:]); err != nil {
		return nil, err
	}
	return frame, nil
}

func isModbusCacheableFC(fc byte) bool {
	switch fc {
	case 1, 2, 3, 4, 7, 11, 12, 17, 20, 24, 43:
		return true
	default:
		return false
	}
}

func modbusFunctionName(fc byte) string {
	switch fc & 0x7f {
	case 1:
		return "Read Coils"
	case 2:
		return "Read Discrete Inputs"
	case 3:
		return "Read Holding Regs"
	case 4:
		return "Read Input Regs"
	case 5:
		return "Write Single Coil"
	case 6:
		return "Write Single Reg"
	case 15:
		return "Write Multiple Coils"
	case 16:
		return "Write Multiple Regs"
	case 23:
		return "Read/Write Regs"
	default:
		return fmt.Sprintf("FC%02d", fc&0x7f)
	}
}

func formatModbusSummary(frame []byte) string {
	if len(frame) < 8 {
		return "Modbus Frame"
	}
	unit := frame[6]
	fc := frame[7]
	name := modbusFunctionName(fc)
	if len(frame) >= 12 {
		addr := binary.BigEndian.Uint16(frame[8:10])
		val := binary.BigEndian.Uint16(frame[10:12])
		if fc >= 1 && fc <= 4 {
			return fmt.Sprintf("Unit %d · FC%02d %s @%d (x%d)", unit, fc, name, addr, val)
		}
		return fmt.Sprintf("Unit %d · FC%02d %s @%d (0x%04X)", unit, fc, name, addr, val)
	}
	return fmt.Sprintf("Unit %d · FC%02d %s", unit, fc, name)
}

func formatHexBytes(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	var sb strings.Builder
	for i, v := range b {
		if i > 0 {
			sb.WriteByte(' ')
		}
		fmt.Fprintf(&sb, "%02X", v)
	}
	return sb.String()
}

func httpCacheKey(tunnelLabel, method, path string) string {
	return tunnelLabel + "|http|" + method + "|" + path
}

func modbusCacheKey(tunnelLabel string, reqFrame []byte) string {
	if len(reqFrame) < 8 {
		return ""
	}
	return tunnelLabel + "|modbus|" + hex.EncodeToString(reqFrame[6:])
}

type readDeadliner interface {
	SetReadDeadline(time.Time) error
}

// HandleStreamErrorForUser returns a StreamErrorHandler that records unreachable-target
// failures in the Inspector and serves the last valid cached response when enabled.
func (h *Hub) HandleStreamErrorForUser(user string) func(direction, tunnelLabel, targetAddr string, src io.ReadWriteCloser, err error) {
	return func(direction, tunnelLabel, targetAddr string, src io.ReadWriteCloser, dialErr error) {
		errText := "connection failed"
		if dialErr != nil {
			errText = dialErr.Error()
		}
		now := time.Now()

		if src == nil {
			h.AddExchange(&HTTPExchange{
				Timestamp:  now,
				User:       user,
				Tunnel:     tunnelLabel,
				Direction:  direction,
				TargetAddr: targetAddr,
				Protocol:   "tcp",
				Method:     "TCP",
				Host:       targetAddr,
				Path:       tunnelLabel,
				Proto:      "TCP",
				StatusCode: 502,
				Status:     "502 Unreachable",
				Error:      errText,
			})
			return
		}

		if dl, ok := src.(readDeadliner); ok {
			_ = dl.SetReadDeadline(time.Now().Add(2 * time.Second))
		}

		proto, prefix := sniffStreamProtocol(src)
		switch proto {
		case "http":
			h.handleHTTPErrorFallback(user, direction, tunnelLabel, targetAddr, prefix, src, errText)
		case "modbus":
			h.handleModbusErrorFallback(user, direction, tunnelLabel, targetAddr, prefix, src, errText)
		default:
			h.AddExchange(&HTTPExchange{
				Timestamp:   now,
				User:        user,
				Tunnel:      tunnelLabel,
				Direction:   direction,
				TargetAddr:  targetAddr,
				Protocol:    "tcp",
				Method:      "TCP",
				Host:        targetAddr,
				Path:        tunnelLabel,
				Proto:       "TCP",
				ReqBody:     formatHexBytes(prefix),
				ReqBodySize: int64(len(prefix)),
				StatusCode:  502,
				Status:      "502 Unreachable",
				Error:       errText,
			})
		}
	}
}

func (h *Hub) handleHTTPErrorFallback(user, direction, tunnelLabel, targetAddr string, prefix []byte, src io.ReadWriteCloser, errText string) {
	reqStart := time.Now()
	reqBR := bufio.NewReaderSize(io.MultiReader(bytes.NewReader(prefix), src), 8192)
	req, err := http.ReadRequest(reqBR)
	if err != nil {
		h.AddExchange(&HTTPExchange{
			Timestamp:  reqStart,
			User:       user,
			Tunnel:     tunnelLabel,
			Direction:  direction,
			TargetAddr: targetAddr,
			Protocol:   "http",
			Method:     "HTTP",
			Host:       targetAddr,
			Path:       tunnelLabel,
			StatusCode: 502,
			Status:     "502 Bad Gateway",
			Error:      errText,
		})
		return
	}
	reqBody, _, reqSize, reqTrunc, reqBin, _ := readLimitedBody(req.Body, maxCaptureBody)
	_ = req.Body.Close()

	path := req.URL.RequestURI()
	if path == "" {
		path = "/"
	}

	if rule := h.resolveFallbackRule(tunnelLabel); rule != nil && rule.Enabled {
		var entry *fallbackEntry
		fbTag := "cached"
		switch rule.Mode {
		case "zero":
			fbTag = "zero"
			raw := []byte(`{"value":0}`)
			entry = &fallbackEntry{
				Protocol:   "http",
				StatusCode: http.StatusOK,
				Status:     "200 OK",
				Headers:    map[string][]string{"Content-Type": {"application/json"}},
				RawBody:    raw,
				BodyText:   string(raw),
				BodySize:   int64(len(raw)),
			}
		case "custom":
			fbTag = "custom"
			code := rule.HTTPStatusCode
			if code <= 0 {
				code = http.StatusOK
			}
			ct := strings.TrimSpace(rule.HTTPContentType)
			if ct == "" {
				ct = "application/json"
			}
			raw := []byte(rule.HTTPBody)
			entry = &fallbackEntry{
				Protocol:   "http",
				StatusCode: code,
				Status:     fmt.Sprintf("%d %s", code, http.StatusText(code)),
				Headers:    map[string][]string{"Content-Type": {ct}},
				RawBody:    raw,
				BodyText:   rule.HTTPBody,
				BodySize:   int64(len(raw)),
			}
		default:
			entry = h.getFallback(httpCacheKey(tunnelLabel, req.Method, path))
		}

		if entry != nil {
			if writeErr := writeCachedHTTPResponse(src, entry, fbTag); writeErr == nil {
				respHdr := cloneHeader(http.Header(entry.Headers))
				respHdr["X-Chisel-Fallback"] = []string{fbTag}
				h.AddExchange(&HTTPExchange{
					Timestamp:       reqStart,
					User:            user,
					Tunnel:          tunnelLabel,
					Direction:       direction,
					TargetAddr:      targetAddr,
					Protocol:        "http",
					Method:          req.Method,
					Host:            req.Host,
					Path:            path,
					Proto:           req.Proto,
					ReqHeaders:      cloneHeader(req.Header),
					ReqBody:         reqBody,
					ReqBodySize:     reqSize,
					ReqTruncated:    reqTrunc,
					ReqBinary:       reqBin,
					StatusCode:      entry.StatusCode,
					Status:          entry.Status,
					RespHeaders:     respHdr,
					RespBody:        entry.BodyText,
					RespBodySize:    entry.BodySize,
					RespBinary:      entry.Binary,
					DurationMs:      time.Since(reqStart).Milliseconds(),
					Error:           errText,
					ServedFromCache: true,
				})
				return
			}
		}
	}

	h.AddExchange(&HTTPExchange{
		Timestamp:    reqStart,
		User:         user,
		Tunnel:       tunnelLabel,
		Direction:    direction,
		TargetAddr:   targetAddr,
		Protocol:     "http",
		Method:       req.Method,
		Host:         req.Host,
		Path:         path,
		Proto:        req.Proto,
		ReqHeaders:   cloneHeader(req.Header),
		ReqBody:      reqBody,
		ReqBodySize:  reqSize,
		ReqTruncated: reqTrunc,
		ReqBinary:    reqBin,
		StatusCode:   502,
		Status:       "502 Bad Gateway",
		Error:        errText,
	})
}

func writeCachedHTTPResponse(w io.Writer, entry *fallbackEntry, fallbackTag string) error {
	var buf bytes.Buffer
	statusLine := entry.Status
	if statusLine == "" {
		statusLine = fmt.Sprintf("%d %s", entry.StatusCode, http.StatusText(entry.StatusCode))
	}
	fmt.Fprintf(&buf, "HTTP/1.1 %s\r\n", statusLine)
	for k, vals := range entry.Headers {
		if isHopByHopHeader(k) {
			continue
		}
		for _, v := range vals {
			fmt.Fprintf(&buf, "%s: %s\r\n", k, v)
		}
	}
	if fallbackTag == "" {
		fallbackTag = "cached"
	}
	fmt.Fprintf(&buf, "X-Chisel-Fallback: %s\r\n", fallbackTag)
	fmt.Fprintf(&buf, "Content-Length: %d\r\n", len(entry.RawBody))
	buf.WriteString("Connection: close\r\n\r\n")
	buf.Write(entry.RawBody)
	_, err := w.Write(buf.Bytes())
	return err
}

func wrapModbusPDU(reqFrame, data []byte) []byte {
	byteCount := len(data)
	reply := make([]byte, 9+byteCount)
	reply[0] = reqFrame[0]
	reply[1] = reqFrame[1]
	reply[2] = 0x00
	reply[3] = 0x00
	binary.BigEndian.PutUint16(reply[4:6], uint16(3+byteCount))
	reply[6] = reqFrame[6]
	reply[7] = reqFrame[7]
	reply[8] = byte(byteCount)
	copy(reply[9:], data)
	return reply
}

func parseHexByteString(s string) ([]byte, bool) {
	clean := strings.TrimSpace(s)
	if len(clean) >= 4 && strings.EqualFold(clean[:4], "hex:") {
		clean = clean[4:]
	} else {
		// Auto-detect spaced hex byte pairs like "00 00 00 00"
		fields := strings.Fields(strings.ReplaceAll(clean, ",", " "))
		if len(fields) == 0 {
			return nil, false
		}
		for _, f := range fields {
			if len(f) != 2 {
				return nil, false
			}
			if _, err := hex.DecodeString(f); err != nil {
				return nil, false
			}
		}
		clean = strings.Join(fields, "")
	}
	clean = strings.NewReplacer(" ", "", "\t", "", "\n", "", "\r", "", ":", "", ",", "").Replace(clean)
	if clean == "" || len(clean)%2 != 0 {
		return nil, false
	}
	b, err := hex.DecodeString(clean)
	if err != nil {
		return nil, false
	}
	return b, true
}

func buildModbusFallbackFrame(reqFrame []byte, mode, customVal string) ([]byte, bool) {
	if len(reqFrame) < 12 {
		return nil, false
	}
	fc := reqFrame[7]
	qty := int(binary.BigEndian.Uint16(reqFrame[10:12]))
	var byteCount int
	switch fc {
	case 1, 2:
		byteCount = (qty + 7) / 8
	case 3, 4:
		byteCount = qty * 2
	default:
		return nil, false
	}
	if byteCount <= 0 || byteCount > 250 {
		return nil, false
	}

	if mode == "zero" || strings.TrimSpace(customVal) == "" {
		return wrapModbusPDU(reqFrame, make([]byte, byteCount)), true
	}

	if rawHex, ok := parseHexByteString(customVal); ok {
		if len(rawHex) >= 8 && rawHex[2] == 0x00 && rawHex[3] == 0x00 && len(rawHex)-6 == int(binary.BigEndian.Uint16(rawHex[4:6])) {
			reply := make([]byte, len(rawHex))
			copy(reply, rawHex)
			reply[0] = reqFrame[0]
			reply[1] = reqFrame[1]
			return reply, true
		}
		data := make([]byte, byteCount)
		copy(data, rawHex)
		return wrapModbusPDU(reqFrame, data), true
	}

	parts := strings.FieldsFunc(customVal, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t' || r == '\n'
	})
	var nums []int64
	for _, p := range parts {
		v, err := strconv.ParseInt(strings.TrimSpace(p), 0, 64)
		if err != nil {
			return nil, false
		}
		nums = append(nums, v)
	}
	if len(nums) == 0 {
		return wrapModbusPDU(reqFrame, make([]byte, byteCount)), true
	}

	data := make([]byte, byteCount)
	if (fc == 3 || fc == 4) && len(nums) == 1 && qty == 2 {
		binary.BigEndian.PutUint32(data[0:4], uint32(int32(nums[0])))
		return wrapModbusPDU(reqFrame, data), true
	}
	if fc == 3 || fc == 4 {
		for i, v := range nums {
			off := i * 2
			if off+2 > len(data) {
				break
			}
			binary.BigEndian.PutUint16(data[off:off+2], uint16(int16(v)))
		}
		return wrapModbusPDU(reqFrame, data), true
	}
	// Coils / discrete inputs: treat each number as non-zero = 1 bit
	for i, v := range nums {
		if i >= qty {
			break
		}
		if v != 0 {
			data[i/8] |= 1 << uint(i%8)
		}
	}
	return wrapModbusPDU(reqFrame, data), true
}

func encodeModbusPatchBytes(fc byte, customVal string) ([]byte, bool) {
	clean := strings.TrimSpace(customVal)
	if clean == "" {
		if fc == 1 || fc == 2 {
			return []byte{0x00}, true
		}
		return []byte{0x00, 0x00}, true
	}
	if rawHex, ok := parseHexByteString(clean); ok {
		return rawHex, true
	}
	parts := strings.FieldsFunc(clean, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t' || r == '\n'
	})
	if len(parts) == 0 {
		return nil, false
	}
	if fc == 3 || fc == 4 {
		out := make([]byte, len(parts)*2)
		for i, p := range parts {
			v, err := strconv.ParseInt(strings.TrimSpace(p), 0, 64)
			if err != nil {
				return nil, false
			}
			binary.BigEndian.PutUint16(out[i*2:i*2+2], uint16(int16(v)))
		}
		return out, true
	}
	// Coils / discrete inputs: 1 byte per bitmask or packed bytes
	out := make([]byte, (len(parts)+7)/8)
	for i, p := range parts {
		v, err := strconv.ParseInt(strings.TrimSpace(p), 0, 64)
		if err != nil {
			return nil, false
		}
		if v != 0 {
			out[i/8] |= 1 << uint(i%8)
		}
	}
	return out, true
}

func applyModbusOverrides(overrides []ModbusOverride, reqFrame, baseReply []byte) ([]byte, []string, bool) {
	if len(overrides) == 0 || len(reqFrame) < 12 {
		return nil, nil, false
	}
	unitID := int(reqFrame[6])
	fc := int(reqFrame[7])
	reqStart := int(binary.BigEndian.Uint16(reqFrame[8:10]))
	reqQty := int(binary.BigEndian.Uint16(reqFrame[10:12]))

	var fullMatch *ModbusOverride
	bestFullScore := -1
	type patchSpec struct {
		ov  ModbusOverride
		idx int
	}
	var patches []patchSpec

	for i := range overrides {
		ov := overrides[i]
		if ov.UnitID >= 0 && ov.UnitID != unitID {
			continue
		}
		if ov.FunctionCode > 0 && ov.FunctionCode != fc {
			continue
		}

		if ov.RegIndex != nil {
			if ov.Address != reqStart {
				continue
			}
			if ov.Quantity > 0 && ov.Quantity != reqQty {
				continue
			}
			if *ov.RegIndex >= 0 && *ov.RegIndex < reqQty {
				patches = append(patches, patchSpec{ov: ov, idx: *ov.RegIndex})
			}
			continue
		}

		if ov.Address == reqStart && (ov.Quantity <= 0 || ov.Quantity == reqQty) {
			score := 0
			if ov.UnitID >= 0 {
				score += 1
			}
			if ov.FunctionCode > 0 {
				score += 2
			}
			if ov.Quantity > 0 {
				score += 4
			}
			if score > bestFullScore {
				bestFullScore = score
				cp := ov
				fullMatch = &cp
			}
			continue
		}

		// Auto-offset when override address falls inside the bulk request range
		if ov.Address > reqStart && ov.Address < reqStart+reqQty && (fc == 3 || fc == 4) {
			patches = append(patches, patchSpec{ov: ov, idx: ov.Address - reqStart})
		}
	}

	var reply []byte
	var labels []string
	if fullMatch != nil {
		built, ok := buildModbusFallbackFrame(reqFrame, "custom", fullMatch.Value)
		if !ok {
			return nil, nil, false
		}
		reply = built
		if fullMatch.Label != "" {
			labels = append(labels, fullMatch.Label)
		}
	} else if len(patches) > 0 && len(baseReply) >= 9 {
		reply = make([]byte, len(baseReply))
		copy(reply, baseReply)
	} else {
		return nil, nil, false
	}

	appliedAny := fullMatch != nil
	for _, p := range patches {
		patchBytes, ok := encodeModbusPatchBytes(byte(fc), p.ov.Value)
		if !ok || len(patchBytes) == 0 {
			continue
		}
		offset := 9 + p.idx*2
		if fc == 1 || fc == 2 {
			offset = 9 + p.idx/8
		}
		if offset >= len(reply) {
			continue
		}
		avail := len(reply) - offset
		n := len(patchBytes)
		if n > avail {
			n = avail
		}
		copy(reply[offset:offset+n], patchBytes[:n])
		appliedAny = true
		if p.ov.Label != "" {
			labels = append(labels, p.ov.Label)
		}
	}

	if !appliedAny {
		return nil, nil, false
	}
	return reply, labels, true
}

func (h *Hub) handleModbusErrorFallback(user, direction, tunnelLabel, targetAddr string, prefix []byte, src io.ReadWriteCloser, errText string) {
	firstReader := io.MultiReader(bytes.NewReader(prefix), src)
	deadlineEnd := time.Now().Add(4 * time.Second)
	for i := 0; i < 16 && time.Now().Before(deadlineEnd); i++ {
		var r io.Reader = src
		if i == 0 {
			r = firstReader
		} else if dl, ok := src.(readDeadliner); ok {
			_ = dl.SetReadDeadline(time.Now().Add(400 * time.Millisecond))
		}

		reqFrame, err := readModbusFrame(r)
		if err != nil {
			return
		}
		reqStart := time.Now()
		reqHex := formatHexBytes(reqFrame)
		reqHeaders, reqParsed := parseModbusRequest(reqFrame)

		if rule := h.resolveFallbackRule(tunnelLabel); rule != nil && rule.Enabled {
			var baseReply []byte
			var statusLabel string
			switch rule.Mode {
			case "zero", "custom":
				if built, ok := buildModbusFallbackFrame(reqFrame, rule.Mode, rule.ModbusValue); ok {
					baseReply = built
					statusLabel = "200 Fallback (" + rule.Mode + ")"
				}
			default:
				if entry := h.getFallback(modbusCacheKey(tunnelLabel, reqFrame)); entry != nil && len(entry.RawFrame) >= 8 {
					baseReply = make([]byte, len(entry.RawFrame))
					copy(baseReply, entry.RawFrame)
					baseReply[0] = reqFrame[0]
					baseReply[1] = reqFrame[1]
					statusLabel = "200 Cached Fallback"
				}
			}

			reply := baseReply
			if patched, labels, ok := applyModbusOverrides(rule.ModbusOverrides, reqFrame, baseReply); ok {
				reply = patched
				if len(labels) > 0 {
					statusLabel = fmt.Sprintf("200 Fallback (%s)", strings.Join(labels, ", "))
				} else {
					statusLabel = "200 Fallback Override"
				}
			}

			if len(reply) >= 8 {
				if _, writeErr := src.Write(reply); writeErr == nil {
					respHeaders, respParsed := parseModbusResponse(reqFrame, reply)
					h.AddExchange(&HTTPExchange{
						Timestamp:       reqStart,
						User:            user,
						Tunnel:          tunnelLabel,
						Direction:       direction,
						TargetAddr:      targetAddr,
						Protocol:        "modbus",
						Method:          "MODBUS",
						Host:            targetAddr,
						Path:            formatModbusSummary(reqFrame),
						Proto:           "Modbus/TCP",
						ReqHeaders:      reqHeaders,
						ReqParsed:       reqParsed,
						ReqBody:         reqHex,
						ReqBodySize:     int64(len(reqFrame)),
						StatusCode:      200,
						Status:          statusLabel,
						RespHeaders:     respHeaders,
						RespParsed:      respParsed,
						RespBody:        formatHexBytes(reply),
						RespBodySize:    int64(len(reply)),
						DurationMs:      time.Since(reqStart).Milliseconds(),
						Error:           errText,
						ServedFromCache: true,
					})
					continue
				}
			}
		}

		h.AddExchange(&HTTPExchange{
			Timestamp:   reqStart,
			User:        user,
			Tunnel:      tunnelLabel,
			Direction:   direction,
			TargetAddr:  targetAddr,
			Protocol:    "modbus",
			Method:      "MODBUS",
			Host:        targetAddr,
			Path:        formatModbusSummary(reqFrame),
			Proto:       "Modbus/TCP",
			ReqHeaders:  reqHeaders,
			ReqParsed:   reqParsed,
			ReqBody:     reqHex,
			ReqBodySize: int64(len(reqFrame)),
			StatusCode:  502,
			Status:      "502 Unreachable",
			Error:       errText,
		})
		return
	}
}

func modbusExceptionText(code byte) string {
	switch code {
	case 0x01:
		return "Illegal Function"
	case 0x02:
		return "Illegal Data Address"
	case 0x03:
		return "Illegal Data Value"
	case 0x04:
		return "Server Device Failure"
	case 0x05:
		return "Acknowledge"
	case 0x06:
		return "Server Device Busy"
	case 0x0A:
		return "Gateway Path Unavailable"
	case 0x0B:
		return "Gateway Target Device Failed to Respond"
	default:
		return fmt.Sprintf("Exception 0x%02X", code)
	}
}

func modbusMBAPHeaders(frame []byte) map[string][]string {
	if len(frame) < 8 {
		return nil
	}
	txID := binary.BigEndian.Uint16(frame[0:2])
	protoID := binary.BigEndian.Uint16(frame[2:4])
	length := binary.BigEndian.Uint16(frame[4:6])
	unitID := frame[6]
	fc := frame[7]
	fcStr := fmt.Sprintf("0x%02X (%d - %s)", fc, fc&0x7f, modbusFunctionName(fc))
	if fc&0x80 != 0 {
		fcStr = fmt.Sprintf("0x%02X (Exception for FC%02d - %s)", fc, fc&0x7f, modbusFunctionName(fc))
	}
	return map[string][]string{
		"Transaction-ID": {fmt.Sprintf("0x%04X (%d)", txID, txID)},
		"Protocol-ID":    {fmt.Sprintf("0x%04X (Modbus TCP)", protoID)},
		"Length":         {fmt.Sprintf("%d bytes", length)},
		"Unit-ID":        {fmt.Sprintf("%d (0x%02X)", unitID, unitID)},
		"Function-Code":  {fcStr},
	}
}

func formatModbusRegisters(startAddr uint16, data []byte) string {
	regCount := len(data) / 2
	if regCount == 0 {
		return ""
	}
	var sb strings.Builder
	for i := 0; i < regCount; i++ {
		off := i * 2
		u16 := binary.BigEndian.Uint16(data[off : off+2])
		i16 := int16(u16)
		addr := startAddr + uint16(i)
		fmt.Fprintf(&sb, "Reg[%d] (addr %d): 0x%04X | uint16=%-5d | int16=%d", i, addr, u16, u16, i16)
		if i%2 == 0 && off+4 <= len(data) {
			u32 := binary.BigEndian.Uint32(data[off : off+4])
			i32 := int32(u32)
			f32 := math.Float32frombits(u32)
			fmt.Fprintf(&sb, "   ||  32-bit: uint32=%d, int32=%d, float32=%g", u32, i32, f32)
		}
		sb.WriteByte('\n')
	}
	if ascii, ok := formatModbusASCII(data); ok {
		fmt.Fprintf(&sb, "ASCII: %q\n", ascii)
	}
	return strings.TrimRight(sb.String(), "\n")
}

func formatModbusASCII(data []byte) (string, bool) {
	if len(data) < 2 {
		return "", false
	}
	var sb strings.Builder
	hasPrintable := false
	for _, b := range data {
		if b == 0x00 {
			continue
		}
		if b < 0x20 || b > 0x7e {
			return "", false
		}
		hasPrintable = true
		sb.WriteByte(b)
	}
	return sb.String(), hasPrintable
}

func formatModbusCoils(startAddr uint16, data []byte, maxCoils int) string {
	totalBits := len(data) * 8
	if maxCoils > 0 && maxCoils < totalBits {
		totalBits = maxCoils
	}
	var sb strings.Builder
	for i := 0; i < totalBits; i++ {
		byteIdx := i / 8
		bitIdx := uint(i % 8)
		state := "OFF (0)"
		if (data[byteIdx] & (1 << bitIdx)) != 0 {
			state = "ON  (1)"
		}
		fmt.Fprintf(&sb, "Bit[%d] (addr %d): %s\n", i, startAddr+uint16(i), state)
	}
	return strings.TrimRight(sb.String(), "\n")
}

func parseModbusRequest(frame []byte) (map[string][]string, string) {
	hdrs := modbusMBAPHeaders(frame)
	if hdrs == nil {
		return nil, ""
	}
	fc := frame[7]
	var lines []string
	switch fc {
	case 1, 2, 3, 4:
		if len(frame) >= 12 {
			addr := binary.BigEndian.Uint16(frame[8:10])
			qty := binary.BigEndian.Uint16(frame[10:12])
			hdrs["Start-Address"] = []string{fmt.Sprintf("%d (0x%04X)", addr, addr)}
			hdrs["Quantity"] = []string{fmt.Sprintf("%d", qty)}
			lines = append(lines, fmt.Sprintf("%s: start=%d (0x%04X), quantity=%d", modbusFunctionName(fc), addr, addr, qty))
		}
	case 5:
		if len(frame) >= 12 {
			addr := binary.BigEndian.Uint16(frame[8:10])
			val := binary.BigEndian.Uint16(frame[10:12])
			coilState := fmt.Sprintf("0x%04X", val)
			if val == 0xFF00 {
				coilState = "ON (0xFF00)"
			} else if val == 0x0000 {
				coilState = "OFF (0x0000)"
			}
			hdrs["Address"] = []string{fmt.Sprintf("%d (0x%04X)", addr, addr)}
			hdrs["Value"] = []string{coilState}
			lines = append(lines, fmt.Sprintf("Write Single Coil: addr=%d, value=%s", addr, coilState))
		}
	case 6:
		if len(frame) >= 12 {
			addr := binary.BigEndian.Uint16(frame[8:10])
			u16 := binary.BigEndian.Uint16(frame[10:12])
			hdrs["Address"] = []string{fmt.Sprintf("%d (0x%04X)", addr, addr)}
			hdrs["Value"] = []string{fmt.Sprintf("0x%04X (uint16=%d, int16=%d)", u16, u16, int16(u16))}
			lines = append(lines, fmt.Sprintf("Write Single Reg: addr=%d -> 0x%04X | uint16=%d | int16=%d", addr, u16, u16, int16(u16)))
		}
	case 15:
		if len(frame) >= 13 {
			addr := binary.BigEndian.Uint16(frame[8:10])
			qty := binary.BigEndian.Uint16(frame[10:12])
			bc := int(frame[12])
			hdrs["Start-Address"] = []string{fmt.Sprintf("%d (0x%04X)", addr, addr)}
			hdrs["Quantity"] = []string{fmt.Sprintf("%d", qty)}
			hdrs["Byte-Count"] = []string{fmt.Sprintf("%d", bc)}
			if len(frame) >= 13+bc {
				lines = append(lines, formatModbusCoils(addr, frame[13:13+bc], int(qty)))
			}
		}
	case 16:
		if len(frame) >= 13 {
			addr := binary.BigEndian.Uint16(frame[8:10])
			qty := binary.BigEndian.Uint16(frame[10:12])
			bc := int(frame[12])
			hdrs["Start-Address"] = []string{fmt.Sprintf("%d (0x%04X)", addr, addr)}
			hdrs["Quantity"] = []string{fmt.Sprintf("%d", qty)}
			hdrs["Byte-Count"] = []string{fmt.Sprintf("%d", bc)}
			if len(frame) >= 13+bc {
				lines = append(lines, formatModbusRegisters(addr, frame[13:13+bc]))
			}
		}
	}
	return hdrs, strings.Join(lines, "\n")
}

func parseModbusResponse(reqFrame, respFrame []byte) (map[string][]string, string) {
	hdrs := modbusMBAPHeaders(respFrame)
	if hdrs == nil {
		return nil, ""
	}
	fc := respFrame[7]
	if fc&0x80 != 0 {
		if len(respFrame) >= 9 {
			exCode := respFrame[8]
			exDesc := modbusExceptionText(exCode)
			hdrs["Exception-Code"] = []string{fmt.Sprintf("0x%02X (%s)", exCode, exDesc)}
			return hdrs, fmt.Sprintf("Modbus Exception: FC%02d failed with 0x%02X (%s)", fc&0x7f, exCode, exDesc)
		}
		return hdrs, "Modbus Exception"
	}

	var startAddr uint16
	var reqQty int
	if len(reqFrame) >= 12 {
		startAddr = binary.BigEndian.Uint16(reqFrame[8:10])
		reqQty = int(binary.BigEndian.Uint16(reqFrame[10:12]))
	}

	switch fc {
	case 1, 2:
		if len(respFrame) >= 9 {
			bc := int(respFrame[8])
			hdrs["Byte-Count"] = []string{fmt.Sprintf("%d", bc)}
			if len(respFrame) >= 9+bc {
				return hdrs, formatModbusCoils(startAddr, respFrame[9:9+bc], reqQty)
			}
		}
	case 3, 4:
		if len(respFrame) >= 9 {
			bc := int(respFrame[8])
			hdrs["Byte-Count"] = []string{fmt.Sprintf("%d (%d registers)", bc, bc/2)}
			if len(respFrame) >= 9+bc {
				return hdrs, formatModbusRegisters(startAddr, respFrame[9:9+bc])
			}
		}
	case 5, 6:
		if len(respFrame) >= 12 {
			addr := binary.BigEndian.Uint16(respFrame[8:10])
			val := binary.BigEndian.Uint16(respFrame[10:12])
			hdrs["Address"] = []string{fmt.Sprintf("%d (0x%04X)", addr, addr)}
			hdrs["Value"] = []string{fmt.Sprintf("0x%04X (uint16=%d)", val, val)}
			return hdrs, fmt.Sprintf("Ack %s: addr=%d, value=0x%04X (uint16=%d, int16=%d)", modbusFunctionName(fc), addr, val, val, int16(val))
		}
	case 15, 16:
		if len(respFrame) >= 12 {
			addr := binary.BigEndian.Uint16(respFrame[8:10])
			qty := binary.BigEndian.Uint16(respFrame[10:12])
			hdrs["Start-Address"] = []string{fmt.Sprintf("%d (0x%04X)", addr, addr)}
			hdrs["Quantity"] = []string{fmt.Sprintf("%d", qty)}
			return hdrs, fmt.Sprintf("Ack %s: start=%d, quantity=%d", modbusFunctionName(fc), addr, qty)
		}
	}
	return hdrs, ""
}

// readLimitedBody reads up to limit bytes for capture and drains the rest so
// HTTP/1.1 keep-alive framing remains aligned on subsequent requests.
func readLimitedBody(r io.ReadCloser, limit int64) (content string, rawCopy []byte, total int64, truncated bool, binary bool, err error) {
	if r == nil {
		return "", nil, 0, false, false, nil
	}
	var buf bytes.Buffer
	tmp := make([]byte, 4096)
	for {
		n, readErr := r.Read(tmp)
		if n > 0 {
			total += int64(n)
			rem := limit - int64(buf.Len())
			if rem > 0 {
				take := int64(n)
				if take > rem {
					take = rem
					truncated = true
				}
				buf.Write(tmp[:take])
			} else {
				truncated = true
			}
		}
		if readErr != nil {
			if readErr == io.EOF {
				break
			}
			return "", nil, total, truncated, false, readErr
		}
	}

	raw := buf.Bytes()
	if len(raw) == 0 {
		return "", nil, total, truncated, false, nil
	}
	rawCopy = make([]byte, len(raw))
	copy(rawCopy, raw)
	if isBinaryPayload(raw) {
		return base64.StdEncoding.EncodeToString(raw), rawCopy, total, truncated, true, nil
	}
	return string(raw), rawCopy, total, truncated, false, nil
}

func isBinaryPayload(b []byte) bool {
	if !utf8.Valid(b) {
		return true
	}
	return bytes.IndexByte(b, 0) >= 0
}

func cloneHeader(hdr http.Header) map[string][]string {
	out := make(map[string][]string, len(hdr))
	for k, vals := range hdr {
		cp := make([]string, len(vals))
		copy(cp, vals)
		out[k] = cp
	}
	return out
}

func isHopByHopHeader(k string) bool {
	switch strings.ToLower(k) {
	case "connection", "proxy-connection", "keep-alive", "transfer-encoding", "upgrade", "content-length", "te", "trailer":
		return true
	default:
		return false
	}
}

// ReplayExchange re-sends a previously captured HTTP exchange against its recorded TargetAddr.
func (h *Hub) ReplayExchange(ctx context.Context, id int64, opts *ReplayOptions) (*HTTPExchange, error) {
	orig := h.GetExchange(id)
	if orig == nil {
		return nil, fmt.Errorf("request #%d not found", id)
	}
	if orig.Protocol != "" && orig.Protocol != "http" {
		return nil, fmt.Errorf("replay is only supported for HTTP exchanges (got %s)", orig.Protocol)
	}
	if orig.TargetAddr == "" {
		return nil, fmt.Errorf("request #%d has no replay target address", id)
	}

	method := orig.Method
	path := orig.Path
	headers := orig.ReqHeaders
	bodyText := orig.ReqBody
	isBinary := orig.ReqBinary

	if opts != nil {
		if m := strings.TrimSpace(opts.Method); m != "" {
			method = strings.ToUpper(m)
		}
		if p := strings.TrimSpace(opts.Path); p != "" {
			path = p
		}
		if opts.Headers != nil {
			headers = opts.Headers
		}
		if opts.Body != nil {
			bodyText = *opts.Body
			isBinary = false
		}
	}

	if path == "" {
		path = "/"
	} else if !strings.HasPrefix(path, "/") && path != "*" {
		path = "/" + path
	}

	var bodyBytes []byte
	if bodyText != "" {
		if isBinary {
			dec, err := base64.StdEncoding.DecodeString(bodyText)
			if err != nil {
				bodyBytes = []byte(bodyText)
			} else {
				bodyBytes = dec
			}
		} else {
			bodyBytes = []byte(bodyText)
		}
	}

	var bodyReader io.Reader
	if len(bodyBytes) > 0 {
		bodyReader = bytes.NewReader(bodyBytes)
	}

	targetURL := "http://" + orig.TargetAddr + path
	req, err := http.NewRequestWithContext(ctx, method, targetURL, bodyReader)
	if err != nil {
		return nil, fmt.Errorf("invalid replay request: %w", err)
	}

	hostOverride := ""
	for k, vals := range headers {
		if isHopByHopHeader(k) {
			continue
		}
		if strings.EqualFold(k, "host") {
			if len(vals) > 0 {
				hostOverride = vals[0]
			}
			continue
		}
		for _, v := range vals {
			req.Header.Add(k, v)
		}
	}
	if hostOverride != "" {
		req.Host = hostOverride
	} else if orig.Host != "" {
		req.Host = orig.Host
	}

	client := &http.Client{
		Timeout: 15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("replay failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, _, respSize, respTrunc, respBin, err := readLimitedBody(resp.Body, maxCaptureBody)
	if err != nil {
		return nil, fmt.Errorf("failed reading replay response: %w", err)
	}

	durationMs := time.Since(start).Milliseconds()
	if durationMs < 0 {
		durationMs = 0
	}

	reqBodyCap := bodyText
	if len(bodyBytes) > maxCaptureBody {
		reqBodyCap = string(bodyBytes[:maxCaptureBody])
	}

	replayed := &HTTPExchange{
		Timestamp:     start,
		User:          orig.User,
		Tunnel:        orig.Tunnel,
		Direction:     orig.Direction,
		TargetAddr:    orig.TargetAddr,
		Protocol:      "http",
		Method:        method,
		Host:          req.Host,
		Path:          path,
		Proto:         "HTTP/1.1",
		ReqHeaders:    cloneHeader(req.Header),
		ReqBody:       reqBodyCap,
		ReqBodySize:   int64(len(bodyBytes)),
		ReqTruncated:  len(bodyBytes) > maxCaptureBody,
		ReqBinary:     isBinary,
		StatusCode:    resp.StatusCode,
		Status:        resp.Status,
		RespHeaders:   cloneHeader(resp.Header),
		RespBody:      respBody,
		RespBodySize:  respSize,
		RespTruncated: respTrunc,
		RespBinary:    respBin,
		DurationMs:    durationMs,
		ReplayedFrom:  orig.ID,
	}

	// Inbound replays traverse the tunnel listener itself, which captures them
	// passively if capture is enabled. Record directly otherwise to avoid duplicates.
	if orig.Direction == "outbound" || !h.IsCaptureEnabled() {
		h.AddExchange(replayed)
	} else {
		replayed.ID = h.nextExchangeID.Add(1)
	}

	return replayed, nil
}
