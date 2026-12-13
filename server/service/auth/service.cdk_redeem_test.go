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
	"server/pkg/jwt"
	"server/pkg/memory"
	"server/repository/query"
)

func setupCdkRedeemDB(t *testing.T) *query.Query {
	t.Helper()
	dir := t.TempDir()
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "t.db")), &gorm.Config{NamingStrategy: schema.NamingStrategy{SingularTable: true}})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.SystemUser{}, &model.SystemCdk{}, &model.SystemCdkBatch{},
		&model.SystemTrafficPack{}, &model.SystemUserGroup{}, &model.SystemUserMembership{}, &model.SystemBill{}); err != nil {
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

func mkCdk(t *testing.T, db *query.Query, batch *model.SystemCdkBatch, secret string) {
	t.Helper()
	if err := db.SystemCdkBatch.Create(batch); err != nil {
		t.Fatal(err)
	}
	if err := db.SystemCdk.Create(&model.SystemCdk{BatchCode: batch.Code, Secret: secret, Status: model.CDK_STATUS_UNUSED}); err != nil {
		t.Fatal(err)
	}
}

// TestCdkRedeemTraffic 流量包卡密：兑换发包（GB 快照+有效期+来源 cdk），不动积分。
func TestCdkRedeemTraffic(t *testing.T) {
	db := setupCdkRedeemDB(t)
	if err := db.SystemUser.Create(&model.SystemUser{
		Base: model.Base{Code: "u1"}, Account: "u1", Admin: 2, Amount: decimal.NewFromInt(10),
	}); err != nil {
		t.Fatal(err)
	}
	mkCdk(t, db, &model.SystemCdkBatch{Base: model.Base{Code: "b1"}, Name: "流量包卡", Kind: model.CDK_KIND_TRAFFIC, PackGB: 50}, "SECRET-TRAFFIC")
	svc := &service{}
	before := time.Now().Unix()
	resp, err := svc.CdkRedeem(jwt.Claims{Code: "u1"}, CdkRedeemReq{Secret: "SECRET-TRAFFIC"})
	if err != nil {
		t.Fatal(err)
	}
	if resp.PackGB != 50 {
		t.Fatalf("响应应含 PackGB=50: %+v", resp)
	}
	packs, _ := db.SystemTrafficPack.Where(db.SystemTrafficPack.UserCode.Eq("u1")).Find()
	if len(packs) != 1 || packs[0].GB != 50 || packs[0].Source != model.TRAFFIC_PACK_SOURCE_CDK {
		t.Fatalf("流量包不符: %+v", packs)
	}
	if packs[0].ExpAt < before+29*86400 {
		t.Fatalf("有效期应约30天: %d", packs[0].ExpAt)
	}
	user, _ := db.SystemUser.Where(db.SystemUser.Code.Eq("u1")).First()
	if !user.Amount.Equal(decimal.NewFromInt(10)) {
		t.Fatalf("流量包卡不应动积分: %s", user.Amount.String())
	}
	// 重复兑换拒绝
	if _, err := svc.CdkRedeem(jwt.Claims{Code: "u1"}, CdkRedeemReq{Secret: "SECRET-TRAFFIC"}); err == nil {
		t.Fatal("已兑换卡密应拒绝")
	}
}

// TestCdkRedeemAmountAndGroup 积分卡与会员卡照旧。
func TestCdkRedeemAmountAndGroup(t *testing.T) {
	db := setupCdkRedeemDB(t)
	if err := db.SystemUser.Create(&model.SystemUser{
		Base: model.Base{Code: "u1"}, Account: "u1", Admin: 2, Amount: decimal.NewFromInt(0),
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.SystemUserGroup.Create(&model.SystemUserGroup{
		Base: model.Base{Code: "g1"}, Name: "专业版", TunnelLimit: 5, MonthTraffic: 100,
	}); err != nil {
		t.Fatal(err)
	}
	mkCdk(t, db, &model.SystemCdkBatch{Base: model.Base{Code: "b1"}, Name: "积分卡", Kind: model.CDK_KIND_AMOUNT, Amount: decimal.NewFromInt(88)}, "SECRET-AMOUNT")
	mkCdk(t, db, &model.SystemCdkBatch{Base: model.Base{Code: "b2"}, Name: "会员卡", Kind: model.CDK_KIND_GROUP, GroupCode: "g1", GroupDays: 30}, "SECRET-GROUP")
	svc := &service{}
	if _, err := svc.CdkRedeem(jwt.Claims{Code: "u1"}, CdkRedeemReq{Secret: "SECRET-AMOUNT"}); err != nil {
		t.Fatal(err)
	}
	user, _ := db.SystemUser.Where(db.SystemUser.Code.Eq("u1")).First()
	if !user.Amount.Equal(decimal.NewFromInt(88)) {
		t.Fatalf("积分卡应+88: %s", user.Amount.String())
	}
	resp, err := svc.CdkRedeem(jwt.Claims{Code: "u1"}, CdkRedeemReq{Secret: "SECRET-GROUP"})
	if err != nil {
		t.Fatal(err)
	}
	if resp.GroupName != "专业版" {
		t.Fatalf("会员卡应返回套餐名: %+v", resp)
	}
	user, _ = db.SystemUser.Where(db.SystemUser.Code.Eq("u1")).First()
	if user.GroupCode != "g1" || user.GroupExpAt == 0 {
		t.Fatalf("应授予会员: %+v", user)
	}
	snap, _ := db.SystemUserMembership.Where(db.SystemUserMembership.UserCode.Eq("u1")).First()
	if snap == nil || snap.Source != model.MEMBERSHIP_SOURCE_CDK {
		t.Fatalf("会员卡应写快照: %+v", snap)
	}
}
