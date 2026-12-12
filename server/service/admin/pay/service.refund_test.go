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
	"server/pkg/memory"
	"server/repository/query"
	paycommon "server/service/common/pay"
)

// fakeProvider 退款测试用渠道桩。
type fakeProvider struct {
	refundErr   error
	gotAmount   decimal.Decimal
	queryStatus int // QueryOrder 返回状态（一致性恢复用）
}

func (f *fakeProvider) Name() string    { return "fake-refund" }
func (f *fakeProvider) Available() bool { return true }
func (f *fakeProvider) CreateOrder(*model.SystemOrder) (paycommon.CreateResult, error) {
	return paycommon.CreateResult{}, nil
}
func (f *fakeProvider) VerifyNotify(map[string]string) paycommon.NotifyResult {
	return paycommon.NotifyResult{}
}
func (f *fakeProvider) QueryOrder(*model.SystemOrder) (int, string, error) {
	return f.queryStatus, "", nil
}
func (f *fakeProvider) Refund(_ *model.SystemOrder, a decimal.Decimal, _ string) error {
	f.gotAmount = a
	return f.refundErr
}

func setupRefundDB(t *testing.T) *query.Query {
	t.Helper()
	dir := t.TempDir()
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "t.db")), &gorm.Config{NamingStrategy: schema.NamingStrategy{SingularTable: true}})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.SystemUser{}, &model.SystemOrder{}, &model.SystemBill{}); err != nil {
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

func seedPaidOrder(t *testing.T, db *query.Query, kind string, amount int64) {
	t.Helper()
	if err := db.SystemUser.Create(&model.SystemUser{
		Base: model.Base{Code: "u1"}, Account: "u1", Admin: 2, Amount: decimal.NewFromInt(100),
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.SystemOrder.Create(&model.SystemOrder{
		Base: model.Base{Code: "o1"}, UserCode: "u1", Kind: kind,
		Amount: decimal.NewFromInt(amount), Provider: "fake-refund", Status: model.ORDER_STATUS_PAID,
		GatewayOrderNo: "WX123",
	}); err != nil {
		t.Fatal(err)
	}
}

// TestRefundFull 全额退款：网关成功后余额扣减+refund账单+订单置已退款。
func TestRefundFull(t *testing.T) {
	db := setupRefundDB(t)
	seedPaidOrder(t, db, model.ORDER_KIND_RECHARGE, 10)
	fake := &fakeProvider{}
	paycommon.Register(fake)
	svc := &service{}
	if err := svc.Refund(RefundReq{Code: "o1", Reason: "用户申请"}); err != nil {
		t.Fatal(err)
	}
	if !fake.gotAmount.Equal(decimal.NewFromInt(10)) {
		t.Fatalf("网关退款金额不符: %s", fake.gotAmount.String())
	}
	user, _ := db.SystemUser.Where(db.SystemUser.Code.Eq("u1")).First()
	if !user.Amount.Equal(decimal.NewFromInt(90)) {
		t.Fatalf("余额应为90, 实得 %s", user.Amount.String())
	}
	order, _ := db.SystemOrder.Where(db.SystemOrder.Code.Eq("o1")).First()
	if order.Status != model.ORDER_STATUS_REFUNDED {
		t.Fatalf("订单应置已退款: %+v", order)
	}
	bills, _ := db.SystemBill.Where(db.SystemBill.UserCode.Eq("u1"), db.SystemBill.Kind.Eq(model.BILL_KIND_REFUND)).Find()
	if len(bills) != 1 || !bills[0].Amount.Equal(decimal.NewFromInt(-10)) || !bills[0].BalanceAfter.Equal(decimal.NewFromInt(90)) {
		t.Fatalf("退款账单不符: %+v", bills)
	}
	// 二次退款拒绝
	if err := svc.Refund(RefundReq{Code: "o1"}); err == nil {
		t.Fatal("已退款订单不应可再退")
	}
}

// TestRefundPartial 部分退款。
func TestRefundPartial(t *testing.T) {
	db := setupRefundDB(t)
	seedPaidOrder(t, db, model.ORDER_KIND_RECHARGE, 10)
	paycommon.Register(&fakeProvider{})
	svc := &service{}
	if err := svc.Refund(RefundReq{Code: "o1", Amount: "3.50"}); err != nil {
		t.Fatal(err)
	}
	user, _ := db.SystemUser.Where(db.SystemUser.Code.Eq("u1")).First()
	if !user.Amount.Equal(decimal.RequireFromString("96.50")) {
		t.Fatalf("余额应为96.50, 实得 %s", user.Amount.String())
	}
}

// TestRefundGatewayFail 网关退款失败且查单未退款：本地不做任何变更。
func TestRefundGatewayFail(t *testing.T) {
	db := setupRefundDB(t)
	seedPaidOrder(t, db, model.ORDER_KIND_RECHARGE, 10)
	paycommon.Register(&fakeProvider{refundErr: errFake})
	svc := &service{}
	if err := svc.Refund(RefundReq{Code: "o1"}); err == nil {
		t.Fatal("网关失败应报错")
	}
	user, _ := db.SystemUser.Where(db.SystemUser.Code.Eq("u1")).First()
	if !user.Amount.Equal(decimal.NewFromInt(100)) {
		t.Fatalf("余额不应变更: %s", user.Amount.String())
	}
	order, _ := db.SystemOrder.Where(db.SystemOrder.Code.Eq("o1")).First()
	if order.Status != model.ORDER_STATUS_PAID {
		t.Fatalf("订单状态不应变更: %+v", order)
	}
}

// TestRefundRecoveryFromGatewayState 一致性恢复：退款响应报错但网关实际已退款
// （查单=REFUNDED）→ 按查单结果完成本地记账（置已退款+扣余额+账单）。
func TestRefundRecoveryFromGatewayState(t *testing.T) {
	db := setupRefundDB(t)
	seedPaidOrder(t, db, model.ORDER_KIND_RECHARGE, 10)
	paycommon.Register(&fakeProvider{refundErr: errFake, queryStatus: model.ORDER_STATUS_REFUNDED})
	svc := &service{}
	if err := svc.Refund(RefundReq{Code: "o1"}); err != nil {
		t.Fatalf("网关已退款应恢复成功: %v", err)
	}
	order, _ := db.SystemOrder.Where(db.SystemOrder.Code.Eq("o1")).First()
	if order.Status != model.ORDER_STATUS_REFUNDED {
		t.Fatalf("订单应置已退款: %+v", order)
	}
	user, _ := db.SystemUser.Where(db.SystemUser.Code.Eq("u1")).First()
	if !user.Amount.Equal(decimal.NewFromInt(90)) {
		t.Fatalf("余额应扣减: %s", user.Amount.String())
	}
	bills, _ := db.SystemBill.Where(db.SystemBill.Kind.Eq(model.BILL_KIND_REFUND)).Find()
	if len(bills) != 1 {
		t.Fatalf("应写退款账单: %d", len(bills))
	}
}

// TestRefundGuards 套餐订单/超额/非法金额拒绝。
func TestRefundGuards(t *testing.T) {
	db := setupRefundDB(t)
	seedPaidOrder(t, db, model.ORDER_KIND_GROUP, 10)
	paycommon.Register(&fakeProvider{})
	svc := &service{}
	if err := svc.Refund(RefundReq{Code: "o1"}); err == nil {
		t.Fatal("套餐订单应拒绝自动退款")
	}
	if err := svc.Refund(RefundReq{Code: "o1", Amount: "999"}); err == nil {
		t.Fatal("超额应拒绝")
	}
	if err := svc.Refund(RefundReq{Code: "o1", Amount: "1.234"}); err == nil {
		t.Fatal("超两位小数应拒绝")
	}
}

var errFake = &fakeErr{}

type fakeErr struct{}

func (*fakeErr) Error() string { return "网关退款失败" }
