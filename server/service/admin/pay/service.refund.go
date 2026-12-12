package service

import (
	"errors"

	"github.com/shopspring/decimal"
	"go.uber.org/zap"
	"server/model"
	"server/repository"
	"server/repository/query"
	"server/service/common/bill"
	paycommon "server/service/common/pay"
)

type RefundReq struct {
	Code   string `binding:"required" json:"code" label:"订单编号"`
	Amount string `json:"amount"` // 空=全额退款；部分退款后订单即置已退款，不可二次退款
	Reason string `json:"reason" label:"退款原因"`
}

// Refund 管理员对已支付充值订单原路退款：先调网关退款，成功后本地事务
// 置已退款 + 扣减用户余额（允许负值）+ 写 refund 账单。套餐订单/沙箱订单拒绝。
func (s *service) Refund(req RefundReq) error {
	db, _, log := repository.Get("")
	order, _ := db.SystemOrder.Where(db.SystemOrder.Code.Eq(req.Code)).First()
	if order == nil {
		return errors.New("订单不存在")
	}
	if order.Status != model.ORDER_STATUS_PAID {
		return errors.New("仅已支付订单可退款")
	}
	if order.Kind != model.ORDER_KIND_RECHARGE {
		return errors.New("套餐订单退款请人工处理")
	}
	provider, ok := paycommon.Get(order.Provider)
	if !ok {
		return errors.New("支付渠道不存在")
	}
	refundAmount := order.Amount
	if req.Amount != "" {
		a, err := decimal.NewFromString(req.Amount)
		if err != nil || !a.IsPositive() {
			return errors.New("退款金额无效")
		}
		if a.Exponent() < -2 {
			return errors.New("退款金额最多两位小数")
		}
		if a.GreaterThan(order.Amount) {
			return errors.New("退款金额不能超过订单金额")
		}
		refundAmount = a
	}
	// 网关原路退款先行；失败时查单做一致性恢复——若网关实际已退款
	// （响应误判/重复请求/上次本地记账失败），按查单结果继续本地记账，避免资金与账务不一致。
	if err := provider.Refund(order, refundAmount, req.Reason); err != nil {
		status, _, qerr := provider.QueryOrder(order)
		if qerr != nil || status != model.ORDER_STATUS_REFUNDED {
			return err
		}
		log.Warn("网关退款已生效但响应异常，按查单结果补偿本地记账",
			zap.String("order", order.Code), zap.Error(err))
	}
	return db.Transaction(func(tx *query.Query) error {
		info, err := tx.SystemOrder.Where(
			tx.SystemOrder.Code.Eq(order.Code),
			tx.SystemOrder.Status.Eq(model.ORDER_STATUS_PAID),
		).UpdateSimple(tx.SystemOrder.Status.Value(model.ORDER_STATUS_REFUNDED))
		if err != nil {
			log.Error("退款更新订单失败", zap.Error(err))
			return errors.New("退款失败")
		}
		if info.RowsAffected == 0 {
			return errors.New("订单状态已变更，请刷新后重试")
		}
		user, err := tx.SystemUser.Where(tx.SystemUser.Code.Eq(order.UserCode)).First()
		if err != nil {
			return errors.New("用户不存在")
		}
		user.Amount = user.Amount.Sub(refundAmount)
		if err := tx.SystemUser.Save(user); err != nil {
			log.Error("退款扣减余额失败", zap.Error(err))
			return errors.New("退款失败")
		}
		remark := "订单退款 " + order.Code
		if req.Reason != "" {
			remark += ": " + req.Reason
		}
		if err := bill.Write(tx, model.BILL_KIND_REFUND, user.Code, order.Code, refundAmount.Neg(), user.Amount, remark); err != nil {
			log.Error("退款记账失败", zap.Error(err))
			return errors.New("退款失败")
		}
		return nil
	})
}
