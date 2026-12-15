package service

import (
	"encoding/json"
	"testing"
)

// TestNewProxyPreservesGroupAndMetas 回归：NewProxy 插件返回的 content 会被 frps
// 用于替换原始代理配置（server/control.go handleNewProxy）。若 Content 结构体未捕获
// group/group_key/metas 等字段，它们会在 unmarshal→return→marshal 过程中被丢弃，
// 导致负载均衡组失效（端口冲突）、QoS（maxConn/rLimiter/ipSet）与 host 高级字段丢失。
// 本测试经 JSON 往返（与 frps 实际路径一致）验证这些字段被完整保留。
func TestNewProxyPreservesGroupAndMetas(t *testing.T) {
	setupSshRunCache(t)
	s := &service{}

	var np NewProxyReq
	np.Content.ProxyName = "t1_lb"
	np.Content.ProxyType = "tcp"
	np.Content.RemotePort = 9034
	np.Content.Group = "grp-code"
	np.Content.GroupKey = "grp-key"
	np.Content.Locations = []string{"/api"}
	np.Content.Metas = map[string]string{
		"user":     "tu",
		"password": "tp",
		"maxConn":  "100",
		"rLimiter": "20",
		"ipSet":    `["1.1.1.1"]`,
	}

	ret, err := s.NewProxy(np)
	if err != nil {
		t.Fatalf("NewProxy 应通过: %v", err)
	}
	b, err := json.Marshal(ret)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if m["group"] != "grp-code" {
		t.Fatalf("group 应保留, got %v", m["group"])
	}
	if m["group_key"] != "grp-key" {
		t.Fatalf("group_key 应保留, got %v", m["group_key"])
	}
	// 复用器能力已移除：插件不再透传 multiplexer/route_by_http_user，
	// 第三方 frpc 注册 tcpmux 代理时得到空 multiplexer，frps 以 unknown multiplexer 拒绝。
	if v, ok := m["multiplexer"]; ok {
		t.Fatalf("multiplexer 不应再透传, got %v", v)
	}
	metas, ok := m["metas"].(map[string]any)
	if !ok {
		t.Fatalf("metas 应为 map, got %T", m["metas"])
	}
	if metas["maxConn"] != "100" || metas["rLimiter"] != "20" || metas["ipSet"] != `["1.1.1.1"]` {
		t.Fatalf("QoS metas 应保留, got %v", metas)
	}
	locs, ok := m["locations"].([]any)
	if !ok || len(locs) != 1 || locs[0] != "/api" {
		t.Fatalf("locations 应保留, got %v", m["locations"])
	}
}
