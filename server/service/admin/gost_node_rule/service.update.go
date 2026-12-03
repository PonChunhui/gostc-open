package service

import (
	"errors"
	"go.uber.org/zap"
	"server/repository"
	"server/service/common/node_rule"
)

type UpdateReq struct {
	Code     string `binding:"required" json:"code"`
	Name     string `binding:"required" json:"name" label:"规则名称"`
	UserCode string `json:"userCode" label:"独享用户"`
}

func (service *service) Update(req UpdateReq) error {
	db, _, log := repository.Get("")
	rule, _ := db.GostNodeRule.Where(db.GostNodeRule.Code.Eq(req.Code)).First()
	if rule == nil {
		return errors.New("规则不存在或为内置规则，无法修改")
	}
	if rule.Kind != node_rule.KindExclusiveUser {
		return errors.New("不支持的规则类型")
	}
	if req.UserCode == "" {
		return errors.New("请选择独享用户")
	}
	user, _ := db.SystemUser.Where(db.SystemUser.Code.Eq(req.UserCode)).First()
	if user == nil {
		return errors.New("独享用户不存在")
	}
	exist, _ := db.GostNodeRule.Where(
		db.GostNodeRule.Name.Eq(req.Name),
		db.GostNodeRule.Code.Neq(req.Code),
	).First()
	if exist != nil {
		return errors.New("该规则名称已被使用")
	}
	rule.Name = req.Name
	rule.UserCode = req.UserCode
	if err := db.GostNodeRule.Save(rule); err != nil {
		log.Error("修改节点规则失败", zap.Error(err))
		return errors.New("操作失败")
	}
	node_rule.Registry.SetRule(node_rule.Build(rule, user.Account))
	return nil
}