package model

import "strings"

// SystemUserGroup 会员套餐（原用户组）：定义会员权益——可用节点、隧道数量上限、每月流量上限、速率/连接限制。
// 订阅制：配额内隧道含在会员里，不再按隧道计费；时长价格表由 SystemPlan（档位）承载。
// 白名单采用逗号分隔字符串存储（镜像 GostNode.Rules/Tags），空表示不限制。
// ConfigCodes 已废弃（订阅制无节点套餐白名单），列保留兼容存量数据，不再参与校验。
type SystemUserGroup struct {
	Base
	IndexValue   int    `gorm:"column:index_value;index;default:1000;comment:排序，升序"`
	Name         string `gorm:"column:name;index;comment:会员套餐名称"`
	Remark       string `gorm:"column:remark;comment:备注"`
	NodeCodes    string `gorm:"column:node_codes;type:text;comment:允许节点编号,逗号分隔,空=全部"`
	ConfigCodes  string `gorm:"column:config_codes;type:text;comment:已废弃-原套餐白名单"`
	TunnelLimit  int    `gorm:"column:tunnel_limit;default:0;comment:隧道数量上限,0=无限制"`
	MonthTraffic int    `gorm:"column:month_traffic;default:0;comment:每月流量上限GB,0=无限制"`
	Limiter      int    `gorm:"column:limiter;default:0;comment:隧道速率Mbps,0=不限"`
	RLimiter     int    `gorm:"column:r_limiter;default:0;comment:并发数,0=不限"`
	ConnRate     int    `gorm:"column:conn_rate;default:0;comment:新建连接速率个/秒,0=不限"`
	CLimiter     int    `gorm:"column:c_limiter;default:0;comment:连接数,0=不限"`
}

// GetNodeCodes 返回允许使用的节点编号列表；空切片(nil)表示不限制(全部节点)。
func (g SystemUserGroup) GetNodeCodes() (result []string) {
	for _, code := range strings.Split(g.NodeCodes, ",") {
		if code == "" {
			continue
		}
		result = append(result, code)
	}
	return result
}

// GetConfigCodes 返回允许使用的套餐编号列表；空切片(nil)表示不限制(全部套餐)。
func (g SystemUserGroup) GetConfigCodes() (result []string) {
	for _, code := range strings.Split(g.ConfigCodes, ",") {
		if code == "" {
			continue
		}
		result = append(result, code)
	}
	return result
}
