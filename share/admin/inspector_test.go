package admin

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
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
}
