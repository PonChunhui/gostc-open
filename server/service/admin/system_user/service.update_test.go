package service

import (
	"testing"

	"github.com/shopspring/decimal"
	"server/model"
)

// TestUpdateAmountWritesAdjustBill 管理员调整积分须写 adjust 账单留痕（差额可正可负）。
func TestUpdateAmountWritesAdjustBill(t *testing.T) {
	db := setupUserDB(t)
	svc := &service{}
	if err := db.SystemUser.Create(&model.SystemUser{
		Base: model.Base{Code: "u1"}, Account: "u1", Admin: 2, Amount: decimal.NewFromInt(100),
	}); err != nil {
		t.Fatal(err)
	}

	// 增加 100→150：差额 +50，变动后余额 150。
	if err := svc.Update(UpdateReq{Code: "u1", Account: "u1", Admin: 2, Amount: decimal.NewFromInt(150)}); err != nil {
		t.Fatal(err)
	}
	bills, _ := db.SystemBill.Where(db.SystemBill.UserCode.Eq("u1")).Find()
	if len(bills) != 1 {
		t.Fatalf("应写1条账单, 实得 %d", len(bills))
	}
	b := bills[0]
	if b.Kind != model.BILL_KIND_ADJUST || !b.Amount.Equal(decimal.NewFromInt(50)) || !b.BalanceAfter.Equal(decimal.NewFromInt(150)) {
		t.Fatalf("账单不符: kind=%s amount=%s balance=%s", b.Kind, b.Amount.String(), b.BalanceAfter.String())
	}

	// 减少 150→30：差额 -120，变动后余额 30。
	if err := svc.Update(UpdateReq{Code: "u1", Account: "u1", Admin: 2, Amount: decimal.NewFromInt(30)}); err != nil {
		t.Fatal(err)
	}
	bills, _ = db.SystemBill.Where(db.SystemBill.UserCode.Eq("u1")).Find()
	if len(bills) != 2 {
		t.Fatalf("应累计2条账单, 实得 %d", len(bills))
	}
	last := bills[len(bills)-1]
	if !last.Amount.Equal(decimal.NewFromInt(-120)) || !last.BalanceAfter.Equal(decimal.NewFromInt(30)) {
		t.Fatalf("减额账单不符: amount=%s balance=%s", last.Amount.String(), last.BalanceAfter.String())
	}
}

// TestUpdateAmountUnchangedNoBill 积分未变动不写账单。
func TestUpdateAmountUnchangedNoBill(t *testing.T) {
	db := setupUserDB(t)
	svc := &service{}
	if err := db.SystemUser.Create(&model.SystemUser{
		Base: model.Base{Code: "u1"}, Account: "u1", Admin: 2, Amount: decimal.NewFromInt(100),
	}); err != nil {
		t.Fatal(err)
	}
	if err := svc.Update(UpdateReq{Code: "u1", Account: "u1", Admin: 2, Amount: decimal.NewFromInt(100), Remark: "仅改备注"}); err != nil {
		t.Fatal(err)
	}
	bills, _ := db.SystemBill.Where(db.SystemBill.UserCode.Eq("u1")).Find()
	if len(bills) != 0 {
		t.Fatalf("积分未变不应写账单, 实得 %d", len(bills))
	}
}

func TestUpdateUserNotFound(t *testing.T) {
	setupUserDB(t)
	svc := &service{}
	if err := svc.Update(UpdateReq{Code: "ghost", Account: "ghost", Admin: 2, Amount: decimal.NewFromInt(1)}); err == nil {
		t.Fatal("用户不存在应报错")
	}
}