package event

import (
	"testing"

	v1 "github.com/fatedier/frp/pkg/config/v1"
)

func TestApplyPluginAddrCopies(t *testing.T) {
	hooks := []v1.HTTPPluginOptions{
		{Name: "login", Addr: "https://panel.example.com", Path: "/api/v1/public/frp/login"},
		{Name: "ping", Addr: "https://panel.example.com", Path: "/api/v1/public/frp/ping"},
	}
	cfg := v1.ServerConfig{HTTPPlugins: hooks}

	applyPluginAddr(&cfg, "http://127.0.0.1:12345")

	for _, h := range cfg.HTTPPlugins {
		if h.Addr != "http://127.0.0.1:12345" {
			t.Fatalf("plugin %s addr = %q, want local proxy", h.Name, h.Addr)
		}
	}
	// 关键：不得原地修改调用方切片，否则 CacheSave 会把本机端口写进离线缓存。
	if hooks[0].Addr != "https://panel.example.com" {
		t.Fatalf("caller slice mutated: %q", hooks[0].Addr)
	}
}

func TestApplyPluginAddrEmptyKeepsOriginal(t *testing.T) {
	hooks := []v1.HTTPPluginOptions{{Name: "login", Addr: "https://panel.example.com"}}
	cfg := v1.ServerConfig{HTTPPlugins: hooks}
	applyPluginAddr(&cfg, "")
	if cfg.HTTPPlugins[0].Addr != "https://panel.example.com" {
		t.Fatalf("empty addr must not rewrite, got %q", cfg.HTTPPlugins[0].Addr)
	}
}

func TestApplyPluginAddrNoPlugins(t *testing.T) {
	cfg := v1.ServerConfig{}
	applyPluginAddr(&cfg, "http://127.0.0.1:1")
	if len(cfg.HTTPPlugins) != 0 {
		t.Fatal("no plugins should stay empty")
	}
}
