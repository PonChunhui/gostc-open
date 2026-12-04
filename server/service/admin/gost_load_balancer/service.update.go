package service

import (
	"errors"
	"go.uber.org/zap"
	"server/model"
	"server/repository"
	"server/repository/query"
	"server/service/engine"
)

type UpdateReq struct {
	Code   string `binding:"required" json:"code"`
	Name   string `binding:"required" json:"name"`
	Remark string `json:"remark"`
	Enable int    `json:"enable"`
}

func (service *service) Update(req UpdateReq) error {
	db, _, log := repository.Get("")
	if req.Enable != 1 && req.Enable != 2 {
		return errors.New("启用状态错误")
	}
	return db.Transaction(func(tx *query.Query) error {
		group, _ := tx.GostLoadBalancerGroup.Where(tx.GostLoadBalancerGroup.Code.Eq(req.Code)).First()
		if group == nil {
			return errors.New("负载均衡组不存在")
		}
		if group.AllowEdit != model.ALLOW_EDIT {
			return errors.New("该组禁止编辑")
		}
		enableChanged := group.Enable != req.Enable
		group.Name = req.Name
		group.Remark = req.Remark
		group.Enable = req.Enable
		if err := tx.GostLoadBalancerGroup.Save(group); err != nil {
			log.Error("更新负载均衡组失败", zap.Error(err))
			return errors.New("操作失败")
		}
		if enableChanged {
			// 启停影响成员的负载均衡注入，重推全部成员配置。
			forwards, _ := tx.GostClientForward.Where(tx.GostClientForward.LoadBalancerGroupCode.Eq(group.Code)).Find()
			for _, f := range forwards {
				engine.ClientForwardConfig(tx, f.Code)
			}
			hosts, _ := tx.GostClientHost.Where(tx.GostClientHost.LoadBalancerGroupCode.Eq(group.Code)).Find()
			for _, h := range hosts {
				engine.ClientHostConfig(tx, h.Code)
			}
		}
		return nil
	})
}
