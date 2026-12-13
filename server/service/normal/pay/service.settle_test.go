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
)

// setupPayDB 临时 SQLite + 迁移支付相关模型，设置 query 默认库与缓存（pay 服务测试共用）。
func setupPayDB(t *testing.T) *query.Query {
	t.Helper()
	dir := t.TempDir()
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "t.db")), &gorm.Config{NamingStrategy: schema.NamingStrategy{SingularTable: true}})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.SystemUser{}, &model.SystemUserGroup{}, &model.SystemUserMembership{}, &model.SystemOrder{}, &model.SystemBill{}, &model.SystemPlan{}, &model.SystemTrafficPack{}); err != nil {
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

func mkPayUser(t *testing.T, db *query.Query, code string, amount int64, groupCode string) {
	t.Helper()
	if err := db.SystemUser.Create(&model.SystemUser{
		Base: model.Base{Code: code}, Account: code, Admin: 2,
		Amount: decimal.NewFromInt(amount), GroupCode: groupCode,
	}); err != nil {
		t.Fatal(err)
	}
}

func mkOrder(t *testing.T, db *query.Query, code, userCode, kind string, amount int64, status int, expAt int64) *model.SystemOrder {
	t.Helper()
	order := &model.SystemOrder{
		Base: model.Base{Code: code}, UserCode: userCode, Kind: kind,
		Amount: decimal.NewFromInt(amount), Provider: "sandbox", Status: status, ExpAt: expAt,
	}
	if err := db.SystemOrder.Create(order); err != nil {
		t.Fatal(err)
	}
	return order
}

// TestSettleRechargeCreditAndIdempotent 充值入账+账单，重复结算幂等不重复入账。
func TestSettleRechargeCreditAndIdempotent(t *testing.T) {
	db := setupPayDB(t)
	mkPayUser(t, db, "u1", 0, "")
	mkOrder(t, db, "o1", "u1", model.ORDER_KIND_RECHARGE, 10, model.ORDER_STATUS_PENDING, time.Now().Add(time.Hour).Unix())

	if err := SettleOrder("o1", "trade-1", decimal.NewFromInt(10)); err != nil {
		t.Fatal(err)
	}
	user, _ := db.SystemUser.Where(db.SystemUser.Code.Eq("u1")).First()
	if !user.Amount.Equal(decimal.NewFromInt(10)) {
		t.Fatalf("余额应为10, 实得 %s", user.Amount.String())
	}
	bills, _ := db.SystemBill.Where(db.SystemBill.UserCode.Eq("u1")).Find()
	if len(bills) != 1 {
		t.Fatalf("应写1条账单, 实得 %d", len(bills))
	}
	b := bills[0]
	if b.Kind != model.BILL_KIND_RECHARGE || !b.Amount.Equal(decimal.NewFromInt(10)) || !b.BalanceAfter.Equal(decimal.NewFromInt(10)) || b.OrderCode != "o1" {
		t.Fatalf("账单不符: %+v", b)
	}

	// 重复回调：幂等，不重复入账/记账。
	if err := SettleOrder("o1", "trade-1", decimal.NewFromInt(10)); err != nil {
		t.Fatal(err)
	}
	user, _ = db.SystemUser.Where(db.SystemUser.Code.Eq("u1")).First()
	if !user.Amount.Equal(decimal.NewFromInt(10)) {
		t.Fatalf("重复结算不应重复入账, 实得 %s", user.Amount.String())
	}
	bills, _ = db.SystemBill.Where(db.SystemBill.UserCode.Eq("u1")).Find()
	if len(bills) != 1 {
		t.Fatalf("重复结算不应重复记账, 实得 %d", len(bills))
	}
	order, _ := db.SystemOrder.Where(db.SystemOrder.Code.Eq("o1")).First()
	if order.Status != model.ORDER_STATUS_PAID || order.TradeNo != "trade-1" || order.PayAt == 0 {
		t.Fatalf("订单状态不符: %+v", order)
	}
}

// TestSettleAmountMismatch 回调金额与订单不一致拒绝结算。
func TestSettleAmountMismatch(t *testing.T) {
	db := setupPayDB(t)
	mkPayUser(t, db, "u1", 0, "")
	mkOrder(t, db, "o1", "u1", model.ORDER_KIND_RECHARGE, 10, model.ORDER_STATUS_PENDING, time.Now().Add(time.Hour).Unix())

	if err := SettleOrder("o1", "trade-1", decimal.NewFromInt(999)); err == nil {
		t.Fatal("金额不一致应拒绝")
	}
	order, _ := db.SystemOrder.Where(db.SystemOrder.Code.Eq("o1")).First()
	if order.Status != model.ORDER_STATUS_PENDING {
		t.Fatalf("订单应保持待支付: %+v", order)
	}
	bills, _ := db.SystemBill.Where(db.SystemBill.UserCode.Eq("u1")).Find()
	if len(bills) != 0 {
		t.Fatalf("不应记账, 实得 %d", len(bills))
	}
}

// TestSettleExpiredPendingViaCallback 资金安全优先：过期但待支付的订单收到有效回调仍入账
// （过期拒付守卫在沙箱 confirm 控制器，不在结算层）。
func TestSettleExpiredPendingViaCallback(t *testing.T) {
	db := setupPayDB(t)
	mkPayUser(t, db, "u1", 0, "")
	mkOrder(t, db, "o1", "u1", model.ORDER_KIND_RECHARGE, 10, model.ORDER_STATUS_PENDING, time.Now().Add(-time.Minute).Unix())

	if err := SettleOrder("o1", "trade-1", decimal.NewFromInt(10)); err != nil {
		t.Fatalf("有效回调应入账: %v", err)
	}
	user, _ := db.SystemUser.Where(db.SystemUser.Code.Eq("u1")).First()
	if !user.Amount.Equal(decimal.NewFromInt(10)) {
		t.Fatalf("应入账10, 实得 %s", user.Amount.String())
	}
}

// TestSettleClosedOrderViaCallback 已被过期任务关闭的订单收到有效真实回调仍入账（迟到支付）。
func TestSettleClosedOrderViaCallback(t *testing.T) {
	db := setupPayDB(t)
	mkPayUser(t, db, "u1", 0, "")
	mkOrder(t, db, "o1", "u1", model.ORDER_KIND_RECHARGE, 10, model.ORDER_STATUS_CLOSED, time.Now().Add(-time.Minute).Unix())

	if err := SettleOrder("o1", "trade-1", decimal.NewFromInt(10)); err != nil {
		t.Fatalf("关闭订单收到有效回调应入账: %v", err)
	}
	order, _ := db.SystemOrder.Where(db.SystemOrder.Code.Eq("o1")).First()
	if order.Status != model.ORDER_STATUS_PAID {
		t.Fatalf("订单应置已支付: %+v", order)
	}
	user, _ := db.SystemUser.Where(db.SystemUser.Code.Eq("u1")).First()
	if !user.Amount.Equal(decimal.NewFromInt(10)) {
		t.Fatalf("应入账10, 实得 %s", user.Amount.String())
	}
}

// TestSettleFailedRejected 失败订单拒绝结算。
func TestSettleFailedRejected(t *testing.T) {
	db := setupPayDB(t)
	mkPayUser(t, db, "u1", 0, "")
	mkOrder(t, db, "o1", "u1", model.ORDER_KIND_RECHARGE, 10, model.ORDER_STATUS_FAILED, time.Now().Add(time.Hour).Unix())

	if err := SettleOrder("o1", "trade-1", decimal.NewFromInt(10)); err == nil {
		t.Fatal("失败订单应拒绝结算")
	}
}

// TestSettleRefundedIdempotent 已退款订单不再入账。
func TestSettleRefundedIdempotent(t *testing.T) {
	db := setupPayDB(t)
	mkPayUser(t, db, "u1", 50, "")
	mkOrder(t, db, "o1", "u1", model.ORDER_KIND_RECHARGE, 10, model.ORDER_STATUS_REFUNDED, time.Now().Add(time.Hour).Unix())

	if err := SettleOrder("o1", "trade-1", decimal.NewFromInt(10)); err != nil {
		t.Fatal(err)
	}
	user, _ := db.SystemUser.Where(db.SystemUser.Code.Eq("u1")).First()
	if !user.Amount.Equal(decimal.NewFromInt(50)) {
		t.Fatalf("已退款订单不应再入账, 实得 %s", user.Amount.String())
	}
}

// TestSettleGroupGrantBySnapshot 套餐按下单快照授予：限时组+回落基准；重复结算不叠加时长。
func TestSettleGroupGrantBySnapshot(t *testing.T) {
	db := setupPayDB(t)
	mkPayUser(t, db, "u1", 0, "free")
	if err := db.SystemUserGroup.Create(&model.SystemUserGroup{Base: model.Base{Code: "g1"}, Name: "专业版"}); err != nil {
		t.Fatal(err)
	}
	order := mkOrder(t, db, "o1", "u1", model.ORDER_KIND_GROUP, 30, model.ORDER_STATUS_PENDING, time.Now().Add(time.Hour).Unix())
	if _, err := db.SystemOrder.Where(db.SystemOrder.Code.Eq("o1")).UpdateSimple(
		db.SystemOrder.GroupCode.Value("g1"),
		db.SystemOrder.DurationDays.Value(30),
	); err != nil {
		t.Fatal(err)
	}
	_ = order

	before := time.Now().Unix()
	if err := SettleOrder("o1", "trade-1", decimal.NewFromInt(30)); err != nil {
		t.Fatal(err)
	}
	user, _ := db.SystemUser.Where(db.SystemUser.Code.Eq("u1")).First()
	if user.GroupCode != "g1" || user.PrevGroupCode != "free" {
		t.Fatalf("应授予g1并记录回落组free: %+v", user)
	}
	if user.GroupExpAt < before+30*86400 || user.GroupExpAt > time.Now().Unix()+30*86400 {
		t.Fatalf("到期时间应约为30天后: %d", user.GroupExpAt)
	}
	// 套餐购买不产生余额账单。
	bills, _ := db.SystemBill.Where(db.SystemBill.UserCode.Eq("u1")).Find()
	if len(bills) != 0 {
		t.Fatalf("套餐购买不应记余额账单, 实得 %d", len(bills))
	}

	// 重复结算幂等：不叠加时长。
	exp := user.GroupExpAt
	if err := SettleOrder("o1", "trade-1", decimal.NewFromInt(30)); err != nil {
		t.Fatal(err)
	}
	user, _ = db.SystemUser.Where(db.SystemUser.Code.Eq("u1")).First()
	if user.GroupExpAt != exp {
		t.Fatalf("重复结算不应叠加时长: %d → %d", exp, user.GroupExpAt)
	}
}

// TestSettleGroupMissingTarget 目标用户组已被删除时拒绝结算。
func TestSettleGroupMissingTarget(t *testing.T) {
	db := setupPayDB(t)
	mkPayUser(t, db, "u1", 0, "free")
	mkOrder(t, db, "o1", "u1", model.ORDER_KIND_GROUP, 30, model.ORDER_STATUS_PENDING, time.Now().Add(time.Hour).Unix())
	if _, err := db.SystemOrder.Where(db.SystemOrder.Code.Eq("o1")).UpdateSimple(
		db.SystemOrder.GroupCode.Value("ghost"),
		db.SystemOrder.DurationDays.Value(30),
	); err != nil {
		t.Fatal(err)
	}
	if err := SettleOrder("o1", "trade-1", decimal.NewFromInt(30)); err == nil {
		t.Fatal("目标组不存在应拒绝结算")
	}
	user, _ := db.SystemUser.Where(db.SystemUser.Code.Eq("u1")).First()
	if user.GroupCode != "free" {
		t.Fatalf("不应变更用户组: %+v", user)
	}
}

// TestSettleTrafficPack 现金买流量包结算：按快照发包，不动余额，幂等。
func TestSettleTrafficPack(t *testing.T) {
	db := setupPayDB(t)
	mkPayUser(t, db, "u1", 100, "")
	order := mkOrder(t, db, "o1", "u1", model.ORDER_KIND_TRAFFIC, 20, model.ORDER_STATUS_PENDING, time.Now().Add(time.Hour).Unix())
	if _, err := db.SystemOrder.Where(db.SystemOrder.Code.Eq("o1")).UpdateSimple(
		db.SystemOrder.TargetCode.Value("pack-50gb"),
		db.SystemOrder.PackGB.Value(50),
		db.SystemOrder.DurationDays.Value(30),
	); err != nil {
		t.Fatal(err)
	}
	_ = order
	before := time.Now().Unix()
	if err := SettleOrder("o1", "trade-t", decimal.NewFromInt(20)); err != nil {
		t.Fatal(err)
	}
	packs, _ := db.SystemTrafficPack.Where(db.SystemTrafficPack.UserCode.Eq("u1")).Find()
	if len(packs) != 1 || packs[0].GB != 50 || packs[0].PackID != "pack-50gb" || packs[0].Source != model.TRAFFIC_PACK_SOURCE_CASH {
		t.Fatalf("流量包不符: %+v", packs)
	}
	if packs[0].ExpAt < before+29*86400 || packs[0].ExpAt > time.Now().Unix()+30*86400 {
		t.Fatalf("有效期应约30天: %d", packs[0].ExpAt)
	}
	user, _ := db.SystemUser.Where(db.SystemUser.Code.Eq("u1")).First()
	if !user.Amount.Equal(decimal.NewFromInt(100)) {
		t.Fatalf("现金买包不应动积分: %s", user.Amount.String())
	}
	// 幂等
	if err := SettleOrder("o1", "trade-t", decimal.NewFromInt(20)); err != nil {
		t.Fatal(err)
	}
	packs, _ = db.SystemTrafficPack.Where(db.SystemTrafficPack.UserCode.Eq("u1")).Find()
	if len(packs) != 1 {
		t.Fatalf("重复结算不应重复发包: %d", len(packs))
	}
}
