package service

import (
	"errors"
	"go.uber.org/zap"
	"server/repository"
	"server/service/common/node_rule"
	"strings"
)

type DeleteReq struct {
	Code string `binding:"required" json:"code"`
}

func (service *service) Delete(req DeleteReq) error {
	db, _, log := repository.Get("")
	rule, _ := db.GostNodeRule.Where(db.GostNodeRule.Code.Eq(req.Code)).First()
	if rule == nil {
		return errors.New("规则不存在或为内置规则，无法删除")
	}
	nodes, _ := db.GostNode.Find()
	var usedNames []string
	for _, node := range nodes {
		for _, code := range node.GetRules() {
			if code == req.Code {
				usedNames = append(usedNames, node.Name)
				break
			}
		}
	}
	if len(usedNames) > 0 {
		return errors.New("该规则正在被节点使用：" + strings.Join(usedNames, "、") + "，请先在节点中移除该规则")
	}
	if _, err := db.GostNodeRule.Where(db.GostNodeRule.Code.Eq(req.Code)).Delete(); err != nil {
		log.Error("删除节点规则失败", zap.Error(err))
		return errors.New("操作失败")
	}
	node_rule.Registry.DelRule(req.Code)
	return nil
}