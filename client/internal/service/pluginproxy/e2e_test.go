//go:build e2e

package pluginproxy

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	frpclient "github.com/fatedier/frp/client"
	"github.com/fatedier/frp/package/frps"
	"github.com/fatedier/frp/pkg/config/source"
	v1 "github.com/fatedier/frp/pkg/config/v1"
)

// 故障注入 e2e：真实 frps + frpc + TCP echo + 可控假面板。
// 运行：GOSTC_E2E=1 go test -tags e2e -race -run TestE2E -v ./internal/service/pluginproxy/
func requireE2E(t *testing.T) {
	t.Helper()
	if os.Getenv("GOSTC_E2E") != "1" {
		t.Skip("set GOSTC_E2E=1 to run fault-injection e2e")
	}
}

type e2ePanel struct {
	t *testing.T

	mu    sync.Mutex
	addr  string
	ln    net.Listener
	srv   *http.Server
	calls map[string]int

	slow atomic.Bool
	fail atomic.Bool
}

func newE2EPanel(t *testing.T) *e2ePanel {
	t.Helper()
	p := &e2ePanel{t: t, calls: make(map[string]int)}
	p.start()
	t.Cleanup(p.stop)
	return p
}

func (p *e2ePanel) start() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ln != nil {
		return
	}
	addr := "127.0.0.1:0"
	if p.addr != "" {
		addr = strings.TrimPrefix(p.addr, "http://")
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		p.t.Fatalf("listen fake panel: %v", err)
	}
	if p.addr == "" {
		p.addr = "http://" + ln.Addr().String()
	}
	p.ln = ln
	srv := &http.Server{Handler: http.HandlerFunc(p.handle)}
	p.srv = srv
	go func() { _ = srv.Serve(ln) }()
}

func (p *e2ePanel) stop() {
	p.mu.Lock()
	srv, ln := p.srv, p.ln
	p.srv, p.ln = nil, nil
	p.mu.Unlock()
	if srv != nil {
		_ = srv.Close()
	}
	if ln != nil {
		_ = ln.Close()
	}
}

func (p *e2ePanel) restart() {
	p.stop()
	p.start()
}

func (p *e2ePanel) count(op string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls[op]
}

func (p *e2ePanel) handle(w http.ResponseWriter, r *http.Request) {
	op := strings.TrimPrefix(r.URL.Path, pluginPathPrefix)
	p.mu.Lock()
	p.calls[op]++
	p.mu.Unlock()

	if p.slow.Load() {
		time.Sleep(500 * time.Millisecond)
	}
	if p.fail.Load() {
		http.Error(w, "panel boom", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	switch op {
	case "newProxy":
		var env struct {
			Content json.RawMessage `json:"content"`
		}
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &env)
		content := map[string]any{}
		if len(env.Content) > 0 {
			_ = json.Unmarshal(env.Content, &content)
		}
		content["bandwidth_limit"] = "100KB"
		_ = json.NewEncoder(w).Encode(map[string]any{"unchange": false, "content": content})
	default:
		_, _ = w.Write(successJSON)
	}
}

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

func startEcho(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				_, _ = io.Copy(c, c)
			}(conn)
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

func startFRPS(t *testing.T, port int, pluginAddr string) (*frps.Service, func()) {
	t.Helper()
	ops := []struct {
		name string
		path string
		ops  []string
	}{
		{"login", "/api/v1/public/frp/login", []string{"Login"}},
		{"newProxy", "/api/v1/public/frp/newProxy", []string{"NewProxy"}},
		{"closeProxy", "/api/v1/public/frp/closeProxy", []string{"CloseProxy"}},
		{"ping", "/api/v1/public/frp/ping", []string{"Ping"}},
		{"newWorkConn", "/api/v1/public/frp/newWorkConn", []string{"NewWorkConn"}},
		{"newUserConn", "/api/v1/public/frp/newUserConn", []string{"NewUserConn"}},
	}
	plugins := make([]v1.HTTPPluginOptions, 0, len(ops))
	for _, op := range ops {
		plugins = append(plugins, v1.HTTPPluginOptions{Name: op.name, Addr: pluginAddr, Path: op.path, Ops: op.ops})
	}
	cfg := v1.ServerConfig{
		Auth:        v1.AuthServerConfig{Token: "node-token"},
		BindAddr:    "127.0.0.1",
		BindPort:    port,
		HTTPPlugins: plugins,
	}
	svc, err := frps.NewService(cfg)
	if err != nil {
		t.Fatalf("frps new: %v", err)
	}
	if err := svc.Start(); err != nil {
		t.Fatalf("frps start: %v", err)
	}
	var once sync.Once
	stop := func() { once.Do(svc.Stop) }
	t.Cleanup(stop)
	return svc, stop
}

func startFRPC(t *testing.T, frpsPort, backendPort, remotePort int, proxyName string) func() {
	t.Helper()
	disabled := false
	common := v1.ClientCommonConfig{
		ServerAddr: "127.0.0.1",
		ServerPort: frpsPort,
		Auth:       v1.AuthClientConfig{Token: "node-token"},
		Metadatas:  map[string]string{"user": "u", "password": "p"},
		Transport: v1.ClientTransportConfig{
			HeartbeatInterval: 1,
			HeartbeatTimeout:  3,
			TLS:               v1.TLSClientConfig{Enable: &disabled},
		},
		LoginFailExit: new(bool),
	}
	common.Complete()

	tcp := &v1.TCPProxyConfig{}
	tcp.Name = proxyName
	tcp.Type = "tcp"
	tcp.LocalIP = "127.0.0.1"
	tcp.LocalPort = backendPort
	tcp.RemotePort = remotePort

	src := source.NewConfigSource()
	if err := src.ReplaceAll([]v1.ProxyConfigurer{tcp}, nil); err != nil {
		t.Fatalf("config source: %v", err)
	}
	svc, err := frpclient.NewService(frpclient.ServiceOptions{
		Common:                 &common,
		ConfigSourceAggregator: source.NewAggregator(src),
	})
	if err != nil {
		t.Fatalf("frpc new: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() { _ = svc.Run(ctx) }()

	var once sync.Once
	stop := func() {
		once.Do(func() {
			cancel()
			svc.Close()
		})
	}
	t.Cleanup(stop)
	// 给登录/注册留出时间；调用方随后用 waitEcho 兜底。
	time.Sleep(300 * time.Millisecond)
	return stop
}

func dialEcho(port int, timeout time.Duration) error {
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), timeout)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	if _, err := conn.Write([]byte("ping")); err != nil {
		return err
	}
	buf := make([]byte, 4)
	if _, err := io.ReadFull(conn, buf); err != nil {
		return err
	}
	if string(buf) != "ping" {
		return fmt.Errorf("echo = %q", buf)
	}
	return nil
}

func waitEcho(t *testing.T, port int, d time.Duration) {
	t.Helper()
	deadline := time.Now().Add(d)
	var last error
	for time.Now().Before(deadline) {
		if err := dialEcho(port, 500*time.Millisecond); err == nil {
			return
		} else {
			last = err
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("tunnel port %d not ready within %s: %v", port, d, last)
}

func newE2EProxy(t *testing.T, panel *e2ePanel, ttl time.Duration, timeout time.Duration) *Server {
	t.Helper()
	pp := New(Options{Mode: ModeEnforce, TTL: ttl, PanelTimeout: timeout, Logf: t.Logf})
	pp.SetPanelURL(panel.addr)
	addr, err := pp.Start()
	if err != nil {
		t.Fatalf("proxy start: %v", err)
	}
	t.Cleanup(pp.Stop)
	if addr == "" {
		t.Fatal("proxy addr empty")
	}
	return pp
}

// 核心场景：面板消失后，旧连接不断、新连接可用；客户端带新配置重连不被旧响应覆盖；面板恢复后回到实时鉴权。
func TestE2EPanelOutageKeepsTunnel(t *testing.T) {
	requireE2E(t)
	backend := startEcho(t)
	frpsPort := freePort(t)
	remotePort := freePort(t)
	panel := newE2EPanel(t)
	pp := newE2EProxy(t, panel, 30*time.Second, time.Second)

	startFRPS(t, frpsPort, pp.Addr())
	stopFirst := startFRPC(t, frpsPort, backend, remotePort, "e2etunnel_tcp")
	waitEcho(t, remotePort, 10*time.Second)

	if n := panel.count("ping"); n != 0 {
		t.Fatalf("ping must not be forwarded, got %d", n)
	}

	longConn, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", remotePort))
	if err != nil {
		t.Fatalf("long conn: %v", err)
	}
	defer longConn.Close()
	_ = longConn.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := longConn.Write([]byte("ping")); err != nil {
		t.Fatalf("long conn baseline write: %v", err)
	}
	buf := make([]byte, 4)
	if _, err := io.ReadFull(longConn, buf); err != nil || string(buf) != "ping" {
		t.Fatalf("long conn baseline echo: %v %q", err, buf)
	}

	// 面板消失：心跳仍由本地 Ping 维持，旧连接与新连接都应可用。
	panel.stop()
	time.Sleep(2 * time.Second)
	_ = longConn.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := longConn.Write([]byte("ping")); err != nil {
		t.Fatalf("long conn after outage write: %v", err)
	}
	if _, err := io.ReadFull(longConn, buf); err != nil || string(buf) != "ping" {
		t.Fatalf("long conn after outage echo: %v %q", err, buf)
	}
	waitEcho(t, remotePort, 5*time.Second)

	// 降级期间客户端带新配置重连：同一 proxy name、新 remote_port。
	// 缓存必须只回放面板改写的 bandwidth_limit，不能把 remote_port 还原成旧值。
	stopFirst()
	time.Sleep(500 * time.Millisecond)
	remote2 := freePort(t)
	startFRPC(t, frpsPort, backend, remote2, "e2etunnel_tcp")
	waitEcho(t, remote2, 10*time.Second)

	// 面板恢复：熔断窗口后新连接应重新走面板（newUserConn 计数增长）。
	panel.restart()
	deadline := time.Now().Add(10 * time.Second)
	before := panel.count("newUserConn")
	for time.Now().Before(deadline) {
		_ = dialEcho(remote2, 500*time.Millisecond)
		if panel.count("newUserConn") > before {
			break
		}
		time.Sleep(300 * time.Millisecond)
	}
	if panel.count("newUserConn") <= before {
		t.Fatalf("panel did not resume plugin handling; newUserConn=%d", panel.count("newUserConn"))
	}
}

// TTL 到期后新连接 fail-closed，旧连接不受影响。
func TestE2ETTLExpiry(t *testing.T) {
	requireE2E(t)
	backend := startEcho(t)
	frpsPort := freePort(t)
	remotePort := freePort(t)
	panel := newE2EPanel(t)
	pp := newE2EProxy(t, panel, 2*time.Second, time.Second)

	startFRPS(t, frpsPort, pp.Addr())
	startFRPC(t, frpsPort, backend, remotePort, "e2etunnel_ttl")
	waitEcho(t, remotePort, 10*time.Second)

	longConn, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", remotePort))
	if err != nil {
		t.Fatal(err)
	}
	defer longConn.Close()

	panel.stop()
	time.Sleep(3 * time.Second)

	// 旧连接仍可用。
	_ = longConn.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := longConn.Write([]byte("ping")); err != nil {
		t.Fatalf("established conn should survive TTL: %v", err)
	}
	buf := make([]byte, 4)
	if _, err := io.ReadFull(longConn, buf); err != nil || string(buf) != "ping" {
		t.Fatalf("established conn echo after TTL: %v %q", err, buf)
	}

	// 新连接应被拒（缓存已过期，且没有其他 fallback）。
	if err := dialEcho(remotePort, 800*time.Millisecond); err == nil {
		t.Fatal("new connection should be rejected after cache TTL")
	}
}

// frps 自身重启（面板仍不可达）：缓存独立于 frps 生命周期，frpc 重登录/重注册应成功。
func TestE2EFRPSRestartDuringOutage(t *testing.T) {
	requireE2E(t)
	backend := startEcho(t)
	frpsPort := freePort(t)
	remotePort := freePort(t)
	panel := newE2EPanel(t)
	pp := newE2EProxy(t, panel, 30*time.Second, time.Second)

	_, stopFRPS := startFRPS(t, frpsPort, pp.Addr())
	startFRPC(t, frpsPort, backend, remotePort, "e2etunnel_frps_restart")
	waitEcho(t, remotePort, 10*time.Second)

	panel.stop()
	time.Sleep(time.Second)
	stopFRPS()
	time.Sleep(500 * time.Millisecond)

	startFRPS(t, frpsPort, pp.Addr())
	waitEcho(t, remotePort, 25*time.Second)
}

// 面板 hang 住（而非拒绝连接）：转发必须在超时内返回，不能拖死 frps。
func TestE2EPanelTimeoutUsesCache(t *testing.T) {
	requireE2E(t)
	backend := startEcho(t)
	frpsPort := freePort(t)
	remotePort := freePort(t)
	panel := newE2EPanel(t)
	pp := newE2EProxy(t, panel, 30*time.Second, 100*time.Millisecond)

	startFRPS(t, frpsPort, pp.Addr())
	startFRPC(t, frpsPort, backend, remotePort, "e2etunnel_slow")
	waitEcho(t, remotePort, 10*time.Second)

	panel.slow.Store(true)
	start := time.Now()
	waitEcho(t, remotePort, 3*time.Second)
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("slow panel should degrade within timeout, took %s", elapsed)
	}
}
