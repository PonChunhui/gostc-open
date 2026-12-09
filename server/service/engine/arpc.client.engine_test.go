package engine

import (
	"server/global"
	"server/model"
	"testing"
)

// B：QoS Metadatas 生成——r_limiter→maxConn（并发上限）、conn_rate→rLimiter（新建连接速率）。
func TestTunnelMetadatas(t *testing.T) {
	auth := model.GostAuth{User: "u1", Password: "p1"}

	meta := tunnelMetadatas(auth, model.GostClientConfig{})
	if meta["user"] != "u1" || meta["password"] != "p1" {
		t.Fatalf("auth metadata lost: %v", meta)
	}
	if _, ok := meta["maxConn"]; ok {
		t.Fatalf("zero RLimiter must not emit maxConn: %v", meta)
	}
	if _, ok := meta["rLimiter"]; ok {
		t.Fatalf("zero ConnRate must not emit rLimiter: %v", meta)
	}

	meta = tunnelMetadatas(auth, model.GostClientConfig{RLimiter: 100, ConnRate: 20})
	if meta["maxConn"] != "100" {
		t.Fatalf("maxConn = %q, want 100", meta["maxConn"])
	}
	if meta["rLimiter"] != "20" {
		t.Fatalf("rLimiter = %q, want 20", meta["rLimiter"])
	}
}

// B：白名单 ipSet 下发——仅 WhiteEnable==1 且名单非空时生效。
func TestAdmissionIPSet(t *testing.T) {
	adm := model.GostClientAdmission{WhiteEnable: 1}
	adm.SetWhiteList([]string{"1.1.1.1", "2.2.2.2"})

	meta := map[string]string{}
	admissionIPSet(meta, adm)
	if meta["ipSet"] != `["1.1.1.1","2.2.2.2"]` {
		t.Fatalf("ipSet = %q", meta["ipSet"])
	}

	meta = map[string]string{}
	admissionIPSet(meta, model.GostClientAdmission{WhiteEnable: 2, WhiteList: adm.WhiteList})
	if _, ok := meta["ipSet"]; ok {
		t.Fatal("disabled whitelist must not emit ipSet")
	}

	meta = map[string]string{}
	admissionIPSet(meta, model.GostClientAdmission{WhiteEnable: 1})
	if _, ok := meta["ipSet"]; ok {
		t.Fatal("empty whitelist must not emit ipSet")
	}
}

// H：ProxyProtocol 列映射。
func TestProxyProtocolVersion(t *testing.T) {
	for _, c := range []struct {
		in   int
		want string
	}{{0, ""}, {1, "v1"}, {2, "v2"}, {9, ""}} {
		if got := proxyProtocolVersion(c.in); got != c.want {
			t.Fatalf("proxyProtocolVersion(%d) = %q, want %q", c.in, got, c.want)
		}
	}
}

// E/H：公共配置注入 ClientID 与系统 CA 开关。
func TestGenerateServerCommonCfg(t *testing.T) {
	old := global.Config
	defer func() { global.Config = old }()

	disable := false
	global.Config.DataPlaneTLS = &disable
	global.Config.DataPlaneTLSUseSystemCa = true

	node := model.GostNode{Address: "1.2.3.4:7000", Protocol: "tcp", WireProtocol: "v2"}
	node.Code = "node-code"
	auth := model.GostAuth{User: "u1", Password: "p1"}

	e := &ARpcClientEngine{}
	cfg := e.generateServerCommonCfg(3, node, auth, "tunnel-key")
	if cfg.ClientID != "tunnel-key" {
		t.Fatalf("ClientID = %q, want tunnel-key", cfg.ClientID)
	}
	if cfg.ServerAddr != "1.2.3.4" || cfg.ServerPort != 7000 {
		t.Fatalf("addr = %s:%d", cfg.ServerAddr, cfg.ServerPort)
	}
	if cfg.Auth.Token != "node-code" {
		t.Fatalf("token = %q", cfg.Auth.Token)
	}
	if cfg.Transport.TLS.Enable == nil || *cfg.Transport.TLS.Enable {
		t.Fatal("DataPlaneTLS=false must propagate")
	}
	if !cfg.Transport.TLS.UseSystemCa {
		t.Fatal("DataPlaneTLSUseSystemCa=true must propagate")
	}
	if cfg.Transport.PoolCount != 3 {
		t.Fatalf("poolCount = %d", cfg.Transport.PoolCount)
	}
	// C：节点级 wire protocol 透传。
	if cfg.Transport.WireProtocol != "v2" {
		t.Fatalf("WireProtocol = %q, want v2", cfg.Transport.WireProtocol)
	}
}

// C：wire protocol 参与节点指纹——切换即触发客户端配置重推。
func TestNodeFingerprintIncludesWireProtocol(t *testing.T) {
	n1 := model.GostNode{Domain: "a.com", Protocol: "tcp", Address: "1.2.3.4:7000", WireProtocol: "v1"}
	n2 := n1
	n2.WireProtocol = "v2"
	if n1.GenerateFingerprint() == n2.GenerateFingerprint() {
		t.Fatal("wire protocol 变化必须改变节点指纹")
	}
}

// D：监控端点配置参与节点指纹——变更即 bump UpdatedAt，节点 frps 重启监听生效。
func TestNodeFingerprintIncludesMetrics(t *testing.T) {
	n1 := model.GostNode{Domain: "a.com", Protocol: "tcp", Address: "1.2.3.4:7000"}
	for _, mutate := range []func(n *model.GostNode){
		func(n *model.GostNode) { n.MetricsPort = 9100 },
		func(n *model.GostNode) { n.MetricsUser = "mon" },
		func(n *model.GostNode) { n.MetricsPassword = "secret" },
	} {
		n2 := n1
		mutate(&n2)
		if n1.GenerateFingerprint() == n2.GenerateFingerprint() {
			t.Fatal("监控端点配置变化必须改变节点指纹")
		}
	}
}

// G：SSH 网关开关/端口决定 frps SSHTunnelGateway 配置。
func TestSshGatewayConfig(t *testing.T) {
	if off := sshGatewayConfig(model.GostNode{}); off.BindPort != 0 {
		t.Fatalf("默认应关闭 SSH 网关，got %+v", off)
	}
	// 开关开启但端口为 0 → 仍关闭（引擎侧兜底，服务层已校验）。
	if got := sshGatewayConfig(model.GostNode{SshGateway: 1, SshPort: 0}); got.BindPort != 0 {
		t.Fatalf("端口为 0 应关闭，got %+v", got)
	}
	on := sshGatewayConfig(model.GostNode{SshGateway: 1, SshPort: 2200})
	if on.BindPort != 2200 {
		t.Fatalf("BindPort = %d, want 2200", on.BindPort)
	}
	if on.AutoGenPrivateKeyPath == "" {
		t.Fatal("应配置自动生成主机密钥路径")
	}
	if on.AuthorizedKeysFile != "" {
		t.Fatal("不应配置 authorizedKeysFile（保持核心 token 强制校验）")
	}
}

// G：SSH 网关配置参与节点指纹——变更即触发节点配置重推。
func TestNodeFingerprintIncludesSsh(t *testing.T) {
	n1 := model.GostNode{Domain: "a.com", Protocol: "tcp", Address: "1.2.3.4:7000"}
	n2 := n1
	n2.SshGateway = 1
	n2.SshPort = 2200
	if n1.GenerateFingerprint() == n2.GenerateFingerprint() {
		t.Fatal("SSH 网关配置变化必须改变节点指纹")
	}
}

// 带宽收归套餐：恒用套餐 Limiter（mbps→KB）、mode=server，忽略用户历史自定义值。
func TestForwardBandwidthAlwaysPackage(t *testing.T) {
	f := model.GostClientForward{}
	f.Limiter = 10
	f.BandwidthLimit = "999MB" // 历史用户自定义值，应被忽略
	f.BandwidthMode = "client"
	limit, mode := forwardBandwidth(f)
	if limit != "1280KB" {
		t.Fatalf("limit = %q, want 1280KB（套餐 10mbps*128）", limit)
	}
	if mode != "server" {
		t.Fatalf("mode = %q, want server", mode)
	}
	// 套餐为 0 时亦恒套餐（0KB），不回退用户值。
	f.Limiter = 0
	limit, _ = forwardBandwidth(f)
	if limit != "0KB" {
		t.Fatalf("limit = %q, want 0KB", limit)
	}
}

// 节点级策略参与节点指纹——变更即触发该节点客户端配置重推（引擎动态剥离）。
func TestNodeFingerprintIncludesPolicy(t *testing.T) {
	n1 := model.GostNode{Domain: "a.com", Protocol: "tcp", Address: "1.2.3.4:7000", AllowMultiplexer: 1, AllowPortRange: 1}
	for _, mutate := range []func(n *model.GostNode){
		func(n *model.GostNode) { n.AllowMultiplexer = 0 },
		func(n *model.GostNode) { n.AllowPortRange = 0 },
	} {
		n2 := n1
		mutate(&n2)
		if n1.GenerateFingerprint() == n2.GenerateFingerprint() {
			t.Fatal("节点策略变化必须改变节点指纹")
		}
	}
}

// P1-4：节点策略引擎剥离——禁止复用器/范围端口时 ForwardConfig 输出强制为空，允许时保留用户值。
func TestNodePolicyStripsMultiplexerAndPortRange(t *testing.T) {
	base := model.GostClientForward{}
	base.Multiplexer = "tcpmux"
	base.PortRange = "8000-8010"

	cases := []struct {
		name       string
		allowMux   int
		allowRange int
		wantMux    string
		wantRange  string
	}{
		{"both_allowed", 1, 1, "tcpmux", "8000-8010"},
		{"mux_disallowed", 0, 1, "", "8000-8010"},
		{"range_disallowed", 1, 0, "tcpmux", ""},
		{"both_disallowed", 0, 0, "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := base
			f.Node = model.GostNode{AllowMultiplexer: c.allowMux, AllowPortRange: c.allowRange}
			mux, portRange := nodePolicy(f)
			if mux != c.wantMux {
				t.Fatalf("mux = %q, want %q", mux, c.wantMux)
			}
			if portRange != c.wantRange {
				t.Fatalf("portRange = %q, want %q", portRange, c.wantRange)
			}
		})
	}

	// 节点零值（未显式允许）默认剥离，防御兜底。
	f := base
	f.Node = model.GostNode{}
	if mux, pr := nodePolicy(f); mux != "" || pr != "" {
		t.Fatalf("zero-value node must strip both, got %q/%q", mux, pr)
	}
}
