package bootstrap

import (
	"server/global"
	"server/repository/query"
	"server/service/common/node_rule"
)

func InitNodeRules() {
	node_rule.LoadAll(query.Use(global.DB.GetDB()))
	global.Logger.Info("init node rules finish")
}