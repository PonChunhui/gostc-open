// Package bill 资金账单流水写入工具：统一记录每次余额变动及变动后余额，便于对账。
package bill

import (
	"github.com/shopspring/decimal"
	"server/model"
	"server/repository/query"
)

// Write 在事务内记录一条余额变动流水。
// delta 为变动金额（入账为正、扣减为负），balanceAfter 为变动后余额。
// kind 取值见 model.BILL_KIND_*（recharge/consume/refund/adjust）。
func Write(tx *query.Query, kind, userCode, orderCode string, delta, balanceAfter decimal.Decimal, remark string) error {
	return tx.SystemBill.Create(&model.SystemBill{
		UserCode:     userCode,
		OrderCode:    orderCode,
		Kind:         kind,
		Amount:       delta,
		BalanceAfter: balanceAfter,
		Remark:       remark,
	})
}
