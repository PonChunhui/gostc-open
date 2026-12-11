package cfgverify

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/fatedier/frp/pkg/policy/featuregate"
)

const validFrpcToml = `
serverAddr = "1.2.3.4"
serverPort = 7000

[[proxies]]
name = "ssh"
type = "tcp"
localIP = "127.0.0.1"
localPort = 22
remotePort = 6000
`

const validFrpcIni = `[common]
server_addr = 1.2.3.4
server_port = 7000

[ssh]
type = tcp
local_ip = 127.0.0.1
local_port = 22
remote_port = 6000
`

const validFrpsToml = `
bindPort = 7000
`

// TestVerifyTable 表驱动：frpc/frps × TOML/INI × 合法/非法。
func TestVerifyTable(t *testing.T) {
	cases := []struct {
		name     string
		typ      string
		content  string
		wantOK   bool
		wantFmt  string
		wantLine bool // 期望错误带行号
	}{
		{"frpc合法TOML", "frpc", validFrpcToml, true, "toml", false},
		{"frpc合法INI", "frpc", validFrpcIni, true, "ini", false},
		{"frps合法TOML", "frps", validFrpsToml, true, "toml", false},
		{"frpc坏TOML语法", "frpc", "serverAddr = \"1.2.3.4\"\nserverPort = [broken", false, "toml", true},
		{"frpc语义错误_tcpmux缺域名", "frpc", "serverAddr = \"1.2.3.4\"\nserverPort = 7000\n[[proxies]]\nname = \"mux\"\ntype = \"tcpmux\"\nmultiplexer = \"httpconnect\"\nlocalPort = 80\n", false, "toml", false},
		{"frps坏端口", "frps", "bindPort = 99999\n", false, "toml", false},
		{"frps坏TOML语法", "frps", "bindPort = [oops", false, "toml", true},
		{"未知类型", "xxx", validFrpcToml, false, "", false},
		{"空内容", "frpc", "", false, "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := Verify(tc.typ, tc.content)
			if res.OK != tc.wantOK {
				t.Fatalf("OK=%v want %v, errors=%+v warnings=%v", res.OK, tc.wantOK, res.Errors, res.Warnings)
			}
			if tc.wantFmt != "" && res.Format != tc.wantFmt {
				t.Fatalf("Format=%q want %q", res.Format, tc.wantFmt)
			}
			if tc.wantLine {
				if len(res.Errors) == 0 || res.Errors[0].Line <= 0 {
					t.Fatalf("期望带行号的错误, got %+v", res.Errors)
				}
			}
			if !tc.wantOK && len(res.Errors) == 0 {
				t.Fatal("失败结果必须含错误明细")
			}
		})
	}
}

// TestVerifySizeLimit 超限内容直接拒绝。
func TestVerifySizeLimit(t *testing.T) {
	big := strings.Repeat("a", MaxContentSize+1)
	res := Verify("frpc", big)
	if res.OK || len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, "上限") {
		t.Fatalf("超限应拒绝, got %+v", res)
	}
}

// TestFrpsWarning frps 类型必须带开放端口警告。
func TestFrpsWarning(t *testing.T) {
	res := Verify("frps", validFrpsToml)
	if !res.OK {
		t.Fatalf("合法 frps 应通过: %+v", res.Errors)
	}
	found := false
	for _, w := range res.Warnings {
		if strings.Contains(w, "端口") {
			found = true
		}
	}
	if !found {
		t.Fatalf("frps 应含端口警告, got %v", res.Warnings)
	}
}

// TestFeatureGateNoPollution B2 防回归：校验含 featureGates 的配置后，
// 进程全局 gates 必须恢复原值（校验期间临时开启 VirtualNet 不影响用后状态）。
func TestFeatureGateNoPollution(t *testing.T) {
	before := featuregate.Enabled(featuregate.VirtualNet)
	cfg := validFrpcToml + "\n[featureGates]\nVirtualNet = true\n"
	res := Verify("frpc", cfg)
	after := featuregate.Enabled(featuregate.VirtualNet)
	if before != after {
		t.Fatalf("featuregate 被污染: before=%v after=%v (res=%+v)", before, after, res)
	}
	if !res.OK {
		t.Logf("带 featureGates 配置校验未通过（可接受，重点是不污染）: %+v", res.Errors)
	}
}

// TestFeatureGateConcurrentNoPollution 并发校验不同 featureGates 配置，最终 gates 仍为原值。
func TestFeatureGateConcurrentNoPollution(t *testing.T) {
	before := featuregate.Enabled(featuregate.VirtualNet)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			content := validFrpcToml
			if i%2 == 0 {
				content += "\n[featureGates]\nVirtualNet = true\n"
			}
			Verify("frpc", content)
		}(i)
	}
	wg.Wait()
	if featuregate.Enabled(featuregate.VirtualNet) != before {
		t.Fatal("并发校验后 featuregate 未恢复原值")
	}
}

// TestVerifyForSave 门禁消息格式。
func TestVerifyForSave(t *testing.T) {
	if msg := VerifyForSave("frpc", validFrpcToml); msg != "" {
		t.Fatalf("合法配置门禁应放行, got %q", msg)
	}
	msg := VerifyForSave("frpc", "serverPort = [broken")
	if msg == "" || !strings.Contains(msg, "配置校验失败") {
		t.Fatalf("非法配置门禁应拦截, got %q", msg)
	}
	fmt.Println("门禁消息示例:", msg)
}