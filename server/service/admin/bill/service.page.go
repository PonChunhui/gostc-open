package service

import (
	"time"

	"gorm.io/gen"
	"server/pkg/bean"
	"server/repository"
)

type PageReq struct {
	bean.PageParam
	UserCode string `json:"userCode"`
	Kind     string `json:"kind"`
}

type Item struct {
	Code         string `json:"code"`
	UserCode     string `json:"userCode"`
	Account      string `json:"account"`
	OrderCode    string `json:"orderCode"`
	Kind         string `json:"kind"`
	Amount       string `json:"amount"`
	BalanceAfter string `json:"balanceAfter"`
	Remark       string `json:"remark"`
	CreatedAt    string `json:"createdAt"`
}

// Page 全站资金账单流水（管理员对账视角），富化用户账号。
func (s *service) Page(req PageReq) (list []Item, total int64) {
	db, _, _ := repository.Get("")
	var where []gen.Condition
	if req.UserCode != "" {
		where = append(where, db.SystemBill.UserCode.Eq(req.UserCode))
	}
	if req.Kind != "" {
		where = append(where, db.SystemBill.Kind.Eq(req.Kind))
	}
	bills, total, _ := db.SystemBill.Where(where...).Order(db.SystemBill.Id.Desc()).FindByPage(req.GetOffset(), req.GetLimit())
	for _, b := range bills {
		var account string
		if user, _ := db.SystemUser.Where(db.SystemUser.Code.Eq(b.UserCode)).First(); user != nil {
			account = user.Account
		}
		list = append(list, Item{
			Code:         b.Code,
			UserCode:     b.UserCode,
			Account:      account,
			OrderCode:    b.OrderCode,
			Kind:         b.Kind,
			Amount:       b.Amount.String(),
			BalanceAfter: b.BalanceAfter.String(),
			Remark:       b.Remark,
			CreatedAt:    b.CreatedAt.Format(time.DateTime),
		})
	}
	return list, total
}
