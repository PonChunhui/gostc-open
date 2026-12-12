package service

import (
	"server/model"
	"server/pkg/bean"
	"server/pkg/jwt"
	"server/repository"
)

type PageReq struct {
	bean.PageParam
	Kind string `json:"kind"` // recharge/consume/refund/adjust，空=全部
}

// Page 本人资金账单流水（余额变动+变动后余额），按时间倒序。
func (s *service) Page(claims jwt.Claims, req PageReq) ([]*model.SystemBill, int64) {
	db, _, _ := repository.Get("")
	q := db.SystemBill.Where(db.SystemBill.UserCode.Eq(claims.Code)).Order(db.SystemBill.Id.Desc())
	if req.Kind != "" {
		q = q.Where(db.SystemBill.Kind.Eq(req.Kind))
	}
	list, total, _ := q.FindByPage(req.GetOffset(), req.GetLimit())
	return list, total
}
