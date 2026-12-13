package task

import (
	"testing"

	"server/model"
)

// 孤儿健康记录清理：隧道存在的健康行保留，隧道已删除的孤儿行被清理。
func TestCleanupOrphanHealth(t *testing.T) {
	q := openPhase1DB(t, &model.GostTunnelHealth{}, &model.GostClientHost{}, &model.GostClientForward{},
		&model.GostClientTunnel{}, &model.GostClientP2P{}, &model.GostClientProxy{})

	// 一条存在的 host 隧道 + 其健康记录（应保留）。
	host := &model.GostClientHost{Name: "alive", TargetIp: "127.0.0.1", TargetPort: "80", Enable: 1}
	host.Code = "h-alive"
	if err := q.GostClientHost.Create(host); err != nil {
		t.Fatal(err)
	}
	keep := &model.GostTunnelHealth{TunnelCode: "h-alive", TunnelType: model.TUNNEL_HEALTH_TYPE_HOST, HealthStatus: model.TUNNEL_HEALTH_HEALTHY}
	keep.Code = "health-keep"
	if err := q.GostTunnelHealth.Create(keep); err != nil {
		t.Fatal(err)
	}

	// 两条孤儿健康记录（对应隧道已删除，应清理）。
	for _, o := range []struct {
		code string
		typ  int
	}{{"h-gone", model.TUNNEL_HEALTH_TYPE_HOST}, {"f-gone", model.TUNNEL_HEALTH_TYPE_FORWARD}} {
		rec := &model.GostTunnelHealth{TunnelCode: o.code, TunnelType: o.typ}
		rec.Code = "health-" + o.code
		if err := q.GostTunnelHealth.Create(rec); err != nil {
			t.Fatal(err)
		}
	}

	cleanupOrphanHealth(q)

	if _, err := q.GostTunnelHealth.Where(q.GostTunnelHealth.TunnelCode.Eq("h-alive")).First(); err != nil {
		t.Fatalf("存在的隧道健康记录应保留: %v", err)
	}
	for _, code := range []string{"h-gone", "f-gone"} {
		if r, _ := q.GostTunnelHealth.Where(q.GostTunnelHealth.TunnelCode.Eq(code)).First(); r != nil {
			t.Fatalf("孤儿健康记录 %s 应被清理", code)
		}
	}
	if cnt, _ := q.GostTunnelHealth.Count(); cnt != 1 {
		t.Fatalf("清理后健康记录数 = %d, want 1", cnt)
	}

	// 幂等：再次清理无副作用。
	cleanupOrphanHealth(q)
	if cnt, _ := q.GostTunnelHealth.Count(); cnt != 1 {
		t.Fatalf("幂等清理后健康记录数 = %d, want 1", cnt)
	}
}
