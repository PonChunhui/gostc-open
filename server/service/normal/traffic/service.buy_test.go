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

func setupTrafficDB(t *testing.T) *query.Query {
	t.Helper()
	dir := t.TempDir()
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "t.db")), &gorm.Config{NamingStrategy: schema.NamingStrategy{SingularTable: true}})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.SystemUser{}, &model.SystemBill{}, &model.SystemTrafficPack{}); err != nil {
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

// TestBuyTrafficPackPoints 积分买流量包：扣积分+账单+发包（默认档位）；不足/非法档位拒绝。
func TestBuyTrafficPackPoints(t *testing.T) {
	db := setupTrafficDB(t)
	if err := db.SystemUser.Create(&model.SystemUser{
		Base: model.Base{Code: "u1"}, Account: "u1", Admin: 2, Amount: decimal.NewFromInt(100),
	}); err != nil {
		t.Fatal(err)
	}
	svc := &service{}
	before := time.Now().Unix()
	if err := svc.BuyPoints(jwt.Claims{Code: "u1"}, BuyReq{ID: "pack-50gb"}); err != nil {
		t.Fatal(err)
	}
	user, _ := db.SystemUser.Where(db.SystemUser.Code.Eq("u1")).First()
	if !user.Amount.Equal(decimal.NewFromInt(80)) {
		t.Fatalf("50GB默认价20, 余额应80: %s", user.Amount.String())
	}
	packs, _ := db.SystemTrafficPack.Where(db.SystemTrafficPack.UserCode.Eq("u1")).Find()
	if len(packs) != 1 || packs[0].GB != 50 || packs[0].Source != model.TRAFFIC_PACK_SOURCE_POINTS {
		t.Fatalf("流量包不符: %+v", packs)
	}
	if packs[0].ExpAt < before+29*86400 {
		t.Fatalf("有效期应约30天: %d", packs[0].ExpAt)
	}
	bills, _ := db.SystemBill.Where(db.SystemBill.UserCode.Eq("u1"), db.SystemBill.Kind.Eq(model.BILL_KIND_CONSUME)).Find()
	if len(bills) != 1 || !bills[0].Amount.Equal(decimal.NewFromInt(-20)) {
		t.Fatalf("账单不符: %+v", bills)
	}
	// 余额不足（80 < 100GB价35? 够；买到不足）
	if err := svc.BuyPoints(jwt.Claims{Code: "u1"}, BuyReq{ID: "pack-100gb"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.BuyPoints(jwt.Claims{Code: "u1"}, BuyReq{ID: "pack-100gb"}); err != nil {
		t.Fatal(err)
	}
	// 余额 10 < 35 → 拒绝
	if err := svc.BuyPoints(jwt.Claims{Code: "u1"}, BuyReq{ID: "pack-100gb"}); err == nil {
		t.Fatal("积分不足应拒绝")
	}
	if err := svc.BuyPoints(jwt.Claims{Code: "u1"}, BuyReq{ID: "ghost"}); err == nil {
		t.Fatal("非法档位应拒绝")
	}
}
