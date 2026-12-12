package task

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"server/model"
)

// TestOrderExpireClosesPending 过期且待支付的订单被关闭；未过期/已支付订单不受影响。
func TestOrderExpireClosesPending(t *testing.T) {
	db := openPhase1DB(t, &model.SystemOrder{})
	now := time.Now().Unix()
	mk := func(code string, status int, expAt int64) {
		t.Helper()
		if err := db.SystemOrder.Create(&model.SystemOrder{
			Base: model.Base{Code: code}, UserCode: "u1", Kind: model.ORDER_KIND_RECHARGE,
			Amount: decimal.NewFromInt(10), Provider: "sandbox", Status: status, ExpAt: expAt,
		}); err != nil {
			t.Fatal(err)
		}
	}
	mk("expired", model.ORDER_STATUS_PENDING, now-60)
	mk("fresh", model.ORDER_STATUS_PENDING, now+3600)
	mk("paid", model.ORDER_STATUS_PAID, now-60)
	mk("noexp", model.ORDER_STATUS_PENDING, 0)

	orderExpire()

	get := func(code string) *model.SystemOrder {
		o, _ := db.SystemOrder.Where(db.SystemOrder.Code.Eq(code)).First()
		return o
	}
	if get("expired").Status != model.ORDER_STATUS_CLOSED {
		t.Fatalf("过期待支付订单应关闭: %+v", get("expired"))
	}
	if get("fresh").Status != model.ORDER_STATUS_PENDING {
		t.Fatalf("未过期订单应保持待支付: %+v", get("fresh"))
	}
	if get("paid").Status != model.ORDER_STATUS_PAID {
		t.Fatalf("已支付订单不应被关闭: %+v", get("paid"))
	}
	if get("noexp").Status != model.ORDER_STATUS_PENDING {
		t.Fatalf("无过期时间订单不应被关闭: %+v", get("noexp"))
	}

	// 幂等：再次执行不报错、状态不变。
	orderExpire()
	if get("expired").Status != model.ORDER_STATUS_CLOSED {
		t.Fatal("重复执行应保持关闭")
	}
}
