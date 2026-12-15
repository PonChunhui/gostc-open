package engine

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
	"server/global"
	"server/model"
	"server/pkg/memory"
	"server/repository/cache"
	"server/repository/query"
	"server/service/common/dailylimit"
)

// setupDailyLimitDB 临时 SQLite（用户/节点/节点绑定）+ 独立缓存，用于全局限速判定测试。
func setupDailyLimitDB(t *testing.T) *query.Query {
	t.Helper()
	dir := t.TempDir()
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "t.db")), &gorm.Config{NamingStrategy: schema.NamingStrategy{SingularTable: true}})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.SystemUser{}, &model.GostNode{}, &model.GostNodeBind{}, &model.GostClient{}); err != nil {
		t.Fatal(err)
	}
	q := query.Use(db)
	query.SetDefault(db)
	global.Cache = memory.NewMemory(filepath.Join(dir, "cache.db"), time.Hour)
	global.Logger = zap.NewNop()
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return q
}

// enableDailyLimit 打开策略并按用户累计今日流量。
func enableDailyLimit(t *testing.T, userCode string, usedBytes int64, rateMbps int) {
	t.Helper()
	cache.SetSystemConfigGost(model.SystemConfigGost{
		DailyLimitEnable: "1",
		DailyLimitGB:     50,
		DailyLimitMbps:   rateMbps,
	})
	if usedBytes > 0 {
		cache.IncreaseObs(time.Now().Format(time.DateOnly), "t-"+userCode, "c-"+userCode, "n-"+userCode, userCode,
			cache.TunnelObs{InputBytes: usedBytes})
	}
}

// TestDailyLimitForManagedNode 平台托管节点超阈值：取更严格速率并给 tag 加后缀。
func TestDailyLimitForManagedNode(t *testing.T) {
	db := setupDailyLimitDB(t)
	enableDailyLimit(t, "u-managed", 50*dailylimit.GiB, 2)

	limiter, suffix := dailyLimitFor(db, "u-managed", "node-managed", 10)
	if limiter != 2 || suffix != "#d2" {
		t.Fatalf("超阈值应限速到 2Mbps 且带 tag 后缀, got limiter=%d suffix=%q", limiter, suffix)
	}
	// 套餐速率更严格：保持套餐速率，不产生 tag 变化（避免无意义重推）。
	limiter, suffix = dailyLimitFor(db, "u-managed", "node-managed", 1)
	if limiter != 1 || suffix != "" {
		t.Fatalf("套餐更严格时应保持不变, got limiter=%d suffix=%q", limiter, suffix)
	}
}

// TestDailyLimitForBelowThreshold 未达阈值：完全保持套餐限速。
func TestDailyLimitForBelowThreshold(t *testing.T) {
	db := setupDailyLimitDB(t)
	enableDailyLimit(t, "u-low", 49*dailylimit.GiB, 2)

	if limiter, suffix := dailyLimitFor(db, "u-low", "node-managed", 10); limiter != 10 || suffix != "" {
		t.Fatalf("未达阈值不应限速, got limiter=%d suffix=%q", limiter, suffix)
	}
}

// TestDailyLimitForSelfBuiltNodeExempt 自建节点（节点绑定给该用户）隧道豁免。
func TestDailyLimitForSelfBuiltNodeExempt(t *testing.T) {
	db := setupDailyLimitDB(t)
	_ = db.GostNode.Create(&model.GostNode{Base: model.Base{Code: "node-self"}, Key: "node-self-key"})
	_ = db.GostNodeBind.Create(&model.GostNodeBind{NodeCode: "node-self", UserCode: "u-self"})
	enableDailyLimit(t, "u-self", 50*dailylimit.GiB, 2)

	if limiter, suffix := dailyLimitFor(db, "u-self", "node-self", 10); limiter != 10 || suffix != "" {
		t.Fatalf("自建节点应豁免, got limiter=%d suffix=%q", limiter, suffix)
	}
}

// TestDailyLimitForAdminExempt 管理员账号豁免。
func TestDailyLimitForAdminExempt(t *testing.T) {
	db := setupDailyLimitDB(t)
	_ = db.SystemUser.Create(&model.SystemUser{Base: model.Base{Code: "u-admin"}, Admin: model.SYSTEM_IS_ADMIN})
	enableDailyLimit(t, "u-admin", 50*dailylimit.GiB, 2)

	if limiter, suffix := dailyLimitFor(db, "u-admin", "node-managed", 10); limiter != 10 || suffix != "" {
		t.Fatalf("管理员应豁免, got limiter=%d suffix=%q", limiter, suffix)
	}
}

// TestDailyLimitDisabledKeepsTag 策略关闭时 tag 与带宽完全不变（零行为差异）。
func TestDailyLimitDisabledKeepsTag(t *testing.T) {
	db := setupDailyLimitDB(t)
	cache.SetSystemConfigGost(model.SystemConfigGost{DailyLimitEnable: "2"})
	cache.IncreaseObs(time.Now().Format(time.DateOnly), "t-u-off", "c-u-off", "n-u-off", "u-off",
		cache.TunnelObs{InputBytes: 100 * dailylimit.GiB})

	if limiter, suffix := dailyLimitFor(db, "u-off", "node-managed", 10); limiter != 10 || suffix != "" {
		t.Fatalf("策略关闭应保持不变, got limiter=%d suffix=%q", limiter, suffix)
	}
}

// TestDailyLimitReleasedToday 管理员解除当日限速：按套餐速率下发且不带 tag 后缀；撤销后恢复限速。
func TestDailyLimitReleasedToday(t *testing.T) {
	db := setupDailyLimitDB(t)
	enableDailyLimit(t, "u-release", 50*dailylimit.GiB, 2)

	dailylimit.SetReleased("u-release", true)
	if limiter, suffix := dailyLimitFor(db, "u-release", "node-managed", 10); limiter != 10 || suffix != "" {
		t.Fatalf("已解除应恢复套餐速率, got limiter=%d suffix=%q", limiter, suffix)
	}

	dailylimit.SetReleased("u-release", false)
	if limiter, suffix := dailyLimitFor(db, "u-release", "node-managed", 10); limiter != 2 || suffix != "#d2" {
		t.Fatalf("撤销解除后应重新限速, got limiter=%d suffix=%q", limiter, suffix)
	}
}

// TestOnUserDailyTrafficSkipsReleased 已解除的用户不触发即时推送（也不占用当日去重标记）。
func TestOnUserDailyTrafficSkipsReleased(t *testing.T) {
	setupDailyLimitDB(t)
	enableDailyLimit(t, "u-release-push", 0, 2)

	dailylimit.SetReleased("u-release-push", true)
	OnUserDailyTraffic("u-release-push", 51*dailylimit.GiB)
	if !dailylimit.TryMarkPushed("u-release-push") {
		t.Fatal("已解除用户不应占用当日推送标记")
	}

	dailylimit.SetReleased("u-release-push", false)
	OnUserDailyTraffic("u-release-push", 51*dailylimit.GiB)
	if dailylimit.TryMarkPushed("u-release-push") {
		t.Fatal("撤销解除后应触发即时推送（占用标记）")
	}
}

// TestBuildTunnelConfigAppliesDailyLimit 构造层：命中策略时 STCP/SUDP 带宽与 UpdateTag 同步变化。
func TestBuildTunnelConfigAppliesDailyLimit(t *testing.T) {
	db := setupDailyLimitDB(t)
	setupExportCfg(t)
	enableDailyLimit(t, "u-build", 50*dailylimit.GiB, 2)

	tunnel := model.GostClientTunnel{
		TargetIp:   "127.0.0.1",
		TargetPort: "8080",
		VKey:       "vkey",
		UserCode:   "u-build",
		NodeCode:   "node-code",
		Node:       exportTestNode(),
		GostClientConfig: model.GostClientConfig{
			Limiter: 10,
		},
	}
	tunnel.Code = "tunnel-build"
	data := buildTunnelConfig(db, tunnel, model.GostAuth{User: "u", Password: "p"})

	if got := data.STCP.Transport.BandwidthLimit; got != "256KB" {
		t.Fatalf("STCP 带宽 = %q, want 256KB（2Mbps*128）", got)
	}
	if got := data.SUDP.Transport.BandwidthLimit; got != "256KB" {
		t.Fatalf("SUDP 带宽 = %q, want 256KB", got)
	}
	if !strings.HasSuffix(data.UpdateTag, "#d2") {
		t.Fatalf("UpdateTag 应带限速后缀, got %q", data.UpdateTag)
	}
}

// TestOnUserDailyTrafficNoClient 即时触发：无在线客户端时不 panic、不误标管理员。
func TestOnUserDailyTrafficNoClient(t *testing.T) {
	setupDailyLimitDB(t)
	enableDailyLimit(t, "u-trigger", 0, 2)

	OnUserDailyTraffic("u-trigger", 51*dailylimit.GiB)
	OnUserDailyTraffic("", 51*dailylimit.GiB)
	OnUserDailyTraffic("u-trigger", dailylimit.GiB) // 未达阈值：无动作
}
