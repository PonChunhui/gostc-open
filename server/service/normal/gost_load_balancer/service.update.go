package service

import (
	"errors"
	"go.uber.org/zap"
	"server/model"
	"server/pkg/jwt"
	"server/repository"
	"server/repository/query"
)

type UpdateReq struct {
	Code   string `binding:"required" json:"code"`
	Name   string `binding:"required" json:"name"`
	Remark string `json:"remark"`
}

func (service *service) Update(claims jwt.Claims, req UpdateReq) error {
	db, _, log := repository.Get("")
	return db.Transaction(func(tx *query.Query) error {
		group, _ := tx.GostLoadBalancerGroup.Where(
			tx.GostLoadBalancerGroup.Code.Eq(req.Code),
			tx.GostLoadBalancerGroup.UserCode.Eq(claims.Code),
		).First()
		if group == nil {
			return errors.New("负载均衡组不存在")
		}
		if group.AllowEdit != model.ALLOW_EDIT {
			return errors.New("该组禁止编辑")
		}
		group.Name = req.Name
		group.Remark = req.Remark
		if err := tx.GostLoadBalancerGroup.Save(group); err != nil {
			log.Error("更新负载均衡组失败", zap.Error(err))
			return errors.New("操作失败")
		}
		return nil
	})
}
