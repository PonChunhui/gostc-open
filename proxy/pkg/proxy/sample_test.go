package proxy

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"testing"
	"time"

	"proxy/configs"
	"proxy/pkg/review"
)

// 注意：review 是进程级全局态，本包测试不得 t.Parallel。

// startMirror 启动真实 mirror（本地 TCP 监听器接收 NDJSON），返回解码后的事件通道。
func startMirror(t *testing.T, sampleBytes int) chan review.Event {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	events := make(chan review.Event, 256)
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				sc := bufio.NewScanner(c)
				sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
				for sc.Scan() {
					var ev review.Event
					if json.Unmarshal(sc.Bytes(), &ev) == nil {
						select {
						case events <- ev:
						default:
						}
					}
				}
			}(conn)
		}
	}()
	review.Init(configs.ReviewConfig{Enable: true, Addr: ln.Addr().String(), SampleBytes: sampleBytes, QueueSize: 256})
	t.Cleanup(func() { review.Close(); ln.Close() })
	return events
}

func waitEvent(t *testing.T, ch chan review.Event) review.Event {
	t.Helper()
	select {
	case ev := <-ch:
		return ev
	case <-time.After(5 * time.Second):
		t.Fatal("timeout waiting mirror event")
		return review.Event{}
	}
}

func expectNoEvent(t *testing.T, ch chan review.Event, wait time.Duration) {
	t.Helper()
	select {
	case ev := <-ch:
		t.Fatalf("unexpected mirror event: %+v", ev)
	case <-time.After(wait):
	}
}

type closeTracker struct {
	io.ReadCloser
	closed bool
}

func (c *closeTracker) Close() error {
	c.closed = true
	return c.ReadCloser.Close()
}

type errReader struct{}

func (errReader) Read(p []byte) (int, error) {
	n := copy(p, "partial")
	return n, errors.New("boom")
}
func (errReader) Close() error { return nil }

func TestCappedTeeCapAndIntegrity(t *testing.T) {
	ch := startMirror(t, 64)
	payload := strings.Repeat("0123456789abcdef", 1000) // 16000 字节，远超上限
	tee := newCappedTee(io.NopCloser(strings.NewReader(payload)), 64, review.Event{Domain: "cap.example.com", Direction: "req"})
	got, err := io.ReadAll(tee)
	if err != nil || string(got) != payload {
		t.Fatalf("original stream must pass through untouched: len=%d err=%v", len(got), err)
	}
	tee.Close()
	ev := waitEvent(t, ch)
	if ev.Snippet != payload[:64] {
		t.Fatalf("snippet len=%d want first 64 bytes", len(ev.Snippet))
	}
	expectNoEvent(t, ch, 200*time.Millisecond) // 恰好一次（EOF/读满/Close 不重复）
}

func TestCappedTeeSmallBodyEOF(t *testing.T) {
	ch := startMirror(t, 4096)
	tee := newCappedTee(io.NopCloser(strings.NewReader("hello")), 4096, review.Event{Direction: "req"})
	if _, err := io.ReadAll(tee); err != nil {
		t.Fatal(err)
	}
	ev := waitEvent(t, ch)
	if ev.Snippet != "hello" {
		t.Fatalf("small body should emit full prefix on EOF, got %q", ev.Snippet)
	}
}

func TestCappedTeeCloseEmitsPartial(t *testing.T) {
	ch := startMirror(t, 4096)
	src := &closeTracker{ReadCloser: io.NopCloser(strings.NewReader(strings.Repeat("x", 100)))}
	tee := newCappedTee(src, 4096, review.Event{Direction: "req"})
	buf := make([]byte, 10)
	if n, err := tee.Read(buf); n != 10 || err != nil {
		t.Fatalf("read=%d err=%v", n, err)
	}
	if err := tee.Close(); err != nil {
		t.Fatal(err)
	}
	if !src.closed {
		t.Fatal("Close must propagate to source")
	}
	ev := waitEvent(t, ch)
	if ev.Snippet != strings.Repeat("x", 10) {
		t.Fatalf("Close should emit captured prefix, got %q", ev.Snippet)
	}
	tee.Close() // 双 Close 不重复入队
	expectNoEvent(t, ch, 200*time.Millisecond)
}

func TestCappedTeeReadErrorEmits(t *testing.T) {
	ch := startMirror(t, 4096)
	tee := newCappedTee(errReader{}, 4096, review.Event{Direction: "req"})
	buf := make([]byte, 32)
	n, err := tee.Read(buf)
	if n != 7 || err == nil || err.Error() != "boom" {
		t.Fatalf("read error must pass through untouched: n=%d err=%v", n, err)
	}
	ev := waitEvent(t, ch)
	if ev.Snippet != "partial" {
		t.Fatalf("read error should emit captured prefix, got %q", ev.Snippet)
	}
}

func TestSampleRequestDisabledNoWrap(t *testing.T) {
	review.Close()
	in := httptest.NewRequest(http.MethodPost, "http://d.example.com/x", strings.NewReader("body"))
	out := in.Clone(in.Context())
	src := &closeTracker{ReadCloser: out.Body}
	out.Body = src
	sampleRequest(&httputil.ProxyRequest{In: in, Out: out})
	if out.Body != src {
		t.Fatal("disabled mirror must not wrap body (zero overhead)")
	}
}

func TestSampleRequestGetNilBody(t *testing.T) {
	ch := startMirror(t, 4096)
	in := httptest.NewRequest(http.MethodGet, "http://d.example.com/path?q=1", nil)
	in.RemoteAddr = "9.9.9.9:1234"
	out := in.Clone(in.Context())
	out.Body = nil
	sampleRequest(&httputil.ProxyRequest{In: in, Out: out})
	ev := waitEvent(t, ch)
	if ev.Direction != "req" || ev.Domain != "d.example.com" || ev.Method != "GET" ||
		ev.Path != "/path" || ev.RemoteAddr != "9.9.9.9:1234" || ev.StatusCode != 0 || ev.Snippet != "" {
		t.Fatalf("GET header event wrong: %+v", ev)
	}
}

func TestSampleRequestWrapAndCapture(t *testing.T) {
	ch := startMirror(t, 64)
	payload := strings.Repeat("a", 100)
	in := httptest.NewRequest(http.MethodPost, "http://d.example.com/post", strings.NewReader(payload))
	out := in.Clone(in.Context())
	orig := out.Body
	sampleRequest(&httputil.ProxyRequest{In: in, Out: out})
	if out.Body == orig {
		t.Fatal("enabled mirror should wrap request body")
	}
	got, err := io.ReadAll(out.Body)
	if err != nil || string(got) != payload {
		t.Fatalf("request stream altered: len=%d err=%v", len(got), err)
	}
	ev := waitEvent(t, ch)
	if ev.Direction != "req" || ev.StatusCode != 0 || ev.Snippet != payload[:64] {
		t.Fatalf("req event wrong: %+v", ev)
	}
}

func TestSampleResponseDomainAndFields(t *testing.T) {
	ch := startMirror(t, 4096)
	req := httptest.NewRequest(http.MethodGet, "http://target.internal/x", nil)
	req.RemoteAddr = "1.1.1.1:2"
	req.Header.Set("X-Forwarded-Host", "client.example.com")
	resp := &http.Response{StatusCode: 200, Request: req, Body: io.NopCloser(strings.NewReader("resp-body"))}
	sampleResponse(resp)
	if _, err := io.ReadAll(resp.Body); err != nil {
		t.Fatal(err)
	}
	ev := waitEvent(t, ch)
	if ev.Direction != "resp" || ev.StatusCode != 200 || ev.Domain != "client.example.com" ||
		ev.Method != "GET" || ev.Path != "/x" || ev.RemoteAddr != "1.1.1.1:2" || ev.Snippet != "resp-body" {
		t.Fatalf("resp event wrong: %+v", ev)
	}
}

func TestSampleResponseDomainFallback(t *testing.T) {
	ch := startMirror(t, 4096)
	// 无 XFH → req.Host
	req := httptest.NewRequest(http.MethodGet, "http://target.internal/x", nil)
	resp := &http.Response{StatusCode: 200, Request: req, Body: io.NopCloser(strings.NewReader("a"))}
	sampleResponse(resp)
	io.ReadAll(resp.Body)
	if ev := waitEvent(t, ch); ev.Domain != "target.internal" {
		t.Fatalf("fallback to req.Host failed: %+v", ev)
	}
	// Host 也空 → req.URL.Host
	req.Host = ""
	resp = &http.Response{StatusCode: 200, Request: req, Body: io.NopCloser(strings.NewReader("b"))}
	sampleResponse(resp)
	io.ReadAll(resp.Body)
	if ev := waitEvent(t, ch); ev.Domain != "target.internal" {
		t.Fatalf("fallback to req.URL.Host failed: %+v", ev)
	}
}

func TestSampleResponseDisabledNoWrap(t *testing.T) {
	review.Close()
	req := httptest.NewRequest(http.MethodGet, "http://t/x", nil)
	src := &closeTracker{ReadCloser: io.NopCloser(strings.NewReader("x"))}
	resp := &http.Response{StatusCode: 200, Request: req, Body: src}
	sampleResponse(resp)
	if resp.Body != src {
		t.Fatal("disabled mirror must not wrap response body")
	}
}

func TestReverseProxyEndToEnd(t *testing.T) {
	ch := startMirror(t, 4096)
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.WriteHeader(200)
		w.Write([]byte("echo:" + string(body)))
	}))
	defer backend.Close()
	u, _ := url.Parse(backend.URL)
	rp, _, err := newReverseProxy(u, true, "", "")
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "http://client.example.com/api", strings.NewReader("ping"))
	req.RemoteAddr = "5.5.5.5:5"
	rec := httptest.NewRecorder()
	rp.ServeHTTP(rec, req)
	if rec.Code != 200 || rec.Body.String() != "echo:ping" {
		t.Fatalf("proxy forwarding broken: code=%d body=%q", rec.Code, rec.Body.String())
	}
	evReq := waitEvent(t, ch)
	evResp := waitEvent(t, ch)
	if evReq.Direction != "req" || evReq.Domain != "client.example.com" || evReq.Method != "POST" ||
		evReq.Path != "/api" || evReq.RemoteAddr != "5.5.5.5:5" || evReq.StatusCode != 0 || evReq.Snippet != "ping" {
		t.Fatalf("req event wrong: %+v", evReq)
	}
	if evResp.Direction != "resp" || evResp.StatusCode != 200 || evResp.Domain != "client.example.com" ||
		evResp.Path != "/api" || evResp.Snippet != "echo:ping" {
		t.Fatalf("resp event wrong: %+v", evResp)
	}
}

func TestReverseProxyStreamingPrefix(t *testing.T) {
	ch := startMirror(t, 64)
	payload := strings.Repeat("s", 8192)
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fl := w.(http.Flusher)
		w.WriteHeader(200)
		for i := 0; i < 4; i++ {
			w.Write([]byte(payload[i*2048 : (i+1)*2048]))
			fl.Flush()
			time.Sleep(20 * time.Millisecond)
		}
	}))
	defer backend.Close()
	u, _ := url.Parse(backend.URL)
	rp, _, err := newReverseProxy(u, true, "", "")
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "http://stream.example.com/feed", nil)
	rec := httptest.NewRecorder()
	rp.ServeHTTP(rec, req) // FlushInterval:-1 流式转发
	if rec.Body.String() != payload {
		t.Fatalf("streaming body truncated/altered: len=%d want %d", rec.Body.Len(), len(payload))
	}
	// GET nil body → req 头事件；流式 resp 只采前 64 字节
	evReq := waitEvent(t, ch)
	evResp := waitEvent(t, ch)
	if evReq.Direction != "req" || evReq.Snippet != "" {
		t.Fatalf("req event wrong: %+v", evReq)
	}
	if evResp.Direction != "resp" || evResp.StatusCode != 200 || evResp.Snippet != payload[:64] {
		t.Fatalf("streaming resp should sample prefix only: %+v", evResp)
	}
	expectNoEvent(t, ch, 200*time.Millisecond)
}

func TestReverseProxy101NoRespEvent(t *testing.T) {
	ch := startMirror(t, 4096)
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hj, ok := w.(http.Hijacker)
		if !ok {
			return
		}
		conn, buf, err := hj.Hijack()
		if err != nil {
			return
		}
		defer conn.Close()
		buf.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n")
		buf.Flush()
		time.Sleep(300 * time.Millisecond) // 保持连接，等前端完成 101 转发
	}))
	defer backend.Close()
	u, _ := url.Parse(backend.URL)
	rp, _, err := newReverseProxy(u, true, "", "")
	if err != nil {
		t.Fatal(err)
	}
	front := httptest.NewServer(rp)
	defer front.Close()

	conn, err := net.Dial("tcp", front.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	req, _ := http.NewRequest(http.MethodGet, "http://client.example.com/ws", nil)
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	if err := req.Write(conn); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	resp, err := http.ReadResponse(bufio.NewReader(conn), req)
	if err != nil {
		t.Fatalf("read 101: %v", err)
	}
	if resp.StatusCode != 101 {
		t.Fatalf("want 101, got %d", resp.StatusCode)
	}
	// 握手请求有 req 事件；101 响应必须跳过采样
	ev := waitEvent(t, ch)
	if ev.Direction != "req" || ev.Path != "/ws" {
		t.Fatalf("upgrade req event wrong: %+v", ev)
	}
	expectNoEvent(t, ch, 400*time.Millisecond)
}
