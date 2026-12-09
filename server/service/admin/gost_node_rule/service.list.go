package service

import "server/service/common/node_rule"

type Item struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Builtin     bool   `json:"builtin"`
	Kind        string `json:"kind"`
	UserCode    string `json:"userCode"`
	UserAccount string `json:"userAccount"`
}

func (*service) List() (list []Item) {
	for _, v := range node_rule.Registry.GetRules() {
		item := Item{
			Code:        v.Code(),
			Name:        v.Name(),
			Description: v.Description(),
			Builtin:     true,
		}
		if dbRule, ok := v.(*node_rule.DbRule); ok {
			item.Builtin = false
			item.Kind = dbRule.Kind
			item.UserCode = dbRule.UserCode
			item.UserAccount = dbRule.UserName
		}
		list = append(list, item)
	}
	return list
}