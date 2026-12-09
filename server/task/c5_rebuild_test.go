package task

import (
	"path/filepath"
	"testing"
	"time"

	"server/global"
	"server/model"
	"server/pkg/memory"
	cache2 "server/repository/cache"
)

// TestProbeRebuildsRegisteredFromRunning C5/D2：面板重启丢失注册缓存后，
// 客户端新鲜运行态上报应在一个探测周期内重建 proxy/tunnel/p2p 的注册态，无需等待客户端重连。
func TestProbeRebuildsRegisteredFromRunning(t *testing.T) {
	global.Cache = memory.NewMemory(filepath.Join(t.TempDir(), "cache.db"), time.Hour)
	db := openPhase1DB(t, &model.GostTunnelHealth{}, &model.GostNode{})

	node := &model.GostNode{Base: model.Base{Code: "n1"}, Key: "k-c5", Address: "127.0.0.1:7000"}
	_ = db.GostNode.Create(node)
	it := probeItem{Code: "p1", Type: model.TUNNEL_HEALTH_TYPE_PROXY, ClientCode: "c1", NodeCode: "n1"}
	cache2.SetClientOnline("c1", true, time.Hour)
	cache2.SetNodeOnline("n1", true, time.Hour)

	// 模拟面板重启：registered 缓存为空，仅有新鲜运行态上报。
	cache2.SetClientRunning("c1", map[string]bool{"p1": true})
	probeOne(db, it, node, time.Second)
	if !cache2.GetTunnelRegistered("p1") {
		t.Fatal("新鲜运行态应重建注册态（C5）")
	}
	if h := cache2.GetTunnelHealth("p1"); h.HealthStatus != model.TUNNEL_HEALTH_HEALTHY {
		t.Fatalf("在线+运行中应判定健康，实得 %d", h.HealthStatus)
	}

	// 运行态为 false → 注册态校正为未注册。
	cache2.SetClientRunning("c1", map[string]bool{"p1": false})
	probeOne(db, it, node, time.Second)
	if cache2.GetTunnelRegistered("p1") {
		t.Fatal("运行态 false 应校正注册态为未注册")
	}
}