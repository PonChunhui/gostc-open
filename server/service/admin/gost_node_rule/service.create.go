package service

import (
	"errors"
	"go.uber.org/zap"
	"server/model"
	"server/repository"
	"server/service/common/node_rule"
)

type CreateReq struct {
	Name     string `binding:"required" json:"name" label:"规则名称"`
	Kind     string `binding:"required" json:"kind" label:"规则类型"`
	UserCode string `json:"userCode" label:"独享用户"`
}

func (service *service) Create(req CreateReq) error {
	db, _, log := repository.Get("")
	if req.Kind != node_rule.KindExclusiveUser {
		return errors.New("不支持的规则类型")
	}
	if req.UserCode == "" {
		return errors.New("请选择独享用户")
	}
	user, _ := db.SystemUser.Where(db.SystemUser.Code.Eq(req.UserCode)).First()
	if user == nil {
		return errors.New("独享用户不存在")
	}
	exist, _ := db.GostNodeRule.Where(db.GostNodeRule.Name.Eq(req.Name)).First()
	if exist != nil {
		return errors.New("该规则名称已被使用")
	}
	rule := &model.GostNodeRule{
		Name:     req.Name,
		Kind:     req.Kind,
		UserCode: req.UserCode,
	}
	if err := db.GostNodeRule.Create(rule); err != nil {
		log.Error("新增节点规则失败", zap.Error(err))
		return errors.New("操作失败")
	}
	node_rule.Registry.SetRule(node_rule.Build(rule, user.Account))
	return nil
}