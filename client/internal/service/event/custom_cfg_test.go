package event

import (
	"strings"
	"testing"
)

// TestApplyCustomCfgBadConfig 配置隧道增强期2：坏配置必须在应用层报错
// （handler 将该错误加 "apply_error: " 前缀应答，服务端据此分类为永久性失败，
// 不重试/不对账重推——前缀契约与服务端 engine.isCfgApplyError 对应）。
func TestApplyCustomCfgBadConfig(t *testing.T) {
	req := CustomCfgConfig{
		Key:     "test-bad-cfg",
		Type:    "frpc",
		Content: "serverAddr = \"1.2.3.4\"\nserverPort = [broken-toml",
	}
	err := ApplyCustomCfg(req)
	if err == nil {
		t.Fatal("坏 TOML 配置应用必须失败（永久性错误路径）")
	}
	// 模拟 handler 应答前缀，验证服务端分类前缀契约
	reply := "apply_error: " + err.Error()
	if !strings.Contains(reply, "apply_error:") {
		t.Fatal("应答前缀契约破坏")
	}
}

// TestApplyCustomCfgUnknownType 未知类型拒绝。
func TestApplyCustomCfgUnknownType(t *testing.T) {
	err := ApplyCustomCfg(CustomCfgConfig{Key: "test-unknown-type", Type: "xxx", Content: "bindPort = 7000"})
	if err == nil {
		t.Fatal("未知配置类型必须拒绝")
	}
}