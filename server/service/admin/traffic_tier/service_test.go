package service

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
	"server/global"
	"server/model"
	"server/pkg/bean"
	"server/pkg/memory"
	"server/repository/query"
)

func setupTierDB(t *testing.T) *query.Query {
	t.Helper()
	dir := t.TempDir()
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "t.db")), &gorm.Config{NamingStrategy: schema.NamingStrategy{SingularTable: true}})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.SystemTrafficTier{}); err != nil {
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

// TestTierCRUD 档位增删改查与校验。
func TestTierCRUD(t *testing.T) {
	db := setupTierDB(t)
	svc := &service{}
	if err := svc.Create(CreateReq{GB: 0, Price: "5"}); err == nil {
		t.Fatal("GB=0 应拒绝")
	}
	if err := svc.Create(CreateReq{GB: 10, Price: "5.123"}); err == nil {
		t.Fatal("超两位小数应拒绝")
	}
	if err := svc.Create(CreateReq{GB: 10, Price: "0"}); err == nil {
		t.Fatal("零价应拒绝")
	}
	if err := svc.Create(CreateReq{GB: 20, Price: "8", IndexValue: 5, Remark: "测试"}); err != nil {
		t.Fatal(err)
	}
	resp := svc.Page(PageReq{PageParam: bean.PageParam{Page: 1, Size: 10}})
	if resp.Total != 1 || resp.List[0].GB != 20 || resp.List[0].Price != "8" || resp.ValidDays != 30 {
		t.Fatalf("分页不符: %+v", resp)
	}
	code := resp.List[0].Code
	if err := svc.Update(UpdateReq{Code: code, GB: 30, Price: "12", Status: model.TRAFFIC_TIER_STATUS_OFF}); err != nil {
		t.Fatal(err)
	}
	tier, _ := db.SystemTrafficTier.Where(db.SystemTrafficTier.Code.Eq(code)).First()
	if tier.GB != 30 || tier.Status != model.TRAFFIC_TIER_STATUS_OFF || !tier.Price.Equal(decimal.NewFromInt(12)) {
		t.Fatalf("更新不符: %+v", tier)
	}
	if err := svc.Delete(DeleteReq{Code: code}); err != nil {
		t.Fatal(err)
	}
	total, _ := db.SystemTrafficTier.Count()
	if total != 0 {
		t.Fatalf("删除后应为0: %d", total)
	}
}
