package admin

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	maxCaptureBody = 64 * 1024 // 64 KiB cap per captured request/response body
	maxExchanges   = 200       // Ring buffer limit for captured HTTP exchanges
	streamQueueCap = 64        // Max queued chunks per direction before non-blocking drop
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

// HTTPExchange represents a captured HTTP/1.1 request and response pair.
type HTTPExchange struct {
	ID           int64               `json:"id"`
	Timestamp    time.Time           `json:"timestamp"`
	User         string              `json:"user,omitempty"`
	Tunnel       string              `json:"tunnel"`
	Direction    string              `json:"direction"`
	TargetAddr   string              `json:"targetAddr"`
	Method       string              `json:"method"`
	Host         string              `json:"host"`
	Path         string              `json:"path"`
	Proto        string              `json:"proto"`
	ReqHeaders   map[string][]string `json:"reqHeaders"`
	ReqBody      string              `json:"reqBody"`
	ReqBodySize  int64               `json:"reqBodySize"`
	ReqTruncated bool                `json:"reqTruncated"`
	ReqBinary    bool                `json:"reqBinary"`
	StatusCode   int                 `json:"statusCode"`
	Status       string              `json:"status"`
	RespHeaders  map[string][]string `json:"respHeaders"`
	RespBody     string              `json:"respBody"`
	RespBodySize int64               `json:"respBodySize"`
	RespTruncated bool               `json:"respTruncated"`
	RespBinary   bool                `json:"respBinary"`
	DurationMs   int64               `json:"durationMs"`
	ReplayedFrom int64               `json:"replayedFrom,omitempty"`
}

// HTTPExchangeSummary is a lightweight view for polling the request list.
type HTTPExchangeSummary struct {
	ID           int64     `json:"id"`
	Timestamp    time.Time `json:"timestamp"`
	User         string    `json:"user,omitempty"`
	Tunnel       string    `json:"tunnel"`
	Direction    string    `json:"direction"`
	Method       string    `json:"method"`
	Host         string    `json:"host"`
	Path         string    `json:"path"`
	StatusCode   int       `json:"statusCode"`
	DurationMs   int64     `json:"durationMs"`
	ReqBodySize  int64     `json:"reqBodySize"`
	RespBodySize int64     `json:"respBodySize"`
	ReplayedFrom int64     `json:"replayedFrom,omitempty"`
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
		ID:           e.ID,
		Timestamp:    e.Timestamp,
		User:         e.User,
		Tunnel:       e.Tunnel,
		Direction:    e.Direction,
		Method:       e.Method,
		Host:         e.Host,
		Path:         e.Path,
		StatusCode:   e.StatusCode,
		DurationMs:   e.DurationMs,
		ReqBodySize:  e.ReqBodySize,
		RespBodySize: e.RespBodySize,
		ReplayedFrom: e.ReplayedFrom,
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

// WrapPipe wraps src and dst for passive HTTP/1.1 inspection if capture is enabled.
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

		go h.inspectHTTPStream(user, direction, tunnelLabel, targetAddr, reqStream, respStream)

		wrappedSrc := &inspectRWC{inner: src, stream: reqStream}
		wrappedDst := &inspectRWC{inner: dst, stream: respStream}
		cleanup := func() {
			reqStream.Close()
			respStream.Close()
		}
		return wrappedSrc, wrappedDst, cleanup
	}
}

// sniffHTTPMethod reads initial bytes from reqStream and checks if they match
// an HTTP/1.x request method prefix. Non-HTTP protocols (TLS, SSH, raw binary)
// are rejected on the very first non-matching byte.
func sniffHTTPMethod(r io.Reader) ([]byte, bool) {
	var prefix []byte
	buf := make([]byte, 16)
	for len(prefix) < 8 {
		n, err := r.Read(buf[:8-len(prefix)])
		if n > 0 {
			prefix = append(prefix, buf[:n]...)
			s := string(prefix)
			matchedFull := false
			possiblePrefix := false
			for _, m := range httpMethods {
				if strings.HasPrefix(s, m) {
					matchedFull = true
					break
				}
				if strings.HasPrefix(m, s) {
					possiblePrefix = true
				}
			}
			if matchedFull {
				return prefix, true
			}
			if !possiblePrefix {
				return prefix, false
			}
		}
		if err != nil {
			return prefix, false
		}
	}
	return prefix, false
}

func (h *Hub) inspectHTTPStream(user, direction, tunnelLabel, targetAddr string, reqStream, respStream *chunkStream) {
	defer reqStream.Abort()
	defer respStream.Abort()

	prefix, isHTTP := sniffHTTPMethod(reqStream)
	if !isHTTP {
		return
	}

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

		reqBody, reqSize, reqTrunc, reqBin, err := readLimitedBody(req.Body, maxCaptureBody)
		_ = req.Body.Close()
		if err != nil {
			return
		}

		resp, err := http.ReadResponse(respBR, req)
		if err != nil {
			return
		}

		respBody, respSize, respTrunc, respBin, err := readLimitedBody(resp.Body, maxCaptureBody)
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

		ex := &HTTPExchange{
			Timestamp:     reqStart,
			User:          user,
			Tunnel:        tunnelLabel,
			Direction:     direction,
			TargetAddr:    targetAddr,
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
			RespHeaders:   cloneHeader(resp.Header),
			RespBody:      respBody,
			RespBodySize:  respSize,
			RespTruncated: respTrunc,
			RespBinary:    respBin,
			DurationMs:    durationMs,
		}
		h.AddExchange(ex)

		if req.Close || resp.Close {
			return
		}
	}
}

// readLimitedBody reads up to limit bytes for capture and drains the rest so
// HTTP/1.1 keep-alive framing remains aligned on subsequent requests.
func readLimitedBody(r io.ReadCloser, limit int64) (content string, total int64, truncated bool, binary bool, err error) {
	if r == nil {
		return "", 0, false, false, nil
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
			return "", total, truncated, false, readErr
		}
	}

	raw := buf.Bytes()
	if len(raw) == 0 {
		return "", total, truncated, false, nil
	}
	if isBinaryPayload(raw) {
		return base64.StdEncoding.EncodeToString(raw), total, truncated, true, nil
	}
	return string(raw), total, truncated, false, nil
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

	respBody, respSize, respTrunc, respBin, err := readLimitedBody(resp.Body, maxCaptureBody)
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
