package service

import (
	"path/filepath"
	"strings"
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

// setupTunnelDB 临时 SQLite + 迁移隧道创建/续费所需模型（消费账单测试用）。
func setupTunnelDB(t *testing.T) *query.Query {
	t.Helper()
	dir := t.TempDir()
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "t.db")), &gorm.Config{NamingStrategy: schema.NamingStrategy{SingularTable: true}})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(
		&model.SystemUser{}, &model.SystemUserGroup{}, &model.SystemUserQuota{}, &model.SystemBill{},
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

func seedTunnelBase(t *testing.T, db *query.Query, chargingType int) {
	t.Helper()
	if err := db.SystemUser.Create(&model.SystemUser{
		Base: model.Base{Code: "u1"}, Account: "u1", Admin: 2, Amount: decimal.NewFromInt(100),
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.GostNode.Create(&model.GostNode{Base: model.Base{Code: "n1"}, Name: "节点1"}); err != nil {
		t.Fatal(err)
	}
	if err := db.GostNodeConfig.Create(&model.GostNodeConfig{
		Base: model.Base{Code: "cfg1"}, Name: "套餐1", NodeCode: "n1",
		ChargingType: chargingType, Cycle: 30, Amount: decimal.NewFromInt(10),
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.GostClient.Create(&model.GostClient{Base: model.Base{Code: "c1"}, Name: "客户端1", UserCode: "u1", Key: "k1"}); err != nil {
		t.Fatal(err)
	}
}

func consumeBills(t *testing.T, db *query.Query) []*model.SystemBill {
	t.Helper()
	bills, _ := db.SystemBill.Where(db.SystemBill.UserCode.Eq("u1"), db.SystemBill.Kind.Eq(model.BILL_KIND_CONSUME)).Find()
	return bills
}

// TestCreateTunnelWritesConsumeBill 创建隧道扣积分须写 consume 账单（周期计费）。
func TestCreateTunnelWritesConsumeBill(t *testing.T) {
	db := setupTunnelDB(t)
	seedTunnelBase(t, db, model.GOST_CONFIG_CHARGING_CUCLE_DAY)
	svc := &service{}
	err := svc.Create(jwt.Claims{Code: "u1"}, CreateReq{
		Name: "t1", TargetIp: "192.168.1.10", TargetPort: "8080",
		NodeCode: "n1", ClientCode: "c1", ConfigCode: "cfg1",
	})
	if err != nil {
		t.Fatal(err)
	}
	user, _ := db.SystemUser.Where(db.SystemUser.Code.Eq("u1")).First()
	if !user.Amount.Equal(decimal.NewFromInt(90)) {
		t.Fatalf("余额应为90, 实得 %s", user.Amount.String())
	}
	bills := consumeBills(t, db)
	if len(bills) != 1 {
		t.Fatalf("应写1条消费账单, 实得 %d", len(bills))
	}
	b := bills[0]
	if !b.Amount.Equal(decimal.NewFromInt(-10)) || !b.BalanceAfter.Equal(decimal.NewFromInt(90)) {
		t.Fatalf("账单金额不符: amount=%s after=%s", b.Amount.String(), b.BalanceAfter.String())
	}
	if !strings.Contains(b.Remark, "创建私有隧道") || !strings.Contains(b.Remark, "t1") {
		t.Fatalf("备注不符: %s", b.Remark)
	}
}

// TestCreateTunnelOnceNoDoubleDeduct 一次性计费只扣一次（回归：曾先本地减再写库减导致双扣）。
func TestCreateTunnelOnceNoDoubleDeduct(t *testing.T) {
	db := setupTunnelDB(t)
	seedTunnelBase(t, db, model.GOST_CONFIG_CHARGING_ONLY_ONCE)
	svc := &service{}
	err := svc.Create(jwt.Claims{Code: "u1"}, CreateReq{
		Name: "t2", TargetIp: "192.168.1.10", TargetPort: "8080",
		NodeCode: "n1", ClientCode: "c1", ConfigCode: "cfg1",
	})
	if err != nil {
		t.Fatal(err)
	}
	user, _ := db.SystemUser.Where(db.SystemUser.Code.Eq("u1")).First()
	if !user.Amount.Equal(decimal.NewFromInt(90)) {
		t.Fatalf("一次性计费应只扣10(100→90), 实得 %s", user.Amount.String())
	}
	bills := consumeBills(t, db)
	if len(bills) != 1 || !bills[0].BalanceAfter.Equal(decimal.NewFromInt(90)) {
		t.Fatalf("消费账单不符: %+v", bills)
	}
}

// TestRenewTunnelWritesConsumeBill 续费隧道扣积分须写 consume 账单。
func TestRenewTunnelWritesConsumeBill(t *testing.T) {
	db := setupTunnelDB(t)
	seedTunnelBase(t, db, model.GOST_CONFIG_CHARGING_CUCLE_DAY)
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
		t.Fatalf("余额应为90, 实得 %s", user.Amount.String())
	}
	bills := consumeBills(t, db)
	if len(bills) != 1 {
		t.Fatalf("应写1条消费账单, 实得 %d", len(bills))
	}
	b := bills[0]
	if !b.Amount.Equal(decimal.NewFromInt(-10)) || !b.BalanceAfter.Equal(decimal.NewFromInt(90)) {
		t.Fatalf("账单金额不符: amount=%s after=%s", b.Amount.String(), b.BalanceAfter.String())
	}
	if !strings.Contains(b.Remark, "续费私有隧道") {
		t.Fatalf("备注不符: %s", b.Remark)
	}
}
