package task

import (
	"testing"
	"time"

	"server/model"
	cache2 "server/repository/cache"
)

// TestMarkDisabledTunnels 停用隧道应被标记为"已停用"，清除残留的"健康"缓存；
// 启用隧道不受影响。修复停用后组详情/健康页仍显示健康的问题。
func TestMarkDisabledTunnels(t *testing.T) {
	db := openPhase1DB(t, &model.GostTunnelHealth{}, &model.GostClientForward{}, &model.GostClientHost{},
		&model.GostClientProxy{}, &model.GostClientTunnel{}, &model.GostClientP2P{})

	disabled := &model.GostClientForward{Enable: 2, UserCode: "u1", ClientCode: "c1", NodeCode: "n1"}
	disabled.Code = "f-disabled"
	if err := db.GostClientForward.Create(disabled); err != nil {
		t.Fatal(err)
	}
	enabled := &model.GostClientForward{Enable: 1, UserCode: "u1", ClientCode: "c1", NodeCode: "n1"}
	enabled.Code = "f-enabled"
	if err := db.GostClientForward.Create(enabled); err != nil {
		t.Fatal(err)
	}

	// 残留的旧"健康"状态（停用前探测写入，NoExpiration 不会自动过期）。
	cache2.SetTunnelHealth("f-disabled", cache2.TunnelHealth{
		TunnelCode: "f-disabled", HealthStatus: model.TUNNEL_HEALTH_HEALTHY,
		TunnelRegistered: 1, LastCheckAt: time.Now().Unix(),
	})
	cache2.SetTunnelRegistered("f-disabled", true)
	cache2.SetTunnelHealth("f-enabled", cache2.TunnelHealth{
		TunnelCode: "f-enabled", HealthStatus: model.TUNNEL_HEALTH_HEALTHY, TunnelRegistered: 1,
	})

	markDisabledTunnels(db)

	h := cache2.GetTunnelHealth("f-disabled")
	if h.HealthStatus != 0 || h.TunnelRegistered != 2 || h.LastError != "隧道已停用" {
		t.Fatalf("停用隧道应标记已停用， got status=%d reg=%d err=%q", h.HealthStatus, h.TunnelRegistered, h.LastError)
	}
	if cache2.GetTunnelRegistered("f-disabled") {
		t.Fatal("停用隧道注册态应为 false")
	}
	// 落库一致。
	row, err := db.GostTunnelHealth.Where(db.GostTunnelHealth.TunnelCode.Eq("f-disabled")).First()
	if err != nil || row.HealthStatus != 0 || row.LastError != "隧道已停用" {
		t.Fatalf("停用状态应落库，err=%v row=%+v", err, row)
	}
	// 启用隧道不被改动。
	he := cache2.GetTunnelHealth("f-enabled")
	if he.HealthStatus != model.TUNNEL_HEALTH_HEALTHY {
		t.Fatalf("启用隧道不应被标记停用，got status=%d", he.HealthStatus)
	}
}
