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
	Status   *int   `json:"status"` // nil=全部；0待支付1已支付2关闭3失败
	Provider string `json:"provider"`
	Kind     string `json:"kind"`
}

type Item struct {
	Code         string `json:"code"`
	UserCode     string `json:"userCode"`
	Account      string `json:"account"`
	Subject      string `json:"subject"`
	Kind         string `json:"kind"`
	TargetCode   string `json:"targetCode"`
	GroupCode    string `json:"groupCode"`
	DurationDays int    `json:"durationDays"`
	Amount       string `json:"amount"`
	Provider     string `json:"provider"`
	Channel      string `json:"channel"`
	Status       int    `json:"status"`
	TradeNo      string `json:"tradeNo"`
	PayAt        string `json:"payAt"`
	ExpAt        string `json:"expAt"`
	NotifyRaw    string `json:"notifyRaw"`
	CreatedAt    string `json:"createdAt"`
}

// Page 全站支付订单（管理员对账视角），富化用户账号。
func (s *service) Page(req PageReq) (list []Item, total int64) {
	db, _, _ := repository.Get("")
	var where []gen.Condition
	if req.UserCode != "" {
		where = append(where, db.SystemOrder.UserCode.Eq(req.UserCode))
	}
	if req.Status != nil {
		where = append(where, db.SystemOrder.Status.Eq(*req.Status))
	}
	if req.Provider != "" {
		where = append(where, db.SystemOrder.Provider.Eq(req.Provider))
	}
	if req.Kind != "" {
		where = append(where, db.SystemOrder.Kind.Eq(req.Kind))
	}
	orders, total, _ := db.SystemOrder.Where(where...).Order(db.SystemOrder.Id.Desc()).FindByPage(req.GetOffset(), req.GetLimit())
	for _, order := range orders {
		var account string
		if user, _ := db.SystemUser.Where(db.SystemUser.Code.Eq(order.UserCode)).First(); user != nil {
			account = user.Account
		}
		item := Item{
			Code:         order.Code,
			UserCode:     order.UserCode,
			Account:      account,
			Subject:      order.Subject,
			Kind:         order.Kind,
			TargetCode:   order.TargetCode,
			GroupCode:    order.GroupCode,
			DurationDays: order.DurationDays,
			Amount:       order.Amount.String(),
			Provider:     order.Provider,
			Channel:      order.Channel,
			Status:       order.Status,
			TradeNo:      order.TradeNo,
			CreatedAt:    order.CreatedAt.Format(time.DateTime),
		}
		if order.PayAt > 0 {
			item.PayAt = time.Unix(order.PayAt, 0).Format(time.DateTime)
		}
		if order.ExpAt > 0 {
			item.ExpAt = time.Unix(order.ExpAt, 0).Format(time.DateTime)
		}
		item.NotifyRaw = order.NotifyRaw
		list = append(list, item)
	}
	return list, total
}
