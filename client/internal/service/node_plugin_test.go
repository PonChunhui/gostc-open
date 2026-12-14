package service

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"gostc-sub/internal/common"
)

// 节点启动时应拉起本机插件代理，并在 Stop 时关闭监听。
// 面板地址故意用不可达端口：代理必须独立于面板可用性启动。
func TestNodeStartsAndStopsPluginProxy(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("GOSTC_PLUGIN_CACHE", "observe")
	n := NewNode(common.NewGenerateUrl(false, "127.0.0.1:1"), "test-node-plugin-proxy", "")
	if err := n.Start(); err != nil {
		// 首轮连接失败是预期；代理仍应启动。
		t.Logf("start returned (expected for unreachable panel): %v", err)
	}

	n.pluginMu.RLock()
	addr, pp := n.pluginAddr, n.pluginProxy
	n.pluginMu.RUnlock()
	if pp == nil || addr == "" {
		t.Fatal("plugin proxy should be started in node mode")
	}
	if !strings.HasPrefix(addr, "http://127.0.0.1:") {
		t.Fatalf("plugin proxy addr = %q, want loopback", addr)
	}

	n.Stop()

	client := &http.Client{Timeout: 500 * time.Millisecond}
	body := `{"op":"Ping","content":{}}`
	if _, err := client.Post(addr+"/api/v1/public/frp/ping", "application/json", strings.NewReader(body)); err == nil {
		t.Fatal("plugin proxy listener should be closed after Stop")
	}
	n.Stop() // 幂等
}

func TestNodePluginEndpointFallsBackToPanel(t *testing.T) {
	t.Setenv("GOSTC_PLUGIN_CACHE", "off")
	n := NewNode(common.NewGenerateUrl(false, "127.0.0.1:1"), "test-node-plugin-fallback", "")
	if got := n.pluginEndpoint(); got != "http://127.0.0.1:1" {
		t.Fatalf("pluginEndpoint = %q, want panel url", got)
	}
}
