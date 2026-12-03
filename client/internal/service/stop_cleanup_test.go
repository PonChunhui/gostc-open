package service

import (
	"testing"

	"gostc-sub/internal/common"
)

// A2 回归：Stop 必须连同 svcMap/svcUpdateMap 一起清理。
// 旧实现只删 frp 注册表不清应用态缓存，stop→start 复用同一实例时，
// 服务端重推的同 UpdateTag 被 checkUpdate 拒绝，隧道静默不恢复。
func TestClientStopClearsAppliedState(t *testing.T) {
	c := NewClient(common.NewGenerateUrl(false, "127.0.0.1:1"), "test-a2-client")
	c.svcMap.Store("tunnel-a", true)
	c.svcUpdateMap.Store("tunnel-a", "2026-01-01 00:00:00#2026-01-01 00:00:00")

	c.Stop()

	if _, ok := c.svcMap.Load("tunnel-a"); ok {
		t.Fatal("svcMap 未在 Stop 后清理")
	}
	if _, ok := c.svcUpdateMap.Load("tunnel-a"); ok {
		t.Fatal("svcUpdateMap 未在 Stop 后清理，重推同 tag 将被 checkUpdate 拒绝")
	}
	if State.Get(c.key) {
		t.Fatal("Stop 后运行态必须为 false")
	}
}

func TestNodeStopClearsAppliedState(t *testing.T) {
	n := NewNode(common.NewGenerateUrl(false, "127.0.0.1:1"), "test-a2-node", "")
	n.svcMap.Store("tunnel-b", true)
	n.svcUpdateMap.Store("tunnel-b", "2026-01-01 00:00:00#2026-01-01 00:00:00")

	n.Stop()

	if _, ok := n.svcMap.Load("tunnel-b"); ok {
		t.Fatal("svcMap 未在 Stop 后清理")
	}
	if _, ok := n.svcUpdateMap.Load("tunnel-b"); ok {
		t.Fatal("svcUpdateMap 未在 Stop 后清理")
	}
}

// Stop 幂等：重复调用不得 panic（frp 注册表 Del 对不存在 key 为 no-op）。
func TestClientStopIdempotent(t *testing.T) {
	c := NewClient(common.NewGenerateUrl(false, "127.0.0.1:1"), "test-a2-client-idempotent")
	c.svcMap.Store("tunnel-c", true)
	c.Stop()
	c.Stop()
}
