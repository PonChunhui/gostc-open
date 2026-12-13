package service

import (
	"testing"

	"github.com/shopspring/decimal"
	"server/model"
	"server/pkg/jwt"
)

// TestBuyPlanPoints 积分买档位：扣积分+账单+权益快照；余额不足拒绝。
func TestBuyPlanPoints(t *testing.T) {
	db := setupPayDB(t)
	mkPayUser(t, db, "u1", 100, "")
	if err := db.SystemUserGroup.Create(&model.SystemUserGroup{
		Base: model.Base{Code: "g1"}, Name: "专业版", TunnelLimit: 5, MonthTraffic: 100, Limiter: 8,
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.SystemPlan.Create(&model.SystemPlan{
		Base: model.Base{Code: "tier1"}, Name: "专业版月卡", GroupCode: "g1",
		Price: decimal.NewFromInt(30), DurationDays: 30, Status: model.PLAN_STATUS_ON,
	}); err != nil {
		t.Fatal(err)
	}
	svc := &service{}
	if err := svc.BuyPlanPoints(jwt.Claims{Code: "u1"}, BuyPlanPointsReq{Code: "tier1"}); err != nil {
		t.Fatal(err)
	}
	user, _ := db.SystemUser.Where(db.SystemUser.Code.Eq("u1")).First()
	if !user.Amount.Equal(decimal.NewFromInt(70)) {
		t.Fatalf("应扣30积分, 余额 %s", user.Amount.String())
	}
	if user.GroupCode != "g1" || user.GroupExpAt == 0 {
		t.Fatalf("应授予会员: %+v", user)
	}
	snap, _ := db.SystemUserMembership.Where(db.SystemUserMembership.UserCode.Eq("u1")).First()
	if snap == nil || snap.TunnelLimit != 5 || snap.Source != model.MEMBERSHIP_SOURCE_POINTS {
		t.Fatalf("快照不符: %+v", snap)
	}
	bills, _ := db.SystemBill.Where(db.SystemBill.UserCode.Eq("u1"), db.SystemBill.Kind.Eq(model.BILL_KIND_CONSUME)).Find()
	if len(bills) != 1 || !bills[0].Amount.Equal(decimal.NewFromInt(-30)) || !bills[0].BalanceAfter.Equal(decimal.NewFromInt(70)) {
		t.Fatalf("账单不符: %+v", bills)
	}
	// 余额不足（70 < 30? 够；再买两次到不足）
	if err := svc.BuyPlanPoints(jwt.Claims{Code: "u1"}, BuyPlanPointsReq{Code: "tier1"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.BuyPlanPoints(jwt.Claims{Code: "u1"}, BuyPlanPointsReq{Code: "tier1"}); err != nil {
		t.Fatal(err)
	}
	// 余额 10 < 30 → 拒绝
	if err := svc.BuyPlanPoints(jwt.Claims{Code: "u1"}, BuyPlanPointsReq{Code: "tier1"}); err == nil {
		t.Fatal("积分不足应拒绝")
	}
	// 下架档位拒绝
	if _, err := db.SystemPlan.Where(db.SystemPlan.Code.Eq("tier1")).UpdateSimple(db.SystemPlan.Status.Value(model.PLAN_STATUS_OFF)); err != nil {
		t.Fatal(err)
	}
	if err := svc.BuyPlanPoints(jwt.Claims{Code: "u1"}, BuyPlanPointsReq{Code: "tier1"}); err == nil {
		t.Fatal("下架档位应拒绝")
	}
}
