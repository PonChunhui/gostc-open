package node_rule

import (
	"go.uber.org/zap"
	"server/global"
	"server/model"
	"server/repository/query"
)

// KindExclusiveUser 指定用户独享：节点仅允许选定用户使用
const KindExclusiveUser = "exclusive_user"

// DbRule 数据库存储的规则实例，由管理后台维护，启动时加载进注册表
type DbRule struct {
	RuleCode string
	RuleName string
	Kind     string
	UserCode string
	UserName string
}

func (r *DbRule) Code() string {
	return r.RuleCode
}

func (r *DbRule) Name() string {
	return r.RuleName
}

// Group 同类型规则同组：同一节点挂多条独享规则时，任一名单用户通过即可（组内OR）
func (r *DbRule) Group() string {
	return r.Kind
}

func (r *DbRule) Description() string {
	switch r.Kind {
	case KindExclusiveUser:
		name := r.UserName
		if name == "" {
			name = r.UserCode
		}
		return "仅限用户 " + name + " 使用"
	default:
		return r.RuleName
	}
}

func (r *DbRule) Allow(tx *query.Query, userCode string) bool {
	switch r.Kind {
	case KindExclusiveUser:
		return r.UserCode != "" && userCode == r.UserCode
	default:
		return true
	}
}

// Build 由数据库行构造规则实例，account 为目标用户账号（用于展示）
func Build(row *model.GostNodeRule, account string) *DbRule {
	return &DbRule{
		RuleCode: row.Code,
		RuleName: row.Name,
		Kind:     row.Kind,
		UserCode: row.UserCode,
		UserName: account,
	}
}

// LoadAll 启动时从数据库加载全部规则进注册表
func LoadAll(db *query.Query) {
	rows, err := db.GostNodeRule.Find()
	if err != nil {
		if global.Logger != nil {
			global.Logger.Warn("加载节点规则失败", zap.Error(err))
		}
		return
	}
	for _, row := range rows {
		account := ""
		if row.UserCode != "" {
			if user, err := db.SystemUser.Where(db.SystemUser.Code.Eq(row.UserCode)).First(); err == nil {
				account = user.Account
			}
		}
		Registry.SetRule(Build(row, account))
	}
}