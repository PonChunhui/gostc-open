package model

// QUOTA_INHERIT 用户级配额覆盖的继承哨兵值：-1=继承用户组基线，0=无限制，>0=显式上限。
const QUOTA_INHERIT = -1

// SystemUserQuota 用户级限额覆盖：在用户组基线之上，按单个用户定制隧道数量/月流量/节点套餐白名单。
// 纯持久覆盖，持续生效、与到期无关（到期回落由 SystemUser.PrevGroupCode 单一字段管理）。
// 1:1 关系，仅设置过覆盖的用户存在记录；全部继承时删除记录恢复纯组行为。
// 白名单覆盖：空=继承组，*=全部允许，否则逗号分隔覆盖（镜像 SystemUserGroup 存储范式）。
type SystemUserQuota struct {
	Base
	UserCode string `gorm:"column:user_code;size:100;uniqueIndex;comment:用户编号"`
	// 数值字段刻意不加 default 标签：GORM 会省略「零值且带 default 标签」的列，
	// 导致 0(无限制) 被写成 DB 默认 -1(继承)。应用层总是显式赋全部字段，更新走 UpdateSimple 逐列写零值。
	TunnelLimit          int    `gorm:"column:tunnel_limit;comment:隧道数量上限,-1=继承组,0=无限制"`
	MonthTraffic         int    `gorm:"column:month_traffic;comment:每月流量上限GB,-1=继承组,0=无限制"`
	NodeCodes            string `gorm:"column:node_codes;type:text;comment:允许节点编号,空=继承组,*=全部,否则逗号分隔覆盖"`
	ConfigCodes          string `gorm:"column:config_codes;type:text;comment:允许套餐编号,空=继承组,*=全部,否则逗号分隔覆盖"`
	Remark               string `gorm:"column:remark;size:500;default:'';not null;comment:备注"`
}