package task

import (
	"go.uber.org/zap"
	"server/model"
	"server/repository"
	"time"
)

// orderExpire 关闭过期未支付订单：PENDING 且 ExpAt 已到 → CLOSED（条件更新，幂等）。
// 已支付/已关闭/已失败订单不受影响；过期后迟到回调由 SettleOrder 拒绝并留 NotifyRaw 供对账。
func orderExpire() {
	now := time.Now().Unix()
	db, _, log := repository.Get("")
	info, err := db.SystemOrder.Where(
		db.SystemOrder.Status.Eq(model.ORDER_STATUS_PENDING),
		db.SystemOrder.ExpAt.Gt(0),
		db.SystemOrder.ExpAt.Lte(now),
	).UpdateSimple(db.SystemOrder.Status.Value(model.ORDER_STATUS_CLOSED))
	if err != nil {
		log.Error("关闭过期订单失败", zap.Error(err))
		return
	}
	if info.RowsAffected > 0 {
		log.Info("关闭过期订单", zap.Int64("count", info.RowsAffected))
	}
}
