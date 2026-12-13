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

func setupCdkBatchDB(t *testing.T) *query.Query {
	t.Helper()
	dir := t.TempDir()
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "t.db")), &gorm.Config{NamingStrategy: schema.NamingStrategy{SingularTable: true}})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.SystemCdkBatch{}, &model.SystemCdk{}, &model.SystemUserGroup{}); err != nil {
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

// TestBatchCreateKinds 卡密类型校验：group 需套餐、traffic 需 GB、amount 需积分；Kind 落库。
func TestBatchCreateKinds(t *testing.T) {
	db := setupCdkBatchDB(t)
	if err := db.SystemUserGroup.Create(&model.SystemUserGroup{Base: model.Base{Code: "g1"}, Name: "专业版"}); err != nil {
		t.Fatal(err)
	}
	svc := &service{}
	if err := svc.BatchCreate(BatchCreateReq{Name: "b", Kind: model.CDK_KIND_GROUP, Count: 1}); err == nil {
		t.Fatal("group 缺套餐应拒绝")
	}
	if err := svc.BatchCreate(BatchCreateReq{Name: "b", Kind: model.CDK_KIND_TRAFFIC, PackGB: 0, Count: 1}); err == nil {
		t.Fatal("traffic GB=0 应拒绝")
	}
	if err := svc.BatchCreate(BatchCreateReq{Name: "b", Kind: model.CDK_KIND_AMOUNT, Amount: decimal.Zero, Count: 1}); err == nil {
		t.Fatal("amount 积分=0 应拒绝")
	}
	if err := svc.BatchCreate(BatchCreateReq{Name: "流量卡", Kind: model.CDK_KIND_TRAFFIC, PackGB: 50, Count: 2}); err != nil {
		t.Fatal(err)
	}
	batch, _ := db.SystemCdkBatch.Where(db.SystemCdkBatch.Name.Eq("流量卡")).First()
	if batch.Kind != model.CDK_KIND_TRAFFIC || batch.PackGB != 50 {
		t.Fatalf("批次不符: %+v", batch)
	}
	cards, _ := db.SystemCdk.Where(db.SystemCdk.BatchCode.Eq(batch.Code)).Find()
	if len(cards) != 2 {
		t.Fatalf("应生成2张卡密: %d", len(cards))
	}
	// 兼容旧调用：无 Kind 按字段推导
	if err := svc.BatchCreate(BatchCreateReq{Name: "旧式积分卡", Amount: decimal.NewFromInt(10), Count: 1}); err != nil {
		t.Fatal(err)
	}
	legacy, _ := db.SystemCdkBatch.Where(db.SystemCdkBatch.Name.Eq("旧式积分卡")).First()
	if legacy.KindOr() != model.CDK_KIND_AMOUNT {
		t.Fatalf("旧式应推导为 amount: %+v", legacy)
	}
}

// TestBatchPageKindFilter 类型筛选命中显式 Kind 与存量推导（防条件静默丢弃回归）。
func TestBatchPageKindFilter(t *testing.T) {
	db := setupCdkBatchDB(t)
	svc := &service{}
	if err := svc.BatchCreate(BatchCreateReq{Name: "流量卡", Kind: model.CDK_KIND_TRAFFIC, PackGB: 50, Count: 1}); err != nil {
		t.Fatal(err)
	}
	if err := svc.BatchCreate(BatchCreateReq{Name: "积分卡", Kind: model.CDK_KIND_AMOUNT, Amount: decimal.NewFromInt(10), Count: 1}); err != nil {
		t.Fatal(err)
	}
	// 存量：无 Kind 有 GroupCode → 启动回填为 group（此处模拟回填 SQL）
	if err := db.SystemCdkBatch.Create(&model.SystemCdkBatch{Base: model.Base{Code: "legacy"}, Name: "存量会员卡", GroupCode: "g1", GroupDays: 30}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.SystemCdkBatch.Where(db.SystemCdkBatch.Kind.Eq(""), db.SystemCdkBatch.GroupCode.Neq("")).UpdateSimple(db.SystemCdkBatch.Kind.Value(model.CDK_KIND_GROUP)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.SystemCdkBatch.Where(db.SystemCdkBatch.Kind.Eq("")).UpdateSimple(db.SystemCdkBatch.Kind.Value(model.CDK_KIND_AMOUNT)); err != nil {
		t.Fatal(err)
	}
	list, total := svc.BatchPage(BatchPageReq{PageParam: bean.PageParam{Page: 1, Size: 10}, Kind: model.CDK_KIND_TRAFFIC})
	if total != 1 || len(list) != 1 || list[0].Name != "流量卡" {
		t.Fatalf("traffic 筛选应仅命中流量卡: total=%d list=%+v", total, list)
	}
	list, total = svc.BatchPage(BatchPageReq{PageParam: bean.PageParam{Page: 1, Size: 10}, Kind: model.CDK_KIND_GROUP})
	if total != 1 || list[0].Name != "存量会员卡" || list[0].Kind != model.CDK_KIND_GROUP {
		t.Fatalf("group 筛选应命中存量推导: total=%d list=%+v", total, list)
	}
	list, total = svc.BatchPage(BatchPageReq{PageParam: bean.PageParam{Page: 1, Size: 10}, Kind: model.CDK_KIND_AMOUNT})
	if total != 1 || list[0].Name != "积分卡" {
		t.Fatalf("amount 筛选应仅命中积分卡: total=%d list=%+v", total, list)
	}
}
