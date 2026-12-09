package model

import "strings"

// 审查动作。
const (
	REVIEW_ACTION_RECORD = 1 // 仅记录
	REVIEW_ACTION_BAN    = 2 // 记录＋自动封禁隧道
)

// SystemReviewConfig 隧道内容审查配置。
// Code 由 Base.BeforeCreate 生成 uuid（≥16 位），作为独立审查程序的接入凭据（-code）。
type SystemReviewConfig struct {
	Base
	Name           string `gorm:"column:name;size:100"`
	Keywords       string `gorm:"column:keywords;type:text"`         // 换行分隔
	Action         int    `gorm:"column:action;default:1"`           // 1记录 2记录+封禁
	ScopeNodeCodes string `gorm:"column:scope_node_codes;size:2000"` // JSON 数组，空=全部节点
	IsDefault      int    `gorm:"column:is_default;size:1;default:0"`
	Enable         int    `gorm:"column:enable;size:1;default:1;index"`
	Description    string `gorm:"column:description;size:500"`
}

// GetKeywords 返回去重去空后的关键词列表（保持原大小写，匹配侧自行小写化）。
func (c SystemReviewConfig) GetKeywords() []string {
	var (
		list = make([]string, 0)
		seen = make(map[string]struct{})
	)
	for _, line := range strings.Split(c.Keywords, "\n") {
		kw := strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if kw == "" {
			continue
		}
		if _, ok := seen[kw]; ok {
			continue
		}
		seen[kw] = struct{}{}
		list = append(list, kw)
	}
	return list
}

// GetScopeNodeCodes 返回节点范围列表；空=全部节点。
func (c SystemReviewConfig) GetScopeNodeCodes() []string {
	return parseStringList(c.ScopeNodeCodes)
}
