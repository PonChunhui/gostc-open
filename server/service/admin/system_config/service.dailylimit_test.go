package service

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"gorm.io/gorm/schema"
	"server/global"
	"server/model"
	"server/pkg/memory"
	"server/repository/cache"
	"server/repository/query"
	"server/service/common/dailylimit"
)

// setupDailyLimitAdminDB 临时 SQLite + 缓存：覆盖列表（用户/节点绑定/5类隧道）与解除推送所需表。
func setupDailyLimitAdminDB(t *testing.T) *query.Query {
	t.Helper()
	dir := t.TempDir()
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "t.db")), &gorm.Config{
		NamingStrategy: schema.NamingStrategy{SingularTable: true},
		Logger:         logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(
		&model.SystemConfig{},
		&model.SystemUser{}, &model.SystemUserGroup{}, &model.SystemUserMembership{}, &model.SystemUserQuota{}, &model.SystemTrafficPack{},
		&model.GostNode{}, &model.GostNodeBind{}, &model.GostClient{},
		&model.GostClientHost{}, &model.GostClientForward{}, &model.GostClientTunnel{}, &model.GostClientProxy{}, &model.GostClientP2P{},
	); err != nil {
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

// seedDailyLimitUsers 构造：u1 平台节点、u2 仅自建节点、admin；三人今日流量均超阈值。
func seedDailyLimitUsers(t *testing.T, db *query.Query) {
	t.Helper()
	today := time.Now().Format(time.DateOnly)
	_ = db.SystemUser.Create(&model.SystemUser{Base: model.Base{Code: "u1"}, Account: "user1"})
	_ = db.SystemUser.Create(&model.SystemUser{Base: model.Base{Code: "u2"}, Account: "user2"})
	_ = db.SystemUser.Create(&model.SystemUser{Base: model.Base{Code: "admin"}, Account: "root", Admin: model.SYSTEM_IS_ADMIN})
	_ = db.GostNode.Create(&model.GostNode{Base: model.Base{Code: "n1"}, Key: "k1"})
	_ = db.GostNode.Create(&model.GostNode{Base: model.Base{Code: "n2"}, Key: "k2"})
	_ = db.GostNodeBind.Create(&model.GostNodeBind{NodeCode: "n2", UserCode: "u2"})
	_ = db.GostClientHost.Create(&model.GostClientHost{Base: model.Base{Code: "h1"}, ClientCode: "c1", NodeCode: "n1", UserCode: "u1", Enable: 1, TargetIp: "1.1.1.1", TargetPort: "80"})
	_ = db.GostClientHost.Create(&model.GostClientHost{Base: model.Base{Code: "h2"}, ClientCode: "c2", NodeCode: "n2", UserCode: "u2", Enable: 1, TargetIp: "1.1.1.1", TargetPort: "80"})
	_ = db.GostClient.Create(&model.GostClient{Base: model.Base{Code: "c1"}, UserCode: "u1"})

	cache.SetSystemConfigGost(model.SystemConfigGost{DailyLimitEnable: "1", DailyLimitGB: 50, DailyLimitMbps: 2})
	cache.IncreaseObs(today, "h1", "c1", "n1", "u1", cache.TunnelObs{InputBytes: 60 * dailylimit.GiB})
	cache.IncreaseObs(today, "h2", "c2", "n2", "u2", cache.TunnelObs{InputBytes: 70 * dailylimit.GiB})
	cache.IncreaseObs(today, "h3", "c3", "n1", "admin", cache.TunnelObs{InputBytes: 90 * dailylimit.GiB})
}

func findDailyLimitUser(list []DailyLimitUserItem, userCode string) *DailyLimitUserItem {
	for i := range list {
		if list[i].UserCode == userCode {
			return &list[i]
		}
	}
	return nil
}

// TestDailyLimitList 列表口径：超阈值、排除管理员、按今日流量倒序，并标记限速中/自建豁免。
func TestDailyLimitList(t *testing.T) {
	db := setupDailyLimitAdminDB(t)
	seedDailyLimitUsers(t, db)
	svc := &service{}

	resp := svc.DailyLimitList(DailyLimitListReq{})
	if !resp.Enabled || resp.ThresholdGB != 50 || resp.RateMbps != 2 {
		t.Fatalf("策略摘要不符: %+v", resp)
	}
	if resp.Total != 2 || len(resp.List) != 2 {
		t.Fatalf("应只含 u1/u2 两人, got total=%d list=%+v", resp.Total, resp.List)
	}
	if resp.List[0].UserCode != "u2" || resp.List[1].UserCode != "u1" {
		t.Fatalf("应按今日流量倒序: %+v", resp.List)
	}
	u1 := findDailyLimitUser(resp.List, "u1")
	if u1 == nil || u1.Status != DAILY_LIMIT_USER_LIMITED || u1.LimitMbps != 2 || u1.ManagedTunnels != 1 {
		t.Fatalf("u1 应为限速中(2Mbps)、平台隧道 1 条: %+v", u1)
	}
	u2 := findDailyLimitUser(resp.List, "u2")
	if u2 == nil || u2.Status != DAILY_LIMIT_USER_EXEMPT || u2.ManagedTunnels != 0 {
		t.Fatalf("u2 仅自建节点应豁免: %+v", u2)
	}

	// 关键字过滤
	resp = svc.DailyLimitList(DailyLimitListReq{Keyword: "user1"})
	if resp.Total != 1 || resp.List[0].UserCode != "u1" {
		t.Fatalf("关键字过滤失败: %+v", resp.List)
	}
}

// TestDailyLimitRelease 解除/恢复当日限速：状态与当前速率随之变化，且不下发到管理员/不存在用户。
func TestDailyLimitRelease(t *testing.T) {
	db := setupDailyLimitAdminDB(t)
	seedDailyLimitUsers(t, db)
	svc := &service{}

	if err := svc.DailyLimitRelease(DailyLimitReleaseReq{UserCode: "u1", Action: "release"}); err != nil {
		t.Fatalf("解除应成功: %v", err)
	}
	item := findDailyLimitUser(svc.DailyLimitList(DailyLimitListReq{}).List, "u1")
	if item == nil || item.Status != DAILY_LIMIT_USER_RELEASED || item.LimitMbps != 0 {
		t.Fatalf("解除后应为已解除且恢复套餐速率(0=不限): %+v", item)
	}

	if err := svc.DailyLimitRelease(DailyLimitReleaseReq{UserCode: "u1", Action: "revoke"}); err != nil {
		t.Fatalf("恢复应成功: %v", err)
	}
	item = findDailyLimitUser(svc.DailyLimitList(DailyLimitListReq{}).List, "u1")
	if item == nil || item.Status != DAILY_LIMIT_USER_LIMITED {
		t.Fatalf("恢复后应重新限速: %+v", item)
	}

	if err := svc.DailyLimitRelease(DailyLimitReleaseReq{UserCode: "admin", Action: "release"}); err == nil {
		t.Fatal("管理员账号应拒绝")
	}
	if err := svc.DailyLimitRelease(DailyLimitReleaseReq{UserCode: "nobody", Action: "release"}); err == nil {
		t.Fatal("不存在用户应拒绝")
	}
}

// TestDailyLimitListDisabled 策略关闭时列表为空且不允许解除。
func TestDailyLimitListDisabled(t *testing.T) {
	db := setupDailyLimitAdminDB(t)
	seedDailyLimitUsers(t, db)
	cache.SetSystemConfigGost(model.SystemConfigGost{DailyLimitEnable: "2"})
	svc := &service{}

	resp := svc.DailyLimitList(DailyLimitListReq{})
	if resp.Enabled || resp.Total != 0 || len(resp.List) != 0 {
		t.Fatalf("策略关闭时列表应为空: %+v", resp)
	}
	if err := svc.DailyLimitRelease(DailyLimitReleaseReq{UserCode: "u1", Action: "release"}); err == nil {
		t.Fatal("策略关闭时应拒绝解除")
	}
}
