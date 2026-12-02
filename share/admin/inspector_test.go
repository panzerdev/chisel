package admin

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jpillora/chisel/share/cio"
)

type pipeSide struct {
	net.Conn
}

func (p pipeSide) CloseWrite() error {
	return p.Conn.Close()
}

func TestInspectorPassiveHTTPKeepAlive(t *testing.T) {
	hub := NewHub("server", "1.0.0-test", "go1.25")

	clientLeft, pipeSrc := net.Pipe()
	pipeDst, serverRight := net.Pipe()

	wrappedSrc, wrappedDst, cleanup := hub.WrapPipeForUser("alice")("outbound", "127.0.0.1:8080", "127.0.0.1:8080", pipeSide{pipeSrc}, pipeSide{pipeDst})

	var pipeWG sync.WaitGroup
	pipeWG.Add(1)
	go func() {
		defer pipeWG.Done()
		defer cleanup()
		cio.Pipe(wrappedSrc, wrappedDst)
	}()

	// Fake upstream HTTP/1.1 server over net.Pipe
	var srvWG sync.WaitGroup
	srvWG.Add(1)
	go func() {
		defer srvWG.Done()
		defer serverRight.Close()
		br := bufio.NewReader(serverRight)
		for i := 0; i < 2; i++ {
			req, err := http.ReadRequest(br)
			if err != nil {
				return
			}
			_, _ = io.ReadAll(req.Body)
			_ = req.Body.Close()

			body := `{"ok":true,"n":1}`
			if req.URL.Path == "/second" {
				body = `{"ok":true,"n":2}`
			}
			resp := &http.Response{
				StatusCode:    http.StatusOK,
				Status:        "200 OK",
				Proto:         "HTTP/1.1",
				ProtoMajor:    1,
				ProtoMinor:    1,
				Header:        http.Header{"Content-Type": []string{"application/json"}},
				Body:          io.NopCloser(strings.NewReader(body)),
				ContentLength: int64(len(body)),
			}
			if i == 1 {
				resp.Close = true
			}
			_ = resp.Write(serverRight)
		}
	}()

	// Send two HTTP/1.1 requests over the same keep-alive connection
	br := bufio.NewReader(clientLeft)
	req1 := "GET /first?a=1 HTTP/1.1\r\nHost: example.local\r\nX-Trace: abc\r\n\r\n"
	if _, err := io.WriteString(clientLeft, req1); err != nil {
		t.Fatalf("write req1: %v", err)
	}
	resp1, err := http.ReadResponse(br, nil)
	if err != nil {
		t.Fatalf("read resp1: %v", err)
	}
	_, _ = io.ReadAll(resp1.Body)
	_ = resp1.Body.Close()

	payload2 := `{"hello":"world"}`
	req2 := "POST /second HTTP/1.1\r\nHost: example.local\r\nContent-Type: application/json\r\nContent-Length: 17\r\nConnection: close\r\n\r\n" + payload2
	if _, err := io.WriteString(clientLeft, req2); err != nil {
		t.Fatalf("write req2: %v", err)
	}
	resp2, err := http.ReadResponse(br, nil)
	if err != nil {
		t.Fatalf("read resp2: %v", err)
	}
	_, _ = io.ReadAll(resp2.Body)
	_ = resp2.Body.Close()

	_ = clientLeft.Close()
	srvWG.Wait()
	pipeWG.Wait()

	// Wait briefly for the async inspector goroutine to finish recording
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if len(hub.GetExchangeSummaries()) == 2 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	summaries := hub.GetExchangeSummaries()
	if len(summaries) != 2 {
		t.Fatalf("expected 2 captured HTTP exchanges, got %d", len(summaries))
	}

	// Newest first
	if summaries[0].Method != "POST" || summaries[0].Path != "/second" || summaries[0].User != "alice" {
		t.Fatalf("unexpected newest summary: %+v", summaries[0])
	}
	if summaries[1].Method != "GET" || summaries[1].Path != "/first?a=1" || summaries[1].User != "alice" {
		t.Fatalf("unexpected older summary: %+v", summaries[1])
	}

	fullPOST := hub.GetExchange(summaries[0].ID)
	if fullPOST == nil {
		t.Fatalf("expected GetExchange(%d) non-nil", summaries[0].ID)
	}
	if fullPOST.User != "alice" {
		t.Fatalf("expected user alice, got %q", fullPOST.User)
	}
	if fullPOST.ReqBody != payload2 {
		t.Fatalf("expected request body %q, got %q", payload2, fullPOST.ReqBody)
	}
	if fullPOST.RespBody != `{"ok":true,"n":2}` {
		t.Fatalf("unexpected response body: %q", fullPOST.RespBody)
	}
	if fullPOST.Host != "example.local" {
		t.Fatalf("expected host example.local, got %q", fullPOST.Host)
	}
}

func TestInspectorIgnoresNonHTTPPassthrough(t *testing.T) {
	hub := NewHub("client", "1.0.0-test", "go1.25")

	clientLeft, pipeSrc := net.Pipe()
	pipeDst, serverRight := net.Pipe()

	wrappedSrc, wrappedDst, cleanup := hub.WrapPipe("inbound", "443:127.0.0.1:443", "127.0.0.1:443", pipeSide{pipeSrc}, pipeSide{pipeDst})

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer cleanup()
		cio.Pipe(wrappedSrc, wrappedDst)
	}()

	// Simulated TLS ClientHello header (non-HTTP)
	tlsHello := []byte{0x16, 0x03, 0x01, 0x00, 0x05, 0x01, 0x02, 0x03, 0x04, 0x05}
	tlsReply := []byte{0x16, 0x03, 0x03, 0x00, 0x02, 0x02, 0x00}

	errCh := make(chan error, 1)
	go func() {
		defer serverRight.Close()
		buf := make([]byte, len(tlsHello))
		if _, err := io.ReadFull(serverRight, buf); err != nil {
			errCh <- err
			return
		}
		if !bytes.Equal(buf, tlsHello) {
			errCh <- io.ErrUnexpectedEOF
			return
		}
		_, err := serverRight.Write(tlsReply)
		errCh <- err
	}()

	if _, err := clientLeft.Write(tlsHello); err != nil {
		t.Fatalf("write tlsHello: %v", err)
	}
	got := make([]byte, len(tlsReply))
	if _, err := io.ReadFull(clientLeft, got); err != nil {
		t.Fatalf("read tlsReply: %v", err)
	}
	_ = clientLeft.Close()
	if err := <-errCh; err != nil {
		t.Fatalf("server side error: %v", err)
	}
	wg.Wait()

	time.Sleep(30 * time.Millisecond)
	if n := len(hub.GetExchangeSummaries()); n != 0 {
		t.Fatalf("expected 0 captured HTTP exchanges for TLS traffic, got %d", n)
	}
}

func TestInspectorAPIRoutesAndReplay(t *testing.T) {
	hub := NewHub("server", "1.0.0-test", "go1.25")
	srv := NewServer(cio.NewLogger("test-admin"), hub, ServerConfig{Addr: "127.0.0.1:0"})
	mux := http.NewServeMux()
	srv.registerRoutes(mux)

	// Toggle capture off -> WrapPipe returns original objects without wrapping
	toggleReq := httptest.NewRequest(http.MethodPost, "/api/v1/requests/capture", strings.NewReader(`{"enabled":false}`))
	toggleRec := httptest.NewRecorder()
	mux.ServeHTTP(toggleRec, toggleReq)
	if toggleRec.Code != http.StatusOK {
		t.Fatalf("capture toggle failed: %d", toggleRec.Code)
	}
	if hub.IsCaptureEnabled() {
		t.Fatalf("expected capture disabled")
	}

	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()
	ws, wd, cl := hub.WrapPipe("outbound", "t", "127.0.0.1:80", c1, c2)
	if ws != c1 || wd != c2 || cl != nil {
		t.Fatalf("expected WrapPipe passthrough when capture disabled")
	}

	// Re-enable capture
	toggleReq2 := httptest.NewRequest(http.MethodPost, "/api/v1/requests/capture", strings.NewReader(`{"enabled":true}`))
	toggleRec2 := httptest.NewRecorder()
	mux.ServeHTTP(toggleRec2, toggleReq2)
	if !hub.IsCaptureEnabled() {
		t.Fatalf("expected capture enabled")
	}

	// Start real httptest server for Replay if allowed by environment
	upstream := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"method": r.Method,
			"path":   r.URL.RequestURI(),
			"custom": r.Header.Get("X-Custom"),
			"body":   string(b),
		})
	}))
	func() {
		defer func() {
			if rec := recover(); rec != nil {
				t.Logf("skipping live HTTP replay socket test in sandbox: %v", rec)
			}
		}()
		upstream.Start()
	}()
	if upstream.Listener != nil {
		defer upstream.Close()
		targetAddr := upstream.Listener.Addr().String()

		hub.AddExchange(&HTTPExchange{
			Timestamp:  time.Now(),
			User:       "bob",
			Tunnel:     "8080:" + targetAddr,
			Direction:  "outbound",
			TargetAddr: targetAddr,
			Method:     "GET",
			Host:       targetAddr,
			Path:       "/orig",
			ReqHeaders: map[string][]string{"X-Custom": {"orig-val"}},
		})

		listReq := httptest.NewRequest(http.MethodGet, "/api/v1/requests", nil)
		listRec := httptest.NewRecorder()
		mux.ServeHTTP(listRec, listReq)
		if listRec.Code != http.StatusOK {
			t.Fatalf("GET /api/v1/requests failed: %d", listRec.Code)
		}

		// Replay with overrides
		replayPayload := `{"method":"POST","path":"/replayed?v=2","headers":{"X-Custom":["new-val"]},"body":"hello"}`
		replayReq := httptest.NewRequest(http.MethodPost, "/api/v1/requests/1/replay", strings.NewReader(replayPayload))
		replayRec := httptest.NewRecorder()
		mux.ServeHTTP(replayRec, replayReq)
		if replayRec.Code != http.StatusOK {
			t.Fatalf("POST replay failed: %d %s", replayRec.Code, replayRec.Body.String())
		}

		var replayed HTTPExchange
		if err := json.Unmarshal(replayRec.Body.Bytes(), &replayed); err != nil {
			t.Fatalf("decode replay response: %v", err)
		}
		if replayed.StatusCode != http.StatusCreated || replayed.ReplayedFrom != 1 || replayed.User != "bob" {
			t.Fatalf("unexpected replayed exchange: %+v", replayed)
		}
		if !strings.Contains(replayed.RespBody, `"custom":"new-val"`) || !strings.Contains(replayed.RespBody, `"body":"hello"`) {
			t.Fatalf("unexpected replay response body: %s", replayed.RespBody)
		}

		// Clear
		delReq := httptest.NewRequest(http.MethodDelete, "/api/v1/requests", nil)
		delRec := httptest.NewRecorder()
		mux.ServeHTTP(delRec, delReq)
		if delRec.Code != http.StatusOK {
			t.Fatalf("DELETE /api/v1/requests failed: %d", delRec.Code)
		}
		if len(hub.GetExchangeSummaries()) != 0 {
			t.Fatalf("expected empty request buffer after DELETE")
		}
	}

	// Always verify ReplayExchange missing ID returns error cleanly
	if _, err := hub.ReplayExchange(context.Background(), 9999, nil); err == nil {
		t.Fatalf("expected error for missing exchange ID")
	}

	// Verify /api/v1/requests/fallback POST & DELETE
	fbOffReq := httptest.NewRequest(http.MethodPost, "/api/v1/requests/fallback", strings.NewReader(`{"enabled":false}`))
	fbOffRec := httptest.NewRecorder()
	mux.ServeHTTP(fbOffRec, fbOffReq)
	if fbOffRec.Code != http.StatusOK || hub.IsFallbackEnabled() {
		t.Fatalf("expected fallback disabled, code=%d enabled=%v", fbOffRec.Code, hub.IsFallbackEnabled())
	}

	fbOnReq := httptest.NewRequest(http.MethodPost, "/api/v1/requests/fallback", strings.NewReader(`{"enabled":true}`))
	fbOnRec := httptest.NewRecorder()
	mux.ServeHTTP(fbOnRec, fbOnReq)
	if fbOnRec.Code != http.StatusOK || !hub.IsFallbackEnabled() {
		t.Fatalf("expected fallback enabled, code=%d enabled=%v", fbOnRec.Code, hub.IsFallbackEnabled())
	}

	fbDelReq := httptest.NewRequest(http.MethodDelete, "/api/v1/requests/fallback", nil)
	fbDelRec := httptest.NewRecorder()
	mux.ServeHTTP(fbDelRec, fbDelReq)
	if fbDelRec.Code != http.StatusOK {
		t.Fatalf("DELETE /api/v1/requests/fallback failed: %d", fbDelRec.Code)
	}

	// Verify /api/v1/fallback/rules POST, GET, DELETE
	rulePayload := `{"route":"R:10014=>192.168.178.66:502","enabled":true,"mode":"zero"}`
	rulePostReq := httptest.NewRequest(http.MethodPost, "/api/v1/fallback/rules", strings.NewReader(rulePayload))
	rulePostRec := httptest.NewRecorder()
	mux.ServeHTTP(rulePostRec, rulePostReq)
	if rulePostRec.Code != http.StatusOK {
		t.Fatalf("POST /api/v1/fallback/rules failed: %d %s", rulePostRec.Code, rulePostRec.Body.String())
	}

	ruleGetReq := httptest.NewRequest(http.MethodGet, "/api/v1/fallback/rules", nil)
	ruleGetRec := httptest.NewRecorder()
	mux.ServeHTTP(ruleGetRec, ruleGetReq)
	if ruleGetRec.Code != http.StatusOK || !strings.Contains(ruleGetRec.Body.String(), "192.168.178.66:502") {
		t.Fatalf("GET /api/v1/fallback/rules unexpected: %d %s", ruleGetRec.Code, ruleGetRec.Body.String())
	}

	ruleDelReq := httptest.NewRequest(http.MethodDelete, "/api/v1/fallback/rules?route=R:10014%3D%3E192.168.178.66:502", nil)
	ruleDelRec := httptest.NewRecorder()
	mux.ServeHTTP(ruleDelRec, ruleDelReq)
	if ruleDelRec.Code != http.StatusOK || hub.GetFallbackRule("R:10014=>192.168.178.66:502") != nil {
		t.Fatalf("DELETE /api/v1/fallback/rules failed: %d", ruleDelRec.Code)
	}

	// Verify cachedEntries listing & single-entry deletion by key
	hub.putFallback("routeA|http|GET|/one", &fallbackEntry{
		Route:     "routeA",
		Protocol:  "http",
		Summary:   "GET /one (200)",
		RawBody:   []byte("one"),
		UpdatedAt: time.Now(),
	})
	hub.putFallback("routeB|modbus|010300000002", &fallbackEntry{
		Route:     "routeB",
		Protocol:  "modbus",
		Summary:   "Unit 1 · FC03 Read Holding Regs @0 (x2)",
		RawFrame:  []byte{0, 1, 0, 0, 0, 7, 1, 3, 4, 0, 0, 0, 1},
		UpdatedAt: time.Now(),
	})

	getCacheReq := httptest.NewRequest(http.MethodGet, "/api/v1/fallback/rules", nil)
	getCacheRec := httptest.NewRecorder()
	mux.ServeHTTP(getCacheRec, getCacheReq)
	var overview struct {
		CachedResponses int                 `json:"cachedResponses"`
		CachedEntries   []FallbackCacheItem `json:"cachedEntries"`
	}
	if err := json.Unmarshal(getCacheRec.Body.Bytes(), &overview); err != nil {
		t.Fatalf("decode fallback rules overview: %v", err)
	}
	if overview.CachedResponses != 2 || len(overview.CachedEntries) != 2 {
		t.Fatalf("expected 2 cached entries, got %+v", overview)
	}
	if overview.CachedEntries[0].Route != "routeB" || overview.CachedEntries[0].Size != 13 {
		t.Fatalf("unexpected newest cached entry: %+v", overview.CachedEntries[0])
	}

	delOneReq := httptest.NewRequest(http.MethodDelete, "/api/v1/requests/fallback?key="+url.QueryEscape("routeA|http|GET|/one"), nil)
	delOneRec := httptest.NewRecorder()
	mux.ServeHTTP(delOneRec, delOneReq)
	if delOneRec.Code != http.StatusOK || hub.FallbackCacheCount() != 1 {
		t.Fatalf("expected 1 cached entry remaining after single delete, got %d", hub.FallbackCacheCount())
	}
	if hub.getFallback("routeB|modbus|010300000002") == nil {
		t.Fatalf("expected routeB cache entry to remain")
	}
}

func TestInspectorHTTPFallbackCacheOnUnreachableTarget(t *testing.T) {
	hub := NewHub("server", "1.0.0-test", "go1.25")
	tunnelLabel := "R:10010=>192.168.178.25:80"
	targetAddr := "127.0.0.1:10010"

	// 1. Capture a healthy HTTP exchange so fallback cache gets populated
	clientLeft, pipeSrc := net.Pipe()
	pipeDst, serverRight := net.Pipe()
	wrappedSrc, wrappedDst, cleanup := hub.WrapPipeForUser("tino")("inbound", tunnelLabel, targetAddr, pipeSide{pipeSrc}, pipeSide{pipeDst})

	var pipeWG sync.WaitGroup
	pipeWG.Add(1)
	go func() {
		defer pipeWG.Done()
		defer cleanup()
		cio.Pipe(wrappedSrc, wrappedDst)
	}()

	go func() {
		defer serverRight.Close()
		br := bufio.NewReader(serverRight)
		req, err := http.ReadRequest(br)
		if err != nil {
			return
		}
		_, _ = io.ReadAll(req.Body)
		_ = req.Body.Close()
		body := `{"power":4200}`
		resp := &http.Response{
			StatusCode:    http.StatusOK,
			Status:        "200 OK",
			Proto:         "HTTP/1.1",
			ProtoMajor:    1,
			ProtoMinor:    1,
			Header:        http.Header{"Content-Type": []string{"application/json"}},
			Body:          io.NopCloser(strings.NewReader(body)),
			ContentLength: int64(len(body)),
			Close:         true,
		}
		_ = resp.Write(serverRight)
	}()

	_, _ = io.WriteString(clientLeft, "GET /api/solar HTTP/1.1\r\nHost: solar.local\r\nConnection: close\r\n\r\n")
	resp, err := http.ReadResponse(bufio.NewReader(clientLeft), nil)
	if err != nil {
		t.Fatalf("healthy read resp: %v", err)
	}
	_, _ = io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	_ = clientLeft.Close()
	pipeWG.Wait()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && hub.FallbackCacheCount() == 0 {
		time.Sleep(10 * time.Millisecond)
	}
	if hub.FallbackCacheCount() != 1 {
		t.Fatalf("expected 1 cached fallback response, got %d", hub.FallbackCacheCount())
	}

	// 2. Simulate unreachable target host with per-route fallback enabled
	hub.SetFallbackRule(FallbackRule{
		Route:   tunnelLabel,
		Enabled: true,
		Mode:    "last_valid",
	})
	dialErr := errors.New(`ssh: rejected: connect failed ("dial tcp 192.168.178.25:80: connect: no route to host")`)
	errClient, errSrc := net.Pipe()
	var errWG sync.WaitGroup
	errWG.Add(1)
	go func() {
		defer errWG.Done()
		defer errSrc.Close()
		hub.HandleStreamErrorForUser("tino")("inbound", tunnelLabel, targetAddr, pipeSide{errSrc}, dialErr)
	}()

	_, _ = io.WriteString(errClient, "GET /api/solar HTTP/1.1\r\nHost: solar.local\r\nConnection: close\r\n\r\n")
	fbResp, err := http.ReadResponse(bufio.NewReader(errClient), nil)
	if err != nil {
		t.Fatalf("expected cached HTTP fallback response, got err: %v", err)
	}
	fbBody, _ := io.ReadAll(fbResp.Body)
	_ = fbResp.Body.Close()
	_ = errClient.Close()
	errWG.Wait()

	if fbResp.StatusCode != http.StatusOK || fbResp.Header.Get("X-Chisel-Fallback") != "cached" {
		t.Fatalf("unexpected fallback response headers/status: %v %+v", fbResp.StatusCode, fbResp.Header)
	}
	if string(fbBody) != `{"power":4200}` {
		t.Fatalf("unexpected cached body: %q", string(fbBody))
	}

	summaries := hub.GetExchangeSummaries()
	if len(summaries) < 2 || !summaries[0].ServedFromCache || summaries[0].User != "tino" || !strings.Contains(summaries[0].Error, "no route to host") {
		t.Fatalf("unexpected fallback exchange summary: %+v", summaries[0])
	}

	// 3. Disable per-route fallback -> returns no cached body and records 502 error
	hub.SetFallbackRule(FallbackRule{
		Route:   tunnelLabel,
		Enabled: false,
		Mode:    "last_valid",
	})
	errClient2, errSrc2 := net.Pipe()
	errWG.Add(1)
	go func() {
		defer errWG.Done()
		defer errSrc2.Close()
		hub.HandleStreamErrorForUser("tino")("inbound", tunnelLabel, targetAddr, pipeSide{errSrc2}, dialErr)
	}()
	_, _ = io.WriteString(errClient2, "GET /api/solar HTTP/1.1\r\nHost: solar.local\r\nConnection: close\r\n\r\n")
	if _, readErr := http.ReadResponse(bufio.NewReader(errClient2), nil); readErr == nil {
		t.Fatalf("expected EOF/error when fallback is disabled")
	}
	_ = errClient2.Close()
	errWG.Wait()

	latest := hub.GetExchangeSummaries()[0]
	if latest.ServedFromCache || latest.StatusCode != http.StatusBadGateway || !strings.Contains(latest.Error, "no route to host") {
		t.Fatalf("expected uncached 502 error summary, got %+v", latest)
	}
}

func TestInspectorModbusTCPCaptureAndFallback(t *testing.T) {
	hub := NewHub("server", "1.0.0-test", "go1.25")
	tunnelLabel := "R:10013=>192.168.178.25:502"
	targetAddr := "127.0.0.1:10013"

	// Modbus TCP FC03 Read Holding Registers: TxID=0x0001, Proto=0x0000, Len=6, Unit=1, FC=3, Addr=0, Qty=2
	mbReq1 := []byte{0x00, 0x01, 0x00, 0x00, 0x00, 0x06, 0x01, 0x03, 0x00, 0x00, 0x00, 0x02}
	// Modbus TCP FC03 Response: TxID=0x0001, Proto=0x0000, Len=7, Unit=1, FC=3, ByteCount=4, Regs=[0x12,0x34,0x56,0x78]
	mbResp1 := []byte{0x00, 0x01, 0x00, 0x00, 0x00, 0x07, 0x01, 0x03, 0x04, 0x12, 0x34, 0x56, 0x78}

	// 1. Capture live Modbus TCP exchange
	clientLeft, pipeSrc := net.Pipe()
	pipeDst, serverRight := net.Pipe()
	wrappedSrc, wrappedDst, cleanup := hub.WrapPipeForUser("tino")("inbound", tunnelLabel, targetAddr, pipeSide{pipeSrc}, pipeSide{pipeDst})

	var pipeWG sync.WaitGroup
	pipeWG.Add(1)
	go func() {
		defer pipeWG.Done()
		defer cleanup()
		cio.Pipe(wrappedSrc, wrappedDst)
	}()

	go func() {
		defer serverRight.Close()
		frame, err := readModbusFrame(serverRight)
		if err != nil {
			return
		}
		if !bytes.Equal(frame, mbReq1) {
			return
		}
		_, _ = serverRight.Write(mbResp1)
	}()

	if _, err := clientLeft.Write(mbReq1); err != nil {
		t.Fatalf("write mbReq1: %v", err)
	}
	gotResp1, err := readModbusFrame(clientLeft)
	if err != nil {
		t.Fatalf("read mbResp1: %v", err)
	}
	if !bytes.Equal(gotResp1, mbResp1) {
		t.Fatalf("unexpected live modbus resp: %x", gotResp1)
	}
	_ = clientLeft.Close()
	pipeWG.Wait()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && hub.FallbackCacheCount() == 0 {
		time.Sleep(10 * time.Millisecond)
	}
	if hub.FallbackCacheCount() != 1 {
		t.Fatalf("expected 1 cached modbus response, got %d", hub.FallbackCacheCount())
	}

	// 2. Enable per-route fallback and simulate unreachable 192.168.178.25:502 with new TxID 0x0042
	hub.SetFallbackRule(FallbackRule{
		Route:   tunnelLabel,
		Enabled: true,
		Mode:    "last_valid",
	})
	dialErr := errors.New(`ssh: rejected: connect failed ("dial tcp 192.168.178.25:502: connect: no route to host")`)
	mbReq2 := []byte{0x00, 0x42, 0x00, 0x00, 0x00, 0x06, 0x01, 0x03, 0x00, 0x00, 0x00, 0x02}

	errClient, errSrc := net.Pipe()
	var errWG sync.WaitGroup
	errWG.Add(1)
	go func() {
		defer errWG.Done()
		defer errSrc.Close()
		hub.HandleStreamErrorForUser("tino")("inbound", tunnelLabel, targetAddr, pipeSide{errSrc}, dialErr)
	}()

	if _, err := errClient.Write(mbReq2); err != nil {
		t.Fatalf("write mbReq2: %v", err)
	}
	gotFallback, err := readModbusFrame(errClient)
	if err != nil {
		t.Fatalf("read modbus fallback resp: %v", err)
	}
	_ = errClient.Close()
	errWG.Wait()

	// Must match cached payload while patching Transaction ID to 0x00, 0x42
	expectedFallback := append([]byte(nil), mbResp1...)
	expectedFallback[0] = 0x00
	expectedFallback[1] = 0x42
	if !bytes.Equal(gotFallback, expectedFallback) {
		t.Fatalf("expected patched modbus fallback %x, got %x", expectedFallback, gotFallback)
	}

	summaries := hub.GetExchangeSummaries()
	if len(summaries) < 2 {
		t.Fatalf("expected >= 2 summaries, got %d", len(summaries))
	}
	top := summaries[0]
	if top.Protocol != "modbus" || top.Method != "MODBUS" || !top.ServedFromCache || top.User != "tino" || !strings.Contains(top.Error, "no route to host") {
		t.Fatalf("unexpected modbus fallback summary: %+v", top)
	}

	// Verify parsed MBAP/PDU headers & decoded register values on both live and cached exchanges
	liveEx := hub.GetExchange(summaries[1].ID)
	if liveEx == nil {
		t.Fatalf("expected live modbus exchange")
	}
	if len(liveEx.ReqHeaders["Unit-ID"]) == 0 || liveEx.ReqHeaders["Start-Address"][0] != "0 (0x0000)" {
		t.Fatalf("unexpected modbus req headers: %+v", liveEx.ReqHeaders)
	}
	if !strings.Contains(liveEx.ReqParsed, "start=0 (0x0000), quantity=2") {
		t.Fatalf("unexpected modbus reqParsed: %q", liveEx.ReqParsed)
	}
	if !strings.Contains(liveEx.RespParsed, "0x1234 | uint16=4660") ||
		!strings.Contains(liveEx.RespParsed, "0x5678 | uint16=22136") ||
		!strings.Contains(liveEx.RespParsed, "uint32=305419896") {
		t.Fatalf("unexpected modbus respParsed: %q", liveEx.RespParsed)
	}

	cachedEx := hub.GetExchange(top.ID)
	if cachedEx == nil {
		t.Fatalf("expected cached modbus exchange")
	}
	if !strings.Contains(cachedEx.RespHeaders["Transaction-ID"][0], "0x0042") {
		t.Fatalf("expected patched TxID 0x0042 in cached RespHeaders, got %+v", cachedEx.RespHeaders)
	}
	if !strings.Contains(cachedEx.RespParsed, "0x1234 | uint16=4660") {
		t.Fatalf("expected parsed registers on cached fallback, got %q", cachedEx.RespParsed)
	}
}

func TestInspectorModbusZeroAndCustomFallback(t *testing.T) {
	hub := NewHub("server", "1.0.0-test", "go1.25")
	routeZero := "R:10014=>192.168.178.66:502"
	routeOther := "R:10015=>192.168.178.67:502"
	targetAddr := "127.0.0.1:10014"
	dialErr := errors.New(`ssh: rejected: connect failed ("dial tcp 192.168.178.66:502: connect: no route to host")`)

	// 1. Configure "zero" mode on routeZero with cold cache (no prior live traffic)
	hub.SetFallbackRule(FallbackRule{
		Route:   routeZero,
		Enabled: true,
		Mode:    "zero",
	})

	// Request 2 holding registers starting at addr 30775 (0x7837), TxID 0x0009
	mbReq := []byte{0x00, 0x09, 0x00, 0x00, 0x00, 0x06, 0x01, 0x03, 0x78, 0x37, 0x00, 0x02}
	errClient, errSrc := net.Pipe()
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer errSrc.Close()
		hub.HandleStreamErrorForUser("tino")("inbound", routeZero, targetAddr, pipeSide{errSrc}, dialErr)
	}()

	if _, err := errClient.Write(mbReq); err != nil {
		t.Fatalf("write mbReq: %v", err)
	}
	zeroResp, err := readModbusFrame(errClient)
	if err != nil {
		t.Fatalf("read zero fallback resp: %v", err)
	}
	_ = errClient.Close()
	wg.Wait()

	// Expect TxID=0x0009, Proto=0x0000, Len=7, Unit=1, FC=3, ByteCount=4, Data=00 00 00 00
	wantZero := []byte{0x00, 0x09, 0x00, 0x00, 0x00, 0x07, 0x01, 0x03, 0x04, 0x00, 0x00, 0x00, 0x00}
	if !bytes.Equal(zeroResp, wantZero) {
		t.Fatalf("expected zero fallback %x, got %x", wantZero, zeroResp)
	}

	// 2. Configure "custom" mode with "0, 250" on routeZero
	hub.SetFallbackRule(FallbackRule{
		Route:       routeZero,
		Enabled:     true,
		Mode:        "custom",
		ModbusValue: "0, 250",
	})

	mbReqCustom := []byte{0x00, 0x0A, 0x00, 0x00, 0x00, 0x06, 0x01, 0x03, 0x78, 0x37, 0x00, 0x02}
	errClient2, errSrc2 := net.Pipe()
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer errSrc2.Close()
		hub.HandleStreamErrorForUser("tino")("inbound", routeZero, targetAddr, pipeSide{errSrc2}, dialErr)
	}()

	if _, err := errClient2.Write(mbReqCustom); err != nil {
		t.Fatalf("write mbReqCustom: %v", err)
	}
	customResp, err := readModbusFrame(errClient2)
	if err != nil {
		t.Fatalf("read custom fallback resp: %v", err)
	}
	_ = errClient2.Close()
	wg.Wait()

	// Expect Reg0=0 (0x0000), Reg1=250 (0x00FA)
	wantCustom := []byte{0x00, 0x0A, 0x00, 0x00, 0x00, 0x07, 0x01, 0x03, 0x04, 0x00, 0x00, 0x00, 0xFA}
	if !bytes.Equal(customResp, wantCustom) {
		t.Fatalf("expected custom fallback %x, got %x", wantCustom, customResp)
	}

	// 3. Unconfigured routeOther must NOT receive a fallback response
	errClient3, errSrc3 := net.Pipe()
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer errSrc3.Close()
		hub.HandleStreamErrorForUser("tino")("inbound", routeOther, "127.0.0.1:10015", pipeSide{errSrc3}, dialErr)
	}()
	if _, err := errClient3.Write(mbReq); err != nil {
		t.Fatalf("write routeOther: %v", err)
	}
	if _, err := readModbusFrame(errClient3); err == nil {
		t.Fatalf("expected EOF on unconfigured routeOther")
	}
	_ = errClient3.Close()
	wg.Wait()

	latest := hub.GetExchangeSummaries()[0]
	if latest.ServedFromCache || latest.StatusCode != 502 {
		t.Fatalf("expected uncached 502 on unconfigured route, got %+v", latest)
	}
}

func TestInspectorModbusRegisterOverrideWithLastValid(t *testing.T) {
	hub := NewHub("server", "1.0.0-test", "go1.25")
	route := "R:10014=>192.168.178.66:502"
	targetAddr := "127.0.0.1:10014"

	// Total yield register FC03 @30513 (0x7731) x2 -> 0x000186A0 (100000 Wh)
	reqYield := []byte{0x00, 0x01, 0x00, 0x00, 0x00, 0x06, 0x01, 0x03, 0x77, 0x31, 0x00, 0x02}
	respYield := []byte{0x00, 0x01, 0x00, 0x00, 0x00, 0x07, 0x01, 0x03, 0x04, 0x00, 0x01, 0x86, 0xA0}

	// Instant power register FC03 @30775 (0x7837) x2 -> 0x00000FA0 (4000 W)
	reqPower := []byte{0x00, 0x02, 0x00, 0x00, 0x00, 0x06, 0x01, 0x03, 0x78, 0x37, 0x00, 0x02}
	respPower := []byte{0x00, 0x02, 0x00, 0x00, 0x00, 0x07, 0x01, 0x03, 0x04, 0x00, 0x00, 0x0F, 0xA0}

	// 1. Capture both registers live so last_valid cache has both
	clientLeft, pipeSrc := net.Pipe()
	pipeDst, serverRight := net.Pipe()
	wrappedSrc, wrappedDst, cleanup := hub.WrapPipeForUser("tino")("inbound", route, targetAddr, pipeSide{pipeSrc}, pipeSide{pipeDst})

	var pipeWG sync.WaitGroup
	pipeWG.Add(1)
	go func() {
		defer pipeWG.Done()
		defer cleanup()
		cio.Pipe(wrappedSrc, wrappedDst)
	}()

	go func() {
		defer serverRight.Close()
		for i := 0; i < 2; i++ {
			f, err := readModbusFrame(serverRight)
			if err != nil {
				return
			}
			if f[8] == 0x77 {
				_, _ = serverRight.Write(respYield)
			} else {
				_, _ = serverRight.Write(respPower)
			}
		}
	}()

	_, _ = clientLeft.Write(reqYield)
	if _, err := readModbusFrame(clientLeft); err != nil {
		t.Fatalf("read yield: %v", err)
	}
	_, _ = clientLeft.Write(reqPower)
	if _, err := readModbusFrame(clientLeft); err != nil {
		t.Fatalf("read power: %v", err)
	}
	_ = clientLeft.Close()
	pipeWG.Wait()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && hub.FallbackCacheCount() < 2 {
		time.Sleep(10 * time.Millisecond)
	}
	if hub.FallbackCacheCount() != 2 {
		t.Fatalf("expected 2 cached modbus registers, got %d", hub.FallbackCacheCount())
	}

	// 2. Configure route: base Mode = "last_valid", override Unit 1 FC03 @30775 -> "0"
	hub.SetFallbackRule(FallbackRule{
		Route:   route,
		Enabled: true,
		Mode:    "last_valid",
		ModbusOverrides: []ModbusOverride{
			{
				UnitID:       1,
				FunctionCode: 3,
				Address:      30775,
				Value:        "0",
				Label:        "Momentanleistung",
			},
		},
	})

	dialErr := errors.New(`ssh: rejected: connect failed ("dial tcp 192.168.178.66:502: connect: no route to host")`)
	errClient, errSrc := net.Pipe()
	var errWG sync.WaitGroup
	errWG.Add(1)
	go func() {
		defer errWG.Done()
		defer errSrc.Close()
		hub.HandleStreamErrorForUser("tino")("inbound", route, targetAddr, pipeSide{errSrc}, dialErr)
	}()

	// Query yield (@30513, TxID 0x0010) -> must return cached 100000 Wh
	qYield := append([]byte(nil), reqYield...)
	qYield[0], qYield[1] = 0x00, 0x10
	_, _ = errClient.Write(qYield)
	gotYield, err := readModbusFrame(errClient)
	if err != nil {
		t.Fatalf("read fallback yield: %v", err)
	}
	wantYield := append([]byte(nil), respYield...)
	wantYield[0], wantYield[1] = 0x00, 0x10
	if !bytes.Equal(gotYield, wantYield) {
		t.Fatalf("expected cached yield %x, got %x", wantYield, gotYield)
	}

	// Query power (@30775, TxID 0x0011) -> must return overridden 0 W instead of cached 4000 W
	qPower := append([]byte(nil), reqPower...)
	qPower[0], qPower[1] = 0x00, 0x11
	_, _ = errClient.Write(qPower)
	gotPower, err := readModbusFrame(errClient)
	if err != nil {
		t.Fatalf("read fallback power: %v", err)
	}
	wantPower := []byte{0x00, 0x11, 0x00, 0x00, 0x00, 0x07, 0x01, 0x03, 0x04, 0x00, 0x00, 0x00, 0x00}
	if !bytes.Equal(gotPower, wantPower) {
		t.Fatalf("expected overridden 0W power %x, got %x", wantPower, gotPower)
	}
	_ = errClient.Close()
	errWG.Wait()

	// Verify FC04 @30775 does NOT match the FC03-only override (nor cache since FC04 wasn't cached)
	qPowerFC04 := []byte{0x00, 0x12, 0x00, 0x00, 0x00, 0x06, 0x01, 0x04, 0x78, 0x37, 0x00, 0x02}
	errClient2, errSrc2 := net.Pipe()
	errWG.Add(1)
	go func() {
		defer errWG.Done()
		defer errSrc2.Close()
		hub.HandleStreamErrorForUser("tino")("inbound", route, targetAddr, pipeSide{errSrc2}, dialErr)
	}()
	_, _ = errClient2.Write(qPowerFC04)
	if _, err := readModbusFrame(errClient2); err == nil {
		t.Fatalf("expected EOF because FC04 @30775 must not match FC03 override")
	}
	_ = errClient2.Close()
	errWG.Wait()
}

func TestInspectorModbusPartialRegisterPatch(t *testing.T) {
	hub := NewHub("server", "1.0.0-test", "go1.25")
	route := "R:10013=>192.168.178.25:502"
	targetAddr := "127.0.0.1:10013"

	// Request 50 holding registers starting at 40072 (0x9C88)
	reqBulk := []byte{0x00, 0x01, 0x00, 0x00, 0x00, 0x06, 0x01, 0x03, 0x9C, 0x88, 0x00, 0x32}
	respBulk := make([]byte, 9+100)
	respBulk[0], respBulk[1] = 0x00, 0x01
	respBulk[2], respBulk[3] = 0x00, 0x00
	respBulk[4], respBulk[5] = 0x00, 103 // 3 + 100
	respBulk[6] = 0x01                   // Unit 1
	respBulk[7] = 0x03                   // FC03
	respBulk[8] = 100                    // Byte count
	// Fill distinctive register values matching user's example
	setReg := func(buf []byte, idx int, hi, lo byte) {
		buf[9+idx*2] = hi
		buf[9+idx*2+1] = lo
	}
	setReg(respBulk, 0, 0x00, 0xDB)  // Reg[0] addr 40072 = 219
	setReg(respBulk, 12, 0x00, 0x20) // Reg[12] addr 40084 = 32
	setReg(respBulk, 22, 0x00, 0x33) // Reg[22] addr 40094 = 51
	setReg(respBulk, 32, 0x80, 0x00) // Reg[32] addr 40104
	setReg(respBulk, 33, 0x80, 0x00) // Reg[33] addr 40105
	setReg(respBulk, 49, 0xFF, 0xFF) // Reg[49] addr 40121

	// 1. Capture live 50-register exchange
	clientLeft, pipeSrc := net.Pipe()
	pipeDst, serverRight := net.Pipe()
	wrappedSrc, wrappedDst, cleanup := hub.WrapPipeForUser("tino")("inbound", route, targetAddr, pipeSide{pipeSrc}, pipeSide{pipeDst})

	var pipeWG sync.WaitGroup
	pipeWG.Add(1)
	go func() {
		defer pipeWG.Done()
		defer cleanup()
		cio.Pipe(wrappedSrc, wrappedDst)
	}()

	go func() {
		defer serverRight.Close()
		if _, err := readModbusFrame(serverRight); err != nil {
			return
		}
		_, _ = serverRight.Write(respBulk)
	}()

	_, _ = clientLeft.Write(reqBulk)
	if _, err := readModbusFrame(clientLeft); err != nil {
		t.Fatalf("read bulk resp: %v", err)
	}
	_ = clientLeft.Close()
	pipeWG.Wait()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && hub.FallbackCacheCount() == 0 {
		time.Sleep(10 * time.Millisecond)
	}

	// 2. Configure last_valid + partial overrides:
	//    - RegIndex 32 -> "0, 0" (patches Reg[32] & Reg[33])
	//    - Address 40084 -> "0" (auto-offset 40084 - 40072 = 12, patches Reg[12])
	idx32 := 32
	hub.SetFallbackRule(FallbackRule{
		Route:   route,
		Enabled: true,
		Mode:    "last_valid",
		ModbusOverrides: []ModbusOverride{
			{
				UnitID:       1,
				FunctionCode: 3,
				Address:      40072,
				Quantity:     50,
				RegIndex:     &idx32,
				Value:        "0, 0",
				Label:        "Power 0W",
			},
			{
				UnitID:       1,
				FunctionCode: 3,
				Address:      40084,
				Value:        "0",
				Label:        "AC Power",
			},
		},
	})

	dialErr := errors.New(`ssh: rejected: connect failed ("dial tcp 192.168.178.25:502: connect: no route to host")`)
	qBulk := append([]byte(nil), reqBulk...)
	qBulk[0], qBulk[1] = 0x00, 0x55

	errClient, errSrc := net.Pipe()
	var errWG sync.WaitGroup
	errWG.Add(1)
	go func() {
		defer errWG.Done()
		defer errSrc.Close()
		hub.HandleStreamErrorForUser("tino")("inbound", route, targetAddr, pipeSide{errSrc}, dialErr)
	}()

	_, _ = errClient.Write(qBulk)
	gotBulk, err := readModbusFrame(errClient)
	if err != nil {
		t.Fatalf("read patched bulk resp: %v", err)
	}
	_ = errClient.Close()
	errWG.Wait()

	if len(gotBulk) != len(respBulk) || gotBulk[0] != 0x00 || gotBulk[1] != 0x55 {
		t.Fatalf("unexpected header/length on patched resp: len=%d tx=%02x%02x", len(gotBulk), gotBulk[0], gotBulk[1])
	}
	// Cached untouched registers:
	if gotBulk[9+0*2] != 0x00 || gotBulk[9+0*2+1] != 0xDB {
		t.Fatalf("expected Reg[0] preserved as 00 DB, got %02x %02x", gotBulk[9], gotBulk[10])
	}
	if gotBulk[9+22*2] != 0x00 || gotBulk[9+22*2+1] != 0x33 {
		t.Fatalf("expected Reg[22] preserved as 00 33, got %02x %02x", gotBulk[9+44], gotBulk[9+45])
	}
	if gotBulk[9+49*2] != 0xFF || gotBulk[9+49*2+1] != 0xFF {
		t.Fatalf("expected Reg[49] preserved as FF FF, got %02x %02x", gotBulk[9+98], gotBulk[9+99])
	}
	// Patched registers:
	if gotBulk[9+12*2] != 0x00 || gotBulk[9+12*2+1] != 0x00 {
		t.Fatalf("expected Reg[12] patched to 00 00, got %02x %02x", gotBulk[9+24], gotBulk[9+25])
	}
	if gotBulk[9+32*2] != 0x00 || gotBulk[9+32*2+1] != 0x00 || gotBulk[9+33*2] != 0x00 || gotBulk[9+33*2+1] != 0x00 {
		t.Fatalf("expected Reg[32..33] patched to 00 00 00 00, got %x", gotBulk[9+64:9+68])
	}
}

func TestFallbackRulesPersistence(t *testing.T) {
	dir := t.TempDir()
	rulesPath := filepath.Join(dir, "config", "fallback-rules.json")

	hub1 := NewHub("server", "1.0.0-test", "go1.25")
	n, err := hub1.SetFallbackRulesFile(rulesPath)
	if err != nil {
		t.Fatalf("missing file should not fail: %v", err)
	}
	if n != 0 {
		t.Fatalf("expected 0 rules from missing file, got %d", n)
	}
	if hub1.FallbackRulesFile() != rulesPath {
		t.Fatalf("expected rulesFile %q, got %q", rulesPath, hub1.FallbackRulesFile())
	}

	idx32 := 32
	hub1.SetFallbackRule(FallbackRule{
		Route:   "R:10014=>192.168.178.66:502",
		Enabled: true,
		Mode:    "last_valid",
		ModbusOverrides: []ModbusOverride{
			{
				UnitID:       1,
				FunctionCode: 3,
				Address:      40072,
				Quantity:     50,
				RegIndex:     &idx32,
				Value:        "0, 0",
				Label:        "Momentanleistung",
			},
		},
	})
	hub1.SetFallbackRule(FallbackRule{
		Route:           "R:10010=>192.168.178.10:80",
		Enabled:         true,
		Mode:            "custom",
		HTTPStatusCode:  503,
		HTTPContentType: "application/json",
		HTTPBody:        `{"offline":true}`,
	})

	raw, err := os.ReadFile(rulesPath)
	if err != nil {
		t.Fatalf("expected rules file written to %s: %v", rulesPath, err)
	}
	var diskRules []FallbackRule
	if err := json.Unmarshal(raw, &diskRules); err != nil {
		t.Fatalf("invalid json written: %v\n%s", err, string(raw))
	}
	if len(diskRules) != 2 || diskRules[0].Route != "R:10010=>192.168.178.10:80" || diskRules[1].Route != "R:10014=>192.168.178.66:502" {
		t.Fatalf("unexpected sorted disk rules: %+v", diskRules)
	}

	// Reload in a fresh Hub
	hub2 := NewHub("server", "1.0.0-test", "go1.25")
	loaded, err := hub2.SetFallbackRulesFile(rulesPath)
	if err != nil {
		t.Fatalf("reload failed: %v", err)
	}
	if loaded != 2 {
		t.Fatalf("expected 2 loaded rules, got %d", loaded)
	}

	rModbus := hub2.GetFallbackRule("R:10014=>192.168.178.66:502")
	if rModbus == nil || !rModbus.Enabled || rModbus.Mode != "last_valid" || len(rModbus.ModbusOverrides) != 1 {
		t.Fatalf("reloaded modbus rule mismatch: %+v", rModbus)
	}
	ov := rModbus.ModbusOverrides[0]
	if ov.RegIndex == nil || *ov.RegIndex != 32 || ov.Value != "0, 0" || ov.Label != "Momentanleistung" {
		t.Fatalf("reloaded override mismatch: %+v", ov)
	}

	rHTTP := hub2.GetFallbackRule("R:10010=>192.168.178.10:80")
	if rHTTP == nil || rHTTP.HTTPStatusCode != 503 || rHTTP.HTTPBody != `{"offline":true}` {
		t.Fatalf("reloaded http rule mismatch: %+v", rHTTP)
	}

	// Delete one rule and verify persisted deletion
	hub2.DeleteFallbackRule("R:10010=>192.168.178.10:80")
	hub3 := NewHub("server", "1.0.0-test", "go1.25")
	loaded3, err := hub3.SetFallbackRulesFile(rulesPath)
	if err != nil {
		t.Fatalf("reload after delete failed: %v", err)
	}
	if loaded3 != 1 || hub3.GetFallbackRule("R:10010=>192.168.178.10:80") != nil || hub3.GetFallbackRule("R:10014=>192.168.178.66:502") == nil {
		t.Fatalf("expected deleted rule to stay deleted after reload (loaded=%d)", loaded3)
	}

	// Verify map-keyed JSON format is also accepted
	mapJSON := `{"R:10015=>192.168.178.67:502":{"enabled":true,"mode":"zero"}}`
	mapPath := filepath.Join(dir, "rules-map.json")
	if err := os.WriteFile(mapPath, []byte(mapJSON), 0644); err != nil {
		t.Fatalf("write map json: %v", err)
	}
	hub4 := NewHub("server", "1.0.0-test", "go1.25")
	loaded4, err := hub4.SetFallbackRulesFile(mapPath)
	if err != nil {
		t.Fatalf("load map json failed: %v", err)
	}
	if loaded4 != 1 {
		t.Fatalf("expected 1 rule from map json, got %d", loaded4)
	}
	rMap := hub4.GetFallbackRule("R:10015=>192.168.178.67:502")
	if rMap == nil || !rMap.Enabled || rMap.Mode != "zero" {
		t.Fatalf("unexpected map json rule: %+v", rMap)
	}

	// Verify SetFallbackRule surfaces persistence error when target path is a directory
	badDir := filepath.Join(dir, "unwritable-dir")
	if err := os.MkdirAll(badDir, 0755); err != nil {
		t.Fatalf("mkdir badDir: %v", err)
	}
	hubErr := NewHub("server", "1.0.0-test", "go1.25")
	_, _ = hubErr.SetFallbackRulesFile(badDir)
	if err := hubErr.SetFallbackRule(FallbackRule{
		Route:   "R:10016=>192.168.178.68:502",
		Enabled: true,
		Mode:    "zero",
	}); err == nil {
		t.Fatalf("expected SetFallbackRule error when persistence path is a directory")
	}
}

func TestResolveFallbackRulesPath(t *testing.T) {
	t.Setenv("CHISEL_FALLBACK_RULES", "/tmp/env-rules.json")
	if got := ResolveFallbackRulesPath("/tmp/explicit.json", "/app/config/users.json"); got != "/tmp/explicit.json" {
		t.Fatalf("explicit should win, got %q", got)
	}
	if got := ResolveFallbackRulesPath("", "/app/config/users.json"); got != "/tmp/env-rules.json" {
		t.Fatalf("env should beat authfile, got %q", got)
	}

	t.Setenv("CHISEL_FALLBACK_RULES", "")
	wantFromAuth := filepath.Join("/app/config", "fallback-rules.json")
	if got := ResolveFallbackRulesPath("", "/app/config/users.json"); got != wantFromAuth {
		t.Fatalf("expected %q beside authfile, got %q", wantFromAuth, got)
	}
}

func TestInspectorPerRouteRingBuffer(t *testing.T) {
	hub := NewHub("server", "1.0.0-test", "go1.25")
	quietRoute := "R:10014=>192.168.178.66:502"
	noisyRoute := "R:10013=>192.168.178.25:502"

	var quietIDs []int64
	for i := 0; i < 3; i++ {
		ex := &HTTPExchange{
			Timestamp: time.Now(),
			Tunnel:    quietRoute,
			Method:    "MODBUS",
		}
		hub.AddExchange(ex)
		quietIDs = append(quietIDs, ex.ID)
	}

	overflow := 25
	var noisyIDs []int64
	for i := 0; i < maxExchangesPerRoute+overflow; i++ {
		ex := &HTTPExchange{
			Timestamp: time.Now(),
			Tunnel:    noisyRoute,
			Method:    "MODBUS",
		}
		hub.AddExchange(ex)
		noisyIDs = append(noisyIDs, ex.ID)
	}

	summaries := hub.GetExchangeSummaries()
	wantTotal := 3 + maxExchangesPerRoute
	if len(summaries) != wantTotal {
		t.Fatalf("expected %d total summaries across both routes, got %d", wantTotal, len(summaries))
	}

	// Verify descending ID order (newest first)
	for i := 1; i < len(summaries); i++ {
		if summaries[i-1].ID <= summaries[i].ID {
			t.Fatalf("expected strictly descending IDs, got %d then %d", summaries[i-1].ID, summaries[i].ID)
		}
	}

	// Quiet route entries must not be evicted by noisy route traffic
	for _, id := range quietIDs {
		if got := hub.GetExchange(id); got == nil || got.Tunnel != quietRoute {
			t.Fatalf("expected quiet route exchange %d to remain buffered", id)
		}
	}

	// Oldest overflow noisy entries must be evicted; newest maxExchangesPerRoute must remain
	for i, id := range noisyIDs {
		got := hub.GetExchange(id)
		if i < overflow {
			if got != nil {
				t.Fatalf("expected evicted noisy exchange %d to return nil", id)
			}
		} else if got == nil {
			t.Fatalf("expected recent noisy exchange %d to remain buffered", id)
		}
	}

	hub.ClearExchanges()
	if got := len(hub.GetExchangeSummaries()); got != 0 {
		t.Fatalf("expected 0 summaries after ClearExchanges, got %d", got)
	}
}
