package engine

import (
	"strings"
	"testing"

	"github.com/fatedier/frp/pkg/config"
	v1 "github.com/fatedier/frp/pkg/config/v1"
	"server/global"
	"server/model"
)

func setupExportCfg(t *testing.T) {
	t.Helper()
	old := global.Config
	t.Cleanup(func() { global.Config = old })
	enable := true
	global.Config.DataPlaneTLS = &enable
	global.Config.DataPlaneTLSUseSystemCa = false
	global.Config.P2PStunServer = "stun.example.com:3478"
}

func exportTestNode() model.GostNode {
	n := model.GostNode{Address: "1.2.3.4:7000", Protocol: "tcp", WireProtocol: "v1", Domain: "example.com"}
	n.Code = "node-code"
	return n
}

// parseExportStrict 用 frp 官方严格模式解析导出 TOML（等价官方 frpc 默认 --strict_config=true）。
func parseExportStrict(t *testing.T, tomlStr string) v1.ClientConfig {
	t.Helper()
	var cfg v1.ClientConfig
	if err := config.LoadConfigure([]byte(tomlStr), &cfg, true, "toml"); err != nil {
		t.Fatalf("官方 frpc 严格解析失败: %v\nTOML:\n%s", err, tomlStr)
	}
	return cfg
}

func assertCommon(t *testing.T, cfg v1.ClientConfig, tomlStr string) {
	t.Helper()
	if cfg.ServerAddr != "1.2.3.4" || cfg.ServerPort != 7000 {
		t.Fatalf("addr = %s:%d, want 1.2.3.4:7000", cfg.ServerAddr, cfg.ServerPort)
	}
	if cfg.Auth.Token != "node-code" {
		t.Fatalf("token = %q, want node-code", cfg.Auth.Token)
	}
	if cfg.Metadatas["user"] != "u1" || cfg.Metadatas["password"] != "p1" {
		t.Fatalf("auth metas lost: %v", cfg.Metadatas)
	}
	// 整数必须写成 TOML 整数，而非 7000.0（否则官方 frpc 解析报类型错误）。
	for _, bad := range []string{"7000.0", "8080.0", "9090.0"} {
		if strings.Contains(tomlStr, bad) {
			t.Fatalf("整数被写成浮点 %q:\n%s", bad, tomlStr)
		}
	}
}

func TestExportForwardFrpcRoundTrip(t *testing.T) {
	db := setupLBDB(t)
	setupExportCfg(t)
	f := model.GostClientForward{TargetIp: "127.0.0.1", TargetPort: "8080", Port: "9090", GostClientConfig: model.GostClientConfig{Limiter: 10}, Node: exportTestNode()}
	f.Code = "fwd1"
	auth := model.GostAuth{User: "u1", Password: "p1"}

	tomlStr, err := ExportForwardFrpc(db, f, auth)
	if err != nil {
		t.Fatal(err)
	}
	cfg := parseExportStrict(t, tomlStr)
	assertCommon(t, cfg, tomlStr)
	if len(cfg.Proxies) != 2 {
		t.Fatalf("proxies = %d, want 2 (tcp+udp)", len(cfg.Proxies))
	}
	if cfg.Proxies[0].Type != "tcp" || cfg.Proxies[1].Type != "udp" {
		t.Fatalf("proxy types = %s/%s", cfg.Proxies[0].Type, cfg.Proxies[1].Type)
	}
	if cfg.ClientID != "fwd1" {
		t.Fatalf("clientID = %q, want fwd1", cfg.ClientID)
	}
}

func TestExportForwardPortRangeExpansion(t *testing.T) {
	db := setupLBDB(t)
	setupExportCfg(t)
	f := model.GostClientForward{TargetIp: "127.0.0.1", TargetPort: "8080", Port: "9090", GostClientConfig: model.GostClientConfig{Limiter: 10}, PortRange: "8000-8002", Node: exportTestNode()}
	f.Node.AllowPortRange = 1
	f.Code = "fwd2"
	auth := model.GostAuth{User: "u1", Password: "p1"}

	tomlStr, err := ExportForwardFrpc(db, f, auth)
	if err != nil {
		t.Fatal(err)
	}
	cfg := parseExportStrict(t, tomlStr)
	// tcp + udp + 3 个范围端口代理。
	if len(cfg.Proxies) != 5 {
		t.Fatalf("proxies = %d, want 5 (tcp+udp+3 range)", len(cfg.Proxies))
	}
	if !strings.Contains(tomlStr, "fwd2_range_8000") || !strings.Contains(tomlStr, "fwd2_range_8002") {
		t.Fatalf("范围端口代理名缺失:\n%s", tomlStr)
	}
}

func TestExportHostFrpcRoundTrip(t *testing.T) {
	db := setupLBDB(t)
	setupExportCfg(t)
	h := model.GostClientHost{TargetIp: "127.0.0.1", TargetPort: "8080", DomainPrefix: "test", GostClientConfig: model.GostClientConfig{Limiter: 10}, Node: exportTestNode()}
	h.Code = "host1"
	auth := model.GostAuth{User: "u1", Password: "p1"}

	tomlStr, err := ExportHostFrpc(db, h, auth)
	if err != nil {
		t.Fatal(err)
	}
	cfg := parseExportStrict(t, tomlStr)
	assertCommon(t, cfg, tomlStr)
	if len(cfg.Proxies) != 1 || cfg.Proxies[0].Type != "http" {
		t.Fatalf("proxies = %d, type = %s", len(cfg.Proxies), cfg.Proxies[0].Type)
	}
	if !strings.Contains(tomlStr, "test.example.com") {
		t.Fatalf("customDomains 缺失:\n%s", tomlStr)
	}
}

func TestExportHostHttpsPlugin(t *testing.T) {
	db := setupLBDB(t)
	setupExportCfg(t)
	h := model.GostClientHost{TargetIp: "127.0.0.1", TargetPort: "8443", TargetHttps: 1, DomainPrefix: "test", GostClientConfig: model.GostClientConfig{Limiter: 10}, Node: exportTestNode()}
	h.Code = "host2"
	auth := model.GostAuth{User: "u1", Password: "p1"}

	tomlStr, err := ExportHostFrpc(db, h, auth)
	if err != nil {
		t.Fatal(err)
	}
	parseExportStrict(t, tomlStr)
	if !strings.Contains(tomlStr, "http2https") {
		t.Fatalf("https 应注入 http2https 插件:\n%s", tomlStr)
	}
}

func TestExportTunnelFrpcRoundTrip(t *testing.T) {
	db := setupLBDB(t)
	setupExportCfg(t)
	tun := model.GostClientTunnel{TargetIp: "127.0.0.1", TargetPort: "8080", VKey: "vkey", GostClientConfig: model.GostClientConfig{Limiter: 10}, Node: exportTestNode()}
	tun.Code = "tun1"
	auth := model.GostAuth{User: "u1", Password: "p1"}

	tomlStr, err := ExportTunnelFrpc(db, tun, auth)
	if err != nil {
		t.Fatal(err)
	}
	cfg := parseExportStrict(t, tomlStr)
	assertCommon(t, cfg, tomlStr)
	if len(cfg.Proxies) != 2 {
		t.Fatalf("proxies = %d, want 2 (stcp+sudp)", len(cfg.Proxies))
	}
	if cfg.Proxies[0].Type != "stcp" || cfg.Proxies[1].Type != "sudp" {
		t.Fatalf("proxy types = %s/%s", cfg.Proxies[0].Type, cfg.Proxies[1].Type)
	}
}

func TestExportP2PFrpcRoundTrip(t *testing.T) {
	db := setupLBDB(t)
	setupExportCfg(t)
	p := model.GostClientP2P{TargetIp: "127.0.0.1", TargetPort: "8080", VKey: "vkey", GostClientConfig: model.GostClientConfig{Limiter: 10}, Forward: 1, Node: exportTestNode()}
	p.Code = "p2p1"
	auth := model.GostAuth{User: "u1", Password: "p1"}

	tomlStr, err := ExportP2PFrpc(db, p, auth)
	if err != nil {
		t.Fatal(err)
	}
	cfg := parseExportStrict(t, tomlStr)
	assertCommon(t, cfg, tomlStr)
	if len(cfg.Proxies) != 2 {
		t.Fatalf("proxies = %d, want 2 (xtcp+stcp 中继)", len(cfg.Proxies))
	}
	if cfg.Proxies[0].Type != "xtcp" || cfg.Proxies[1].Type != "stcp" {
		t.Fatalf("proxy types = %s/%s", cfg.Proxies[0].Type, cfg.Proxies[1].Type)
	}
}

func TestExportProxyFrpcRoundTrip(t *testing.T) {
	db := setupLBDB(t)
	setupExportCfg(t)
	p := model.GostClientProxy{Port: "1080", AuthUser: "su", AuthPwd: "sp", GostClientConfig: model.GostClientConfig{Limiter: 10}, Node: exportTestNode()}
	p.Code = "proxy1"
	auth := model.GostAuth{User: "u1", Password: "p1"}

	tomlStr, err := ExportProxyFrpc(db, p, auth)
	if err != nil {
		t.Fatal(err)
	}
	cfg := parseExportStrict(t, tomlStr)
	assertCommon(t, cfg, tomlStr)
	if len(cfg.Proxies) != 1 || cfg.Proxies[0].Type != "tcp" {
		t.Fatalf("proxies = %d, type = %s", len(cfg.Proxies), cfg.Proxies[0].Type)
	}
	if !strings.Contains(tomlStr, "socks5") {
		t.Fatalf("socks5 插件缺失:\n%s", tomlStr)
	}
}

// ToFrpcToml 整数保真：serverPort/localPort/remotePort 必须是 TOML 整数。
func TestToFrpcTomlIntegerFidelity(t *testing.T) {
	common := GenerateServerCommonCfg(1, exportTestNode(), model.GostAuth{User: "u1", Password: "p1"}, "k1")
	proxy := &v1.TCPProxyConfig{
		ProxyBaseConfig: v1.ProxyBaseConfig{
			Name:         "k1_tcp",
			Type:         "tcp",
			ProxyBackend: v1.ProxyBackend{LocalIP: "127.0.0.1", LocalPort: 8080},
		},
		RemotePort: 9090,
	}
	tomlStr, err := ToFrpcToml(common, []v1.ProxyConfigurer{proxy})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(tomlStr, "serverPort = 7000") {
		t.Fatalf("serverPort 应为整数 7000:\n%s", tomlStr)
	}
	if !strings.Contains(tomlStr, "remotePort = 9090") || !strings.Contains(tomlStr, "localPort = 8080") {
		t.Fatalf("端口应为整数:\n%s", tomlStr)
	}
	parseExportStrict(t, tomlStr)
}
