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
	"server/repository/cache"
	"server/repository/query"
)

// setupTunnelDB 临时 SQLite + 迁移订阅制创建/续费所需模型。
func setupTunnelDB(t *testing.T) *query.Query {
	t.Helper()
	dir := t.TempDir()
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "t.db")), &gorm.Config{NamingStrategy: schema.NamingStrategy{SingularTable: true}})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(
		&model.SystemUser{}, &model.SystemUserGroup{}, &model.SystemUserQuota{}, &model.SystemUserMembership{}, &model.SystemBill{},
		&model.GostNode{}, &model.GostNodeConfig{}, &model.GostNodeBind{}, &model.GostClient{},
		&model.GostClientTunnel{}, &model.GostAuth{}, &model.GostObs{},
	); err != nil {
		t.Fatal(err)
	}
	q := query.Use(db)
	query.SetDefault(db)
	global.Cache = memory.NewMemory(filepath.Join(dir, "cache.db"), time.Hour)
	global.Logger = zap.NewNop()
	cache.SetSystemConfigGost(model.SystemConfigGost{FuncTunnel: "1"})
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return q
}

func seedTunnelBase(t *testing.T, db *query.Query, withGroup bool) {
	t.Helper()
	user := &model.SystemUser{
		Base: model.Base{Code: "u1"}, Account: "u1", Admin: 2, Amount: decimal.NewFromInt(100),
	}
	if withGroup {
		user.GroupCode = "g1"
		user.GroupExpAt = time.Now().Add(30 * 24 * time.Hour).Unix()
		if err := db.SystemUserGroup.Create(&model.SystemUserGroup{
			Base: model.Base{Code: "g1"}, Name: "专业版", TunnelLimit: 5, MonthTraffic: 100, Limiter: 8, RLimiter: 20,
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.SystemUser.Create(user); err != nil {
		t.Fatal(err)
	}
	if err := db.GostNode.Create(&model.GostNode{Base: model.Base{Code: "n1"}, Name: "节点1"}); err != nil {
		t.Fatal(err)
	}
	if err := db.GostClient.Create(&model.GostClient{Base: model.Base{Code: "c1"}, Name: "客户端1", UserCode: "u1", Key: "k1"}); err != nil {
		t.Fatal(err)
	}
}

// TestCreateTunnelSubscription 订阅制：会员配额内创建隧道不扣积分，限速/到期来自会员。
func TestCreateTunnelSubscription(t *testing.T) {
	db := setupTunnelDB(t)
	seedTunnelBase(t, db, true)
	svc := &service{}
	err := svc.Create(jwt.Claims{Code: "u1"}, CreateReq{
		Name: "t1", TargetIp: "192.168.1.10", TargetPort: "8080",
		NodeCode: "n1", ClientCode: "c1",
	})
	if err != nil {
		t.Fatal(err)
	}
	user, _ := db.SystemUser.Where(db.SystemUser.Code.Eq("u1")).First()
	if !user.Amount.Equal(decimal.NewFromInt(100)) {
		t.Fatalf("订阅制创建不应扣积分, 余额 %s", user.Amount.String())
	}
	tunnel, _ := db.GostClientTunnel.Where(db.GostClientTunnel.Name.Eq("t1")).First()
	if tunnel == nil {
		t.Fatal("隧道应创建成功")
	}
	if !tunnel.Amount.IsZero() || tunnel.Cycle != 0 || tunnel.ChargingType != model.GOST_CONFIG_CHARGING_CUCLE_DAY {
		t.Fatalf("应为零价订阅隧道: %+v", tunnel.GostClientConfig)
	}
	if tunnel.ExpAt != user.GroupExpAt {
		t.Fatalf("到期应对齐会员: %d != %d", tunnel.ExpAt, user.GroupExpAt)
	}
	if tunnel.Limiter != 8 || tunnel.RLimiter != 20 {
		t.Fatalf("限速应来自会员: %+v", tunnel.GostClientConfig)
	}
	bills, _ := db.SystemBill.Where(db.SystemBill.UserCode.Eq("u1"), db.SystemBill.Kind.Eq(model.BILL_KIND_CONSUME)).Find()
	if len(bills) != 0 {
		t.Fatalf("订阅制创建不应写消费账单, 实得 %d", len(bills))
	}
}

// TestCreateTunnelNoGroupFree 无会员=免费不限（沿用现状语义）。
func TestCreateTunnelNoGroupFree(t *testing.T) {
	db := setupTunnelDB(t)
	seedTunnelBase(t, db, false)
	svc := &service{}
	err := svc.Create(jwt.Claims{Code: "u1"}, CreateReq{
		Name: "t2", TargetIp: "192.168.1.10", TargetPort: "8080",
		NodeCode: "n1", ClientCode: "c1",
	})
	if err != nil {
		t.Fatal(err)
	}
	tunnel, _ := db.GostClientTunnel.Where(db.GostClientTunnel.Name.Eq("t2")).First()
	if tunnel.ChargingType != model.GOST_CONFIG_CHARGING_FREE {
		t.Fatalf("无会员应免费: %+v", tunnel.GostClientConfig)
	}
	user, _ := db.SystemUser.Where(db.SystemUser.Code.Eq("u1")).First()
	if !user.Amount.Equal(decimal.NewFromInt(100)) {
		t.Fatalf("不应扣积分: %s", user.Amount.String())
	}
}

// TestRenewSubscriptionTunnelRejected 零价订阅隧道禁止单独续费。
func TestRenewSubscriptionTunnelRejected(t *testing.T) {
	db := setupTunnelDB(t)
	seedTunnelBase(t, db, true)
	if err := db.GostClientTunnel.Create(&model.GostClientTunnel{
		Base: model.Base{Code: "t1"}, Name: "t1", UserCode: "u1", ClientCode: "c1", NodeCode: "n1",
		Status: model.STATUS_NORMAL,
		GostClientConfig: model.GostClientConfig{
			ChargingType: model.GOST_CONFIG_CHARGING_CUCLE_DAY, Cycle: 0,
			Amount: decimal.Zero, ExpAt: time.Now().Add(24 * time.Hour).Unix(),
		},
	}); err != nil {
		t.Fatal(err)
	}
	svc := &service{}
	err := svc.Renew(jwt.Claims{Code: "u1"}, RenewReq{Code: "t1"})
	if err == nil {
		t.Fatal("订阅隧道应拒绝单独续费")
	}
}

// TestRenewLegacyTunnelStillCharges 存量计费隧道祖父条款：续费仍按快照扣积分+账单。
func TestRenewLegacyTunnelStillCharges(t *testing.T) {
	db := setupTunnelDB(t)
	seedTunnelBase(t, db, false)
	if err := db.GostClientTunnel.Create(&model.GostClientTunnel{
		Base: model.Base{Code: "t1"}, Name: "t1", UserCode: "u1", ClientCode: "c1", NodeCode: "n1",
		Status: model.STATUS_NORMAL,
		GostClientConfig: model.GostClientConfig{
			ChargingType: model.GOST_CONFIG_CHARGING_CUCLE_DAY, Cycle: 30,
			Amount: decimal.NewFromInt(10), ExpAt: time.Now().Add(24 * time.Hour).Unix(),
		},
	}); err != nil {
		t.Fatal(err)
	}
	svc := &service{}
	if err := svc.Renew(jwt.Claims{Code: "u1"}, RenewReq{Code: "t1"}); err != nil {
		t.Fatal(err)
	}
	user, _ := db.SystemUser.Where(db.SystemUser.Code.Eq("u1")).First()
	if !user.Amount.Equal(decimal.NewFromInt(90)) {
		t.Fatalf("存量续费应扣10, 余额 %s", user.Amount.String())
	}
	bills, _ := db.SystemBill.Where(db.SystemBill.UserCode.Eq("u1"), db.SystemBill.Kind.Eq(model.BILL_KIND_CONSUME)).Find()
	if len(bills) != 1 || !bills[0].Amount.Equal(decimal.NewFromInt(-10)) {
		t.Fatalf("存量续费应写消费账单: %+v", bills)
	}
}
