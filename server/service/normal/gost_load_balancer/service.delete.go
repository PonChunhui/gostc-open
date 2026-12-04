package service

import (
	"errors"
	"go.uber.org/zap"
	"server/model"
	"server/pkg/jwt"
	"server/repository"
	"server/repository/query"
	"server/service/common/node_port"
)

type DeleteReq struct {
	Code string `binding:"required" json:"code"`
}

func (service *service) Delete(claims jwt.Claims, req DeleteReq) error {
	db, _, log := repository.Get("")
	return db.Transaction(func(tx *query.Query) error {
		group, _ := tx.GostLoadBalancerGroup.Where(
			tx.GostLoadBalancerGroup.Code.Eq(req.Code),
			tx.GostLoadBalancerGroup.UserCode.Eq(claims.Code),
		).First()
		if group == nil {
			return errors.New("负载均衡组不存在")
		}
		if group.AllowDel != model.ALLOW_DEL {
			return errors.New("该组禁止删除")
		}
		if countMembers(tx, group.Code) > 0 {
			return errors.New("请先移除组内全部成员隧道，再删除该组")
		}
		if group.Type == model.GOST_LB_TYPE_TCP && group.Port != "" {
			_, _ = tx.GostNodePort.Where(tx.GostNodePort.Port.Eq(group.Port), tx.GostNodePort.NodeCode.Eq(group.NodeCode)).Delete()
			node_port.ReleasePort(group.NodeCode, group.Port)
		}
		if _, err := tx.GostLoadBalancerGroup.Where(tx.GostLoadBalancerGroup.Code.Eq(group.Code)).Delete(); err != nil {
			log.Error("删除负载均衡组失败", zap.Error(err))
			return errors.New("操作失败")
		}
		return nil
	})
}
