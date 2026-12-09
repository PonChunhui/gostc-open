package service

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
	"server/global"
	"server/model"
	"server/pkg/memory"
	"server/repository/query"
	"server/service/common/user_group"
)

// setupUserDB 临时 SQLite + 迁移用户/组/配额/账单/绑定/客户端资源，设置 query 默认库与缓存（system_user 服务测试共用）。
func setupUserDB(t *testing.T) *query.Query {
	t.Helper()
	dir := t.TempDir()
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "t.db")), &gorm.Config{NamingStrategy: schema.NamingStrategy{SingularTable: true}})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.SystemUser{}, &model.SystemUserGroup{}, &model.SystemUserQuota{}, &model.SystemBill{},
		&model.SystemUserEmail{}, &model.SystemUserPhone{}, &model.GostClient{},
		&model.GostClientHost{}, &model.GostClientForward{}, &model.GostClientTunnel{}, &model.GostClientProxy{}, &model.GostClientP2P{}); err != nil {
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

func mkUserQ(t *testing.T, db *query.Query, code, groupCode string) {
	t.Helper()
	if err := db.SystemUser.Create(&model.SystemUser{Base: model.Base{Code: code}, Account: code, Admin: 2, GroupCode: groupCode}); err != nil {
		t.Fatal(err)
	}
}

func TestQuotaSaveValidation(t *testing.T) {
	db := setupUserDB(t)
	svc := &service{}
	mkUserQ(t, db, "u1", "")

	if err := svc.QuotaSave(QuotaSaveReq{Code: "nope", TunnelLimit: -1, MonthTraffic: -1}); err == nil {
		t.Fatal("用户不存在应报错")
	}
	if err := svc.QuotaSave(QuotaSaveReq{Code: "u1", TunnelLimit: -2, MonthTraffic: -1}); err == nil {
		t.Fatal("数值小于-1应报错")
	}
}

// TestQuotaSaveUpsertAndZero 新建与更新均须把 0(无限制) 正确落库（GORM 零值缺陷回归）。
func TestQuotaSaveUpsertAndZero(t *testing.T) {
	db := setupUserDB(t)
	svc := &service{}
	mkUserQ(t, db, "u1", "")

	if err := svc.QuotaSave(QuotaSaveReq{Code: "u1", TunnelLimit: 2, MonthTraffic: 0}); err != nil {
		t.Fatalf("新建失败: %v", err)
	}
	q, _ := db.SystemUserQuota.Where(db.SystemUserQuota.UserCode.Eq("u1")).First()
	if q == nil || q.TunnelLimit != 2 || q.MonthTraffic != 0 {
		t.Fatalf("新建应持久化 隧道2/流量0: %+v", q)
	}
	// 更新为 0/0，UpdateSimple 须写零值。
	if err := svc.QuotaSave(QuotaSaveReq{Code: "u1", TunnelLimit: 0, MonthTraffic: 0}); err != nil {
		t.Fatalf("更新失败: %v", err)
	}
	q, _ = db.SystemUserQuota.Where(db.SystemUserQuota.UserCode.Eq("u1")).First()
	if q == nil || q.TunnelLimit != 0 || q.MonthTraffic != 0 {
		t.Fatalf("更新应持久化 隧道0/流量0: %+v", q)
	}
}

// TestQuotaSaveAllInheritDeletes 全部继承/空时删除配额行，恢复纯组行为。
func TestQuotaSaveAllInheritDeletes(t *testing.T) {
	db := setupUserDB(t)
	svc := &service{}
	mkUserQ(t, db, "u1", "")
	if err := svc.QuotaSave(QuotaSaveReq{Code: "u1", TunnelLimit: 3, MonthTraffic: -1}); err != nil {
		t.Fatal(err)
	}
	if err := svc.QuotaSave(QuotaSaveReq{Code: "u1", TunnelLimit: -1, MonthTraffic: -1}); err != nil {
		t.Fatal(err)
	}
	q, _ := db.SystemUserQuota.Where(db.SystemUserQuota.UserCode.Eq("u1")).First()
	if q != nil {
		t.Fatalf("全继承应删除配额行: %+v", q)
	}
}

func TestQuotaSaveNormalizesCodes(t *testing.T) {
	db := setupUserDB(t)
	svc := &service{}
	mkUserQ(t, db, "u1", "")
	if err := svc.QuotaSave(QuotaSaveReq{Code: "u1", TunnelLimit: -1, MonthTraffic: -1, NodeCodes: " n1 , n2 ,, ", ConfigCodes: "*"}); err != nil {
		t.Fatal(err)
	}
	q, _ := db.SystemUserQuota.Where(db.SystemUserQuota.UserCode.Eq("u1")).First()
	if q.NodeCodes != "n1,n2" || q.ConfigCodes != "*" {
		t.Fatalf("白名单规范化不符: node=%q config=%q", q.NodeCodes, q.ConfigCodes)
	}
}

// TestQuotaSaveInvalidatesCache 保存覆盖后失效限额缓存，FRP 钩子读到合并值。
func TestQuotaSaveInvalidatesCache(t *testing.T) {
	db := setupUserDB(t)
	svc := &service{}
	if err := db.SystemUserGroup.Create(&model.SystemUserGroup{Base: model.Base{Code: "g1"}, Name: "g1", TunnelLimit: 5, MonthTraffic: 10}); err != nil {
		t.Fatal(err)
	}
	mkUserQ(t, db, "u1", "g1")
	if l := user_group.LimitsCached("u1"); l.TunnelLimit != 5 {
		t.Fatalf("应先缓存组基线5: %+v", l)
	}
	if err := svc.QuotaSave(QuotaSaveReq{Code: "u1", TunnelLimit: 2, MonthTraffic: -1}); err != nil {
		t.Fatal(err)
	}
	if l := user_group.LimitsCached("u1"); l.TunnelLimit != 2 || l.MonthTraffic != 10 {
		t.Fatalf("保存后应读合并覆盖 隧道2/流量继承10: %+v", l)
	}
}

func TestQuotaQueryDefaults(t *testing.T) {
	db := setupUserDB(t)
	svc := &service{}
	if err := db.SystemUserGroup.Create(&model.SystemUserGroup{Base: model.Base{Code: "g1"}, Name: "黄金", TunnelLimit: 5, MonthTraffic: 10}); err != nil {
		t.Fatal(err)
	}
	mkUserQ(t, db, "u1", "g1")
	resp, err := svc.QuotaQuery(QuotaQueryReq{Code: "u1"})
	if err != nil {
		t.Fatal(err)
	}
	if resp.TunnelLimit != model.QUOTA_INHERIT || resp.MonthTraffic != model.QUOTA_INHERIT {
		t.Fatalf("无配额行应返默认-1: %+v", resp)
	}
	if resp.GroupName != "黄金" || resp.GroupTunnelLimit != 5 || resp.EffectiveTunnelLimit != 5 {
		t.Fatalf("组基线/生效值不符: %+v", resp)
	}
}
