package pluginproxy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	pluginPathPrefix = "/api/v1/public/frp/"

	maxRequestBody  = 1 << 20
	maxResponseBody = 4 << 20

	breakerFailThreshold = 3
	breakerOpenWindow    = 5 * time.Second
	breakerProbeInterval = time.Second
	observeReportPeriod  = 5 * time.Minute
)

// Server 本机插件代理。零值不可用，请使用 New。
type Server struct {
	opts   Options
	cache  *ttlCache
	stats  *stats
	client *http.Client

	panelMu sync.RWMutex
	panel   string

	breaker breaker

	mu         sync.Mutex
	started    bool
	stopped    atomic.Bool
	degraded   atomic.Bool
	httpSrv    *http.Server
	ln         net.Listener
	listenAddr string
	addr       string

	stopCh    chan struct{}
	serveDone chan struct{}
}

// New 创建代理。默认 Mode=observe，不会静默改变数据面行为。
func New(opts Options) *Server {
	opts = opts.normalized()
	return &Server{
		opts:      opts,
		cache:     newTTLCache(opts.MaxEntries),
		stats:     newStats(),
		client:    &http.Client{Timeout: opts.PanelTimeout},
		stopCh:    make(chan struct{}),
		serveDone: make(chan struct{}),
	}
}

// Start 在 127.0.0.1 随机端口启动代理，返回形如 http://127.0.0.1:port 的地址。
// ModeOff 返回空地址与 nil error。
func (s *Server) Start() (string, error) {
	if s.opts.Mode == ModeOff {
		return "", nil
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", fmt.Errorf("插件本地代理监听失败: %w", err)
	}
	addr := "http://" + ln.Addr().String()

	s.mu.Lock()
	s.ln = ln
	s.listenAddr = ln.Addr().String()
	s.addr = addr
	s.httpSrv = &http.Server{Handler: s, ReadHeaderTimeout: 5 * time.Second}
	s.started = true
	srv := s.httpSrv
	s.mu.Unlock()

	go s.serveLoop(srv, ln)
	if s.opts.Mode == ModeObserve {
		go s.reportLoop()
	}
	s.logf("插件本地代理已启用: %s (mode=%s, TTL=%s, timeout=%s)", addr, s.opts.Mode, s.opts.TTL, s.opts.PanelTimeout)
	return addr, nil
}

// serveLoop 持续服务；Serve 异常退出时用同一端口重建，保持 frps 配置里的地址不变。
func (s *Server) serveLoop(srv *http.Server, ln net.Listener) {
	defer close(s.serveDone)
	for {
		err := srv.Serve(ln)
		if s.stopped.Load() || errors.Is(err, http.ErrServerClosed) {
			return
		}
		s.logf("插件本地代理监听异常: %v，1s 后重建", err)
		// Serve 返回时监听可能仍开着；先关掉再尝试同端口重建。
		_ = ln.Close()
		select {
		case <-s.stopCh:
			return
		case <-time.After(time.Second):
		}
		newLn, e := net.Listen("tcp", s.listenAddr)
		if e != nil {
			s.logf("插件本地代理重建监听失败: %v，继续重试", e)
			continue
		}
		s.mu.Lock()
		s.ln = newLn
		s.httpSrv = srv
		s.mu.Unlock()
		ln = newLn
	}
}

// Stop 幂等关闭代理。
func (s *Server) Stop() {
	s.mu.Lock()
	started := s.started
	s.mu.Unlock()
	if !started || s.stopped.Swap(true) {
		return
	}
	close(s.stopCh)

	s.mu.Lock()
	srv := s.httpSrv
	ln := s.ln
	s.mu.Unlock()

	if srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = srv.Shutdown(ctx)
		cancel()
	}
	if ln != nil {
		_ = ln.Close()
	}
	<-s.serveDone
	s.logf("插件本地代理已停止；最终统计: %s", s.stats.summary())
}

// Addr 返回代理地址；未启动或已停止返回空串。
func (s *Server) Addr() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopped.Load() {
		return ""
	}
	return s.addr
}

// SetPanelURL 更新面板基址。必须由节点在启动/重连路径调用，绝不能在插件热路径调用
// GenerateUrl.HttpUrl()（其 refresh 会做无超时的 HTTP GET）。
func (s *Server) SetPanelURL(raw string) {
	s.panelMu.Lock()
	s.panel = strings.TrimRight(strings.TrimSpace(raw), "/")
	s.panelMu.Unlock()
}

func (s *Server) panelURL() string {
	s.panelMu.RLock()
	defer s.panelMu.RUnlock()
	return s.panel
}

func (s *Server) now() time.Time { return s.opts.Now() }

func (s *Server) logf(format string, args ...any) {
	if s.opts.Logf != nil {
		s.opts.Logf(format, args...)
	}
}

// markDegraded 只在进入降级时打印一次，避免面板不可达期间每条心跳刷屏。
func (s *Server) markDegraded(err error) {
	if !s.degraded.CompareAndSwap(false, true) {
		return
	}
	if s.opts.Mode == ModeEnforce {
		s.logf("面板插件不可达，进入本地缓存降级（缓存 %d 项）: %v", s.cache.len(), err)
		return
	}
	s.logf("面板插件不可达（observe 模式，不兜底）: %v", err)
}

func (s *Server) markRecovered() {
	if s.degraded.CompareAndSwap(true, false) {
		s.logf("面板插件恢复，退出本地缓存降级")
	}
}

// ServeHTTP 处理 frps 的插件回调。仅接受 POST 与插件路径前缀。
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	defer func() {
		if rec := recover(); rec != nil {
			s.logf("插件本地代理 panic: %v", rec)
			writeJSON(w, http.StatusOK, rejectJSON("plugin proxy panic"))
		}
	}()

	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !strings.HasPrefix(r.URL.Path, pluginPathPrefix) {
		http.NotFound(w, r)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxRequestBody+1))
	if err != nil || len(body) > maxRequestBody {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	var req pluginRequest
	if err := json.Unmarshal(body, &req); err != nil || req.Op == "" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	s.stats.request(req.Op)

	switch req.Op {
	case opPing:
		// 面板该钩子当前为空实现；本地成功可避免面板不可达时拆掉健康会话，
		// 同时消除 N 条隧道 × 每 5s 的跨公网请求。
		writeJSON(w, http.StatusOK, successJSON)
		return
	case opCloseProxy:
		s.handleCloseProxy(w, r, body, req.Content)
		return
	}

	ident := parseRequestIdentity(req.Op, req.Content)
	now := s.now()

	// observe 模式也统计缓存覆盖率（只读，不改变行为）。
	if s.opts.Mode == ModeObserve {
		s.stats.covered(req.Op, s.wouldHit(req.Op, ident, now))
	}

	if s.breaker.allow(now) {
		data, pr, err := s.forward(r, body)
		if err == nil {
			s.breaker.success()
			s.markRecovered()
			s.stats.forwardOK(req.Op)
			if pr.Reject {
				s.stats.rejected(req.Op)
				if shouldInvalidate(req.Op, pr.RejectReason) && ident.ok {
					s.cache.invalidate(ident.id)
					if ident.userIDOK && ident.userID != ident.id {
						s.cache.invalidate(ident.userID)
					}
				}
			} else {
				s.remember(req.Op, ident, pr, now)
			}
			writeJSON(w, http.StatusOK, data)
			return
		}
		s.breaker.failure(now)
		s.markDegraded(err)
		s.stats.forwardFail(req.Op)
		if s.opts.Mode != ModeEnforce {
			http.Error(w, "panel unavailable", http.StatusBadGateway)
			return
		}
	} else {
		s.stats.breakerSkip(req.Op)
		if s.opts.Mode != ModeEnforce {
			http.Error(w, "panel unavailable", http.StatusBadGateway)
			return
		}
	}

	s.serveDegraded(w, req.Op, ident, now)
}

func (s *Server) handleCloseProxy(w http.ResponseWriter, r *http.Request, body []byte, content json.RawMessage) {
	ident := parseRequestIdentity(opCloseProxy, content)
	now := s.now()
	if s.breaker.allow(now) {
		data, pr, err := s.forward(r, body)
		if err == nil {
			s.breaker.success()
			s.markRecovered()
			s.stats.forwardOK(opCloseProxy)
			if !pr.Reject && ident.ok {
				s.cache.deleteProxy(ident.id, ident.proxy)
				if ident.userIDOK && ident.userID != ident.id {
					s.cache.deleteProxy(ident.userID, ident.proxy)
				}
			}
			writeJSON(w, http.StatusOK, data)
			return
		}
		s.breaker.failure(now)
		s.markDegraded(err)
		s.stats.forwardFail(opCloseProxy)
		if s.opts.Mode != ModeEnforce {
			http.Error(w, "panel unavailable", http.StatusBadGateway)
			return
		}
	} else if s.opts.Mode != ModeEnforce {
		// observe 模式必须与旧行为一致：面板不可用时返回错误，而不是伪造成功。
		http.Error(w, "panel unavailable", http.StatusBadGateway)
		return
	}
	// CloseProxy 是尽力而为：降级时返回成功，避免阻塞 frps 关闭代理。
	writeJSON(w, http.StatusOK, successJSON)
}

// forward 转发到面板并解析响应。任何非 2xx/非 JSON/缺关键字段均视为不可达。
func (s *Server) forward(r *http.Request, body []byte) ([]byte, pluginResponse, error) {
	base := s.panelURL()
	if base == "" {
		return nil, pluginResponse{}, errors.New("panel url not configured")
	}
	ctx, cancel := context.WithTimeout(r.Context(), s.opts.PanelTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+r.URL.Path, bytes.NewReader(body))
	if err != nil {
		return nil, pluginResponse{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if v := r.Header.Get("X-Frp-Reqid"); v != "" {
		req.Header.Set("X-Frp-Reqid", v)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, pluginResponse{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))
		return nil, pluginResponse{}, fmt.Errorf("panel status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBody))
	if err != nil {
		return nil, pluginResponse{}, err
	}
	pr, err := parseResponse(data)
	if err != nil {
		return nil, pluginResponse{}, err
	}
	return data, pr, nil
}

// remember 记录一次面板成功决策。NewProxy 只记录响应相对请求的顶层差异，
// 不保存完整响应（避免明文凭据 + 配置回退，评审 B1）。
func (s *Server) remember(op string, ident requestIdentity, pr pluginResponse, now time.Time) {
	if !ident.ok {
		return
	}
	switch op {
	case opNewProxy:
		diff, err := topLevelDiff(ident.content, pr.Content)
		if err != nil {
			s.logf("插件代理计算 NewProxy 差异失败，降级缓存按无差异处理: %v", err)
			diff = nil
		}
		e := cacheEntry{allow: true, mutation: diff}
		s.cache.put(cacheKey{op: op, id: ident.id, proxy: ident.proxy}, e, s.opts.TTL, now)
		// NewUserConn 的登录身份与 NewProxy 的代理凭据通常相同；不同时（SSH 网关）
		// 在登录身份下存一个别名，供跨 op 回退使用。
		if ident.userIDOK && ident.userID != ident.id {
			s.cache.put(cacheKey{op: op, id: ident.userID, proxy: ident.proxy}, e, s.opts.TTL, now)
		}
	case opLogin, opNewWorkConn:
		s.cache.put(cacheKey{op: op, id: ident.id}, cacheEntry{allow: true}, s.opts.TTL, now)
	case opNewUserConn:
		// NewUserConn 的准入是按代理粒度判定的（面板同时校验 proxy_name），
		// 因此缓存键必须带 proxy，否则降级直查永远 miss，只能靠 NewProxy 回退。
		s.cache.put(cacheKey{op: op, id: ident.id, proxy: ident.proxy}, cacheEntry{allow: true}, s.opts.TTL, now)
	}
}

// wouldHit 只读判断降级路径是否会命中（observe 覆盖率统计用）。
func (s *Server) wouldHit(op string, ident requestIdentity, now time.Time) bool {
	if !ident.ok {
		return false
	}
	switch op {
	case opLogin:
		_, ok := s.cache.get(cacheKey{op: opLogin, id: ident.id}, now)
		return ok
	case opNewProxy:
		_, ok := s.cache.get(cacheKey{op: opNewProxy, id: ident.id, proxy: ident.proxy}, now)
		return ok
	case opNewWorkConn:
		if _, ok := s.cache.get(cacheKey{op: opNewWorkConn, id: ident.id}, now); ok {
			return true
		}
		_, ok := s.cache.get(cacheKey{op: opLogin, id: ident.id}, now)
		return ok
	case opNewUserConn:
		if _, ok := s.cache.get(cacheKey{op: opNewUserConn, id: ident.id, proxy: ident.proxy}, now); ok {
			return true
		}
		_, ok := s.cache.get(cacheKey{op: opNewProxy, id: ident.id, proxy: ident.proxy}, now)
		return ok
	}
	return false
}

// serveDegraded 面板不可达时的本地决策。
func (s *Server) serveDegraded(w http.ResponseWriter, op string, ident requestIdentity, now time.Time) {
	if !ident.ok {
		s.stats.degraded(op, false)
		writeJSON(w, http.StatusOK, rejectJSON("panel unavailable"))
		return
	}
	switch op {
	case opLogin:
		if _, ok := s.cache.get(cacheKey{op: opLogin, id: ident.id}, now); ok {
			s.stats.degraded(op, true)
			writeJSON(w, http.StatusOK, successJSON)
			return
		}
	case opNewProxy:
		if e, ok := s.cache.get(cacheKey{op: opNewProxy, id: ident.id, proxy: ident.proxy}, now); ok {
			if len(e.mutation) == 0 {
				s.stats.degraded(op, true)
				writeJSON(w, http.StatusOK, successJSON)
				return
			}
			merged, err := mergeContent(ident.content, e.mutation)
			if err == nil {
				s.stats.degraded(op, true)
				writeJSON(w, http.StatusOK, changedJSON(merged))
				return
			}
			s.logf("插件代理合并 NewProxy 缓存失败: %v", err)
		}
	case opNewWorkConn:
		if _, ok := s.cache.get(cacheKey{op: opNewWorkConn, id: ident.id}, now); ok {
			s.stats.degraded(op, true)
			writeJSON(w, http.StatusOK, successJSON)
			return
		}
		if _, ok := s.cache.get(cacheKey{op: opLogin, id: ident.id}, now); ok {
			s.stats.degraded(op, true)
			writeJSON(w, http.StatusOK, successJSON)
			return
		}
	case opNewUserConn:
		if _, ok := s.cache.get(cacheKey{op: opNewUserConn, id: ident.id, proxy: ident.proxy}, now); ok {
			s.stats.degraded(op, true)
			writeJSON(w, http.StatusOK, successJSON)
			return
		}
		if _, ok := s.cache.get(cacheKey{op: opNewProxy, id: ident.id, proxy: ident.proxy}, now); ok {
			s.stats.degraded(op, true)
			writeJSON(w, http.StatusOK, successJSON)
			return
		}
	}
	s.stats.degraded(op, false)
	writeJSON(w, http.StatusOK, rejectJSON("panel unavailable"))
}

func writeJSON(w http.ResponseWriter, status int, body []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

// reportLoop observe 模式每 5 分钟输出一次覆盖率汇总。
func (s *Server) reportLoop() {
	ticker := time.NewTicker(observeReportPeriod)
	defer ticker.Stop()
	for {
		select {
		case <-s.stopCh:
			return
		case <-ticker.C:
			s.logf("%s", s.stats.summary())
		}
	}
}

// breaker 简单熔断：连续失败达到阈值后打开，打开期间每秒最多放行一个探测。
type breaker struct {
	mu        sync.Mutex
	failures  int
	openUntil time.Time
	lastProbe time.Time
}

func (b *breaker) allow(now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if now.Before(b.openUntil) {
		if !b.lastProbe.IsZero() && now.Sub(b.lastProbe) < breakerProbeInterval {
			return false
		}
		b.lastProbe = now
		return true
	}
	return true
}

func (b *breaker) success() {
	b.mu.Lock()
	b.failures = 0
	b.openUntil = time.Time{}
	b.lastProbe = time.Time{}
	b.mu.Unlock()
}

func (b *breaker) failure(now time.Time) {
	b.mu.Lock()
	b.failures++
	if b.failures >= breakerFailThreshold {
		b.openUntil = now.Add(breakerOpenWindow)
		if b.lastProbe.IsZero() {
			b.lastProbe = now
		}
	}
	b.mu.Unlock()
}
