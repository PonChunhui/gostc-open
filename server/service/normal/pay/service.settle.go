package service

import (
	"errors"
	"time"

	"github.com/shopspring/decimal"
	"go.uber.org/zap"
	"server/model"
	"server/repository"
	"server/repository/cache"
	"server/repository/query"
	"server/service/common/bill"
	"server/service/common/user_group"
)

// SettleOrder 结算订单（回调/查单共用）：验金额、幂等置已支付、发放积分或套餐、记账单。
// 通过「待支付/已关闭→已支付」条件更新保证重复回调与并发只结算一次。
// 资金安全优先：真实渠道迟到回调（订单已被过期任务关闭）仍入账并记审计日志；
// 过期拒付守卫保留在沙箱 confirm 控制器（防白嫖过期单）。FAILED 拒绝、PAID 幂等。
func SettleOrder(outTradeNo, tradeNo string, amount decimal.Decimal) error {
	db, _, log := repository.Get("")
	var settledUserCode, settledKind string
	err := db.Transaction(func(tx *query.Query) error {
		order, err := tx.SystemOrder.Where(tx.SystemOrder.Code.Eq(outTradeNo)).First()
		if err != nil {
			return errors.New("订单不存在")
		}
		if order.Status == model.ORDER_STATUS_PAID || order.Status == model.ORDER_STATUS_REFUNDED {
			return nil // 幂等：已结算/已退款
		}
		if order.Status != model.ORDER_STATUS_PENDING && order.Status != model.ORDER_STATUS_CLOSED {
			return errors.New("订单状态不允许结算")
		}
		if !order.Amount.Equal(amount) {
			return errors.New("回调金额与订单不一致")
		}
		if order.Status == model.ORDER_STATUS_CLOSED {
			log.Warn("已关闭订单收到有效支付回调，按资金安全优先入账",
				zap.String("order", outTradeNo), zap.String("tradeNo", tradeNo))
		}
		info, err := tx.SystemOrder.Where(
			tx.SystemOrder.Code.Eq(outTradeNo),
			tx.SystemOrder.Status.In(model.ORDER_STATUS_PENDING, model.ORDER_STATUS_CLOSED),
		).UpdateSimple(
			tx.SystemOrder.Status.Value(model.ORDER_STATUS_PAID),
			tx.SystemOrder.TradeNo.Value(tradeNo),
			tx.SystemOrder.PayAt.Value(time.Now().Unix()),
		)
		if err != nil {
			log.Error("结算订单失败", zap.Error(err))
			return errors.New("结算失败")
		}
		if info.RowsAffected == 0 {
			return nil // 并发已被结算
		}

		user, err := tx.SystemUser.Where(tx.SystemUser.Code.Eq(order.UserCode)).First()
		if err != nil {
			return errors.New("用户不存在")
		}
		switch order.Kind {
		case model.ORDER_KIND_GROUP:
			// 按下单快照授予（时长/目标组）+ 写权益快照 + 订阅隧道到期对齐；
			// 目标组不存在时 GrantMembership 拒绝结算。到期回落由 cdk_expire 承担。
			if err := user_group.GrantMembership(tx, user, order.GroupCode, order.DurationDays, order.TargetCode, order.Code, model.MEMBERSHIP_SOURCE_CASH); err != nil {
				return err
			}
		case model.ORDER_KIND_TRAFFIC:
			// 流量包：按下单快照发放，到期未用完作废；不动积分余额。
			validDays := order.DurationDays
			if validDays <= 0 {
				validDays = 30
			}
			pack := &model.SystemTrafficPack{
				UserCode:  user.Code,
				PackID:    order.TargetCode,
				GB:        order.PackGB,
				ExpAt:     time.Now().Add(time.Duration(validDays) * 24 * time.Hour).Unix(),
				OrderCode: order.Code,
				Source:    model.TRAFFIC_PACK_SOURCE_CASH,
			}
			if err := tx.SystemTrafficPack.Create(pack); err != nil {
				log.Error("发放流量包失败", zap.Error(err))
				return errors.New("流量包发放失败")
			}
		default: // recharge 充值积分
			user.Amount = user.Amount.Add(order.Amount)
			if err := bill.Write(tx, model.BILL_KIND_RECHARGE, user.Code, order.Code, order.Amount, user.Amount, order.Subject); err != nil {
				log.Error("写入账单失败", zap.Error(err))
				return errors.New("记账失败")
			}
			if err := tx.SystemUser.Save(user); err != nil {
				log.Error("更新用户余额失败", zap.Error(err))
				return errors.New("入账失败")
			}
		}
		settledUserCode, settledKind = user.Code, order.Kind
		return nil
	})
	if err != nil {
		return err
	}
	if settledKind == model.ORDER_KIND_GROUP || settledKind == model.ORDER_KIND_TRAFFIC {
		cache.DelUserGroupLimit(settledUserCode)
	}
	return nil
}
