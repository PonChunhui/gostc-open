package pluginproxy

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakePanel 模拟真实面板的插件响应（含 change 形态），并统计各路径调用次数。
type fakePanel struct {
	t   *testing.T
	srv *httptest.Server

	mu            sync.Mutex
	calls         map[string]int
	fail          bool
	slow          bool
	rejectUserCon string
}

func newFakePanel(t *testing.T) *fakePanel {
	t.Helper()
	p := &fakePanel{t: t, calls: make(map[string]int)}
	p.srv = httptest.NewServer(http.HandlerFunc(p.handle))
	t.Cleanup(p.srv.Close)
	return p
}

func (p *fakePanel) url() string { return p.srv.URL }

func (p *fakePanel) setFail(v bool) {
	p.mu.Lock()
	p.fail = v
	p.mu.Unlock()
}

func (p *fakePanel) setSlow(v bool) {
	p.mu.Lock()
	p.slow = v
	p.mu.Unlock()
}

func (p *fakePanel) setRejectUserConn(reason string) {
	p.mu.Lock()
	p.rejectUserCon = reason
	p.mu.Unlock()
}

func (p *fakePanel) count(op string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls[op]
}

func (p *fakePanel) handle(w http.ResponseWriter, r *http.Request) {
	op := strings.TrimPrefix(r.URL.Path, pluginPathPrefix)
	p.mu.Lock()
	p.calls[op]++
	fail, slow, rejectUserConn := p.fail, p.slow, p.rejectUserCon
	p.mu.Unlock()

	if slow {
		time.Sleep(200 * time.Millisecond)
	}
	if fail {
		http.Error(w, "panel boom", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	switch op {
	case "newProxy":
		// 真实面板总是 change(c, req.Content)：回显请求并改写 bandwidth_limit。
		var env struct {
			Content json.RawMessage `json:"content"`
		}
		_ = json.NewDecoder(r.Body).Decode(&env)
		content := map[string]any{}
		if len(env.Content) > 0 {
			_ = json.Unmarshal(env.Content, &content)
		}
		content["bandwidth_limit"] = "100KB"
		_ = json.NewEncoder(w).Encode(map[string]any{"unchange": false, "content": content})
	case "newUserConn":
		if rejectUserConn != "" {
			_ = json.NewEncoder(w).Encode(map[string]any{"reject": true, "reject_reason": rejectUserConn})
			return
		}
		_, _ = w.Write(successJSON)
	default:
		_, _ = w.Write(successJSON)
	}
}

func newTestProxy(t *testing.T, mode Mode, mutate func(*Options)) (*Server, *fakePanel) {
	t.Helper()
	panel := newFakePanel(t)
	opts := DefaultOptions()
	opts.Mode = mode
	opts.Logf = t.Logf
	if mutate != nil {
		mutate(&opts)
	}
	s := New(opts)
	s.SetPanelURL(panel.url())
	t.Cleanup(s.Stop)
	return s, panel
}

func callPlugin(t *testing.T, s *Server, op, content string) (int, []byte) {
	t.Helper()
	path := pluginPathPrefix + pluginPathFor(op)
	body := fmt.Sprintf(`{"version":"0.1.0","op":%q,"content":%s}`, op, content)
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes()
}

func pluginPathFor(op string) string {
	switch op {
	case opLogin:
		return "login"
	case opNewProxy:
		return "newProxy"
	case opCloseProxy:
		return "closeProxy"
	case opPing:
		return "ping"
	case opNewWorkConn:
		return "newWorkConn"
	case opNewUserConn:
		return "newUserConn"
	default:
		return strings.ToLower(op)
	}
}

const (
	testLoginContent = `{"metas":{"user":"u","password":"p"}}`
	testNewProxyBase = `{"metas":{"user":"u","password":"p","maxConn":"10"},"user":{"metas":{"user":"u","password":"p"},"run_id":"r1"},"proxy_name":"t1_tcp","proxy_type":"tcp","remote_port":7001,"bandwidth_limit":""}`
	testConnContent  = `{"user":{"metas":{"user":"u","password":"p"},"run_id":"r1"},"proxy_name":"t1_tcp"}`
)

func TestPingNeverForwarded(t *testing.T) {
	s, panel := newTestProxy(t, ModeEnforce, nil)
	if code, _ := callPlugin(t, s, opPing, `{}`); code != http.StatusOK {
		t.Fatalf("ping status = %d", code)
	}
	if got := panel.count("ping"); got != 0 {
		t.Fatalf("ping forwarded %d times, want 0", got)
	}
}

func TestLoginForwardCacheAndFallback(t *testing.T) {
	s, panel := newTestProxy(t, ModeEnforce, nil)
	code, body := callPlugin(t, s, opLogin, testLoginContent)
	if code != http.StatusOK || !strings.Contains(string(body), `"unchange":true`) {
		t.Fatalf("login forward failed: code=%d body=%s", code, body)
	}
	if got := panel.count("login"); got != 1 {
		t.Fatalf("panel login calls = %d, want 1", got)
	}

	panel.srv.Close()
	// 已缓存凭据：降级放行。
	code, body = callPlugin(t, s, opLogin, testLoginContent)
	if code != http.StatusOK || !strings.Contains(string(body), `"reject":false`) {
		t.Fatalf("cached login should allow: code=%d body=%s", code, body)
	}
	// 未缓存凭据：降级拒绝。
	code, body = callPlugin(t, s, opLogin, `{"metas":{"user":"x","password":"y"}}`)
	if code != http.StatusOK || !strings.Contains(string(body), `"reject":true`) {
		t.Fatalf("unknown login must be rejected: code=%d body=%s", code, body)
	}
}

func TestNewProxyDiffReplayPreservesNewConfig(t *testing.T) {
	s, panel := newTestProxy(t, ModeEnforce, nil)
	if code, body := callPlugin(t, s, opNewProxy, testNewProxyBase); code != http.StatusOK || !strings.Contains(string(body), `"unchange":false`) {
		t.Fatalf("newproxy forward failed: code=%d body=%s", code, body)
	}

	// 缓存里只能有面板改写字段，不能有 metas 等敏感信息。
	id, _ := hashIdentity("u", "p")
	e, ok := s.cache.get(cacheKey{op: opNewProxy, id: id, proxy: "t1_tcp"}, s.now())
	if !ok {
		t.Fatal("newproxy decision should be cached")
	}
	if _, ok := e.mutation["metas"]; ok {
		t.Fatal("cached mutation must not contain metas credentials")
	}
	if string(e.mutation["bandwidth_limit"]) != `"100KB"` {
		t.Fatalf("cached mutation = %v", e.mutation)
	}

	panel.srv.Close()
	// 客户端带着新 remote_port 重连：回放必须保留新配置，只覆盖带宽字段。
	changed := strings.Replace(testNewProxyBase, `"remote_port":7001`, `"remote_port":7002`, 1)
	code, body := callPlugin(t, s, opNewProxy, changed)
	if code != http.StatusOK {
		t.Fatalf("degraded newproxy status = %d", code)
	}
	var resp struct {
		Unchange bool           `json:"unchange"`
		Content  map[string]any `json:"content"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		t.Fatalf("unmarshal replay: %v body=%s", err, body)
	}
	if resp.Unchange {
		t.Fatalf("replay must carry cached mutation, got unchange=true: %s", body)
	}
	if resp.Content["remote_port"].(float64) != 7002 {
		t.Fatalf("remote_port = %v, want 7002 (new config preserved)", resp.Content["remote_port"])
	}
	if resp.Content["bandwidth_limit"] != "100KB" {
		t.Fatalf("bandwidth_limit = %v, want 100KB", resp.Content["bandwidth_limit"])
	}
}

func TestRejectConnectionDoesNotInvalidate(t *testing.T) {
	s, panel := newTestProxy(t, ModeEnforce, nil)
	if code, _ := callPlugin(t, s, opLogin, testLoginContent); code != http.StatusOK {
		t.Fatal("login failed")
	}
	if code, _ := callPlugin(t, s, opNewProxy, testNewProxyBase); code != http.StatusOK {
		t.Fatal("newproxy failed")
	}
	id, _ := hashIdentity("u", "p")

	panel.setRejectUserConn("reject connection")
	code, body := callPlugin(t, s, opNewUserConn, testConnContent)
	if code != http.StatusOK || !strings.Contains(string(body), `"reject":true`) {
		t.Fatalf("IP reject should be forwarded: code=%d body=%s", code, body)
	}
	if _, ok := s.cache.get(cacheKey{op: opLogin, id: id}, s.now()); !ok {
		t.Fatal("IP admission rejection must not invalidate login cache")
	}
	if _, ok := s.cache.get(cacheKey{op: opNewProxy, id: id, proxy: "t1_tcp"}, s.now()); !ok {
		t.Fatal("IP admission rejection must not invalidate newproxy cache")
	}

	// 隧道级拒绝（expired）必须清缓存。
	panel.setRejectUserConn("expired")
	_, body = callPlugin(t, s, opNewUserConn, testConnContent)
	if !strings.Contains(string(body), `"reject_reason":"expired"`) {
		t.Fatalf("expected expired reject, got %s", body)
	}
	if _, ok := s.cache.get(cacheKey{op: opLogin, id: id}, s.now()); ok {
		t.Fatal("tunnel-level rejection must invalidate login cache")
	}
}

func TestNewUserConnDirectCacheHit(t *testing.T) {
	s, panel := newTestProxy(t, ModeEnforce, nil)
	if code, _ := callPlugin(t, s, opLogin, testLoginContent); code != http.StatusOK {
		t.Fatal("login failed")
	}
	// 只缓存 NewUserConn 成功，不缓存 NewProxy，避免回退掩盖直查键错误。
	if code, _ := callPlugin(t, s, opNewUserConn, testConnContent); code != http.StatusOK {
		t.Fatal("newuserconn baseline failed")
	}
	id, _ := hashIdentity("u", "p")
	if _, ok := s.cache.get(cacheKey{op: opNewUserConn, id: id, proxy: "t1_tcp"}, s.now()); !ok {
		t.Fatal("NewUserConn success must be cached under proxy name")
	}
	panel.srv.Close()
	code, body := callPlugin(t, s, opNewUserConn, testConnContent)
	if code != http.StatusOK || !strings.Contains(string(body), `"reject":false`) {
		t.Fatalf("direct cached NewUserConn should allow: code=%d body=%s", code, body)
	}
}

func TestDegradedTransitionLoggedOnce(t *testing.T) {
	var mu sync.Mutex
	var logs []string
	s, panel := newTestProxy(t, ModeEnforce, func(o *Options) {
		o.Logf = func(format string, args ...any) {
			mu.Lock()
			logs = append(logs, fmt.Sprintf(format, args...))
			mu.Unlock()
		}
	})
	callPlugin(t, s, opLogin, testLoginContent)
	panel.setFail(true)
	callPlugin(t, s, opLogin, testLoginContent)
	callPlugin(t, s, opLogin, testLoginContent)
	panel.setFail(false)
	callPlugin(t, s, opLogin, testLoginContent)

	mu.Lock()
	defer mu.Unlock()
	degraded, recovered := 0, 0
	for _, line := range logs {
		if strings.Contains(line, "进入本地缓存降级") {
			degraded++
		}
		if strings.Contains(line, "退出本地缓存降级") {
			recovered++
		}
	}
	if degraded != 1 || recovered != 1 {
		t.Fatalf("transition logs = %v (degraded=%d recovered=%d)", logs, degraded, recovered)
	}
}

func TestObserveCoverageStats(t *testing.T) {
	s, _ := newTestProxy(t, ModeObserve, nil)
	callPlugin(t, s, opLogin, testLoginContent)
	callPlugin(t, s, opLogin, testLoginContent)
	st := s.stats.snapshot()["Login"]
	if st.CacheMisses != 1 || st.CacheHits != 1 {
		t.Fatalf("coverage stats = %+v, want 1 miss + 1 hit", st)
	}
}

func TestCloseProxyCacheDeletion(t *testing.T) {
	s, panel := newTestProxy(t, ModeEnforce, nil)
	id, _ := hashIdentity("u", "p")
	key := cacheKey{op: opNewProxy, id: id, proxy: "t1_tcp"}

	if code, _ := callPlugin(t, s, opNewProxy, testNewProxyBase); code != http.StatusOK {
		t.Fatal("newproxy failed")
	}
	if _, ok := s.cache.get(key, s.now()); !ok {
		t.Fatal("newproxy should be cached")
	}
	if code, _ := callPlugin(t, s, opCloseProxy, testConnContent); code != http.StatusOK {
		t.Fatal("closeProxy failed")
	}
	if _, ok := s.cache.get(key, s.now()); ok {
		t.Fatal("panel-up CloseProxy should delete proxy cache")
	}

	// 降级期间的 CloseProxy 只返回成功，不能删除缓存（否则客户端随后重连无法注册）。
	if code, _ := callPlugin(t, s, opNewProxy, testNewProxyBase); code != http.StatusOK {
		t.Fatal("newproxy re-cache failed")
	}
	panel.srv.Close()
	code, body := callPlugin(t, s, opCloseProxy, testConnContent)
	if code != http.StatusOK || !strings.Contains(string(body), `"reject":false`) {
		t.Fatalf("degraded closeProxy should success: code=%d body=%s", code, body)
	}
	if _, ok := s.cache.get(key, s.now()); !ok {
		t.Fatal("degraded CloseProxy must keep proxy cache for reconnect")
	}
}

func TestObserveModeNeverFallsBack(t *testing.T) {
	s, panel := newTestProxy(t, ModeObserve, nil)
	if code, _ := callPlugin(t, s, opLogin, testLoginContent); code != http.StatusOK {
		t.Fatal("login failed")
	}
	panel.srv.Close()
	code, _ := callPlugin(t, s, opLogin, testLoginContent)
	if code != http.StatusBadGateway {
		t.Fatalf("observe mode must not fall back, status=%d", code)
	}
}

func TestPanelTimeoutFallsBack(t *testing.T) {
	s, panel := newTestProxy(t, ModeEnforce, func(o *Options) {
		o.PanelTimeout = 50 * time.Millisecond
	})
	if code, _ := callPlugin(t, s, opLogin, testLoginContent); code != http.StatusOK {
		t.Fatal("baseline login failed")
	}
	panel.setSlow(true)

	start := time.Now()
	code, body := callPlugin(t, s, opLogin, testLoginContent)
	elapsed := time.Since(start)
	if code != http.StatusOK || !strings.Contains(string(body), `"reject":false`) {
		t.Fatalf("timeout should fall back to cache: code=%d body=%s", code, body)
	}
	if elapsed > 500*time.Millisecond {
		t.Fatalf("fallback took %s, want bounded by panel timeout", elapsed)
	}
}

func TestBreakerStopsForwardingDuringOpenWindow(t *testing.T) {
	s, panel := newTestProxy(t, ModeEnforce, nil)
	now := time.Unix(1_700_000_000, 0)
	s.opts.Now = func() time.Time { return now }
	panel.setFail(true)

	// 三次失败触发打开；期间无缓存，返回 reject。
	for i := 0; i < breakerFailThreshold; i++ {
		callPlugin(t, s, opLogin, testLoginContent)
		now = now.Add(100 * time.Millisecond)
	}
	if got := panel.count("login"); got != breakerFailThreshold {
		t.Fatalf("panel calls = %d, want %d", got, breakerFailThreshold)
	}
	// 打开窗口内、探测间隔未到：不转发。
	callPlugin(t, s, opLogin, testLoginContent)
	if got := panel.count("login"); got != breakerFailThreshold {
		t.Fatalf("breaker should skip forwarding, panel calls = %d", got)
	}
	// 超过探测间隔：允许一次半开探测。
	now = now.Add(2 * time.Second)
	callPlugin(t, s, opLogin, testLoginContent)
	if got := panel.count("login"); got != breakerFailThreshold+1 {
		t.Fatalf("expected one half-open probe, panel calls = %d", got)
	}
}

func TestUnknownPathAndMethod(t *testing.T) {
	s, _ := newTestProxy(t, ModeEnforce, nil)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/public/other", strings.NewReader("{}"))
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown path status = %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, pluginPathPrefix+"login", nil)
	rec = httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET status = %d", rec.Code)
	}
}

func TestServeHTTPConcurrent(t *testing.T) {
	s, _ := newTestProxy(t, ModeEnforce, nil)
	var wg sync.WaitGroup
	var failures atomic.Int32
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			code, body := callPlugin(t, s, opLogin, testLoginContent)
			if code != http.StatusOK || !strings.Contains(string(body), `"reject":false`) {
				failures.Add(1)
			}
		}()
	}
	wg.Wait()
	if failures.Load() != 0 {
		t.Fatalf("%d concurrent requests failed", failures.Load())
	}
}

func TestStartStop(t *testing.T) {
	s := New(DefaultOptions())
	panel := newFakePanel(t)
	defer panel.srv.Close()
	s.SetPanelURL(panel.url())
	addr, err := s.Start()
	if err != nil || addr == "" {
		t.Fatalf("start: addr=%q err=%v", addr, err)
	}
	body := fmt.Sprintf(`{"op":%q,"content":{}}`, opPing)
	httpClient := &http.Client{Timeout: 500 * time.Millisecond, Transport: &http.Transport{DisableKeepAlives: true}}
	resp, err := httpClient.Post(addr+pluginPathPrefix+"ping", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	data, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(data), `"reject":false`) {
		t.Fatalf("ping via listener: code=%d body=%s", resp.StatusCode, data)
	}
	s.Stop()
	if _, err := httpClient.Post(addr+pluginPathPrefix+"ping", "application/json", strings.NewReader(body)); err == nil {
		t.Fatal("listener should be closed after Stop")
	}
	s.Stop() // 幂等
}

func TestModeOffDoesNotStart(t *testing.T) {
	s := New(Options{Mode: ModeOff})
	addr, err := s.Start()
	if err != nil || addr != "" {
		t.Fatalf("off mode: addr=%q err=%v", addr, err)
	}
	s.Stop()
}
