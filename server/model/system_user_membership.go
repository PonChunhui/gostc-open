package model

// 会员权益快照来源。
const (
	MEMBERSHIP_SOURCE_CASH   = "cash"   // 现金购买档位
	MEMBERSHIP_SOURCE_POINTS = "points" // 积分购买档位
	MEMBERSHIP_SOURCE_CDK    = "cdk"    // CDK 兑换
)

// SystemUserMembership 用户会员权益快照（混合快照策略）：
// 购买/续期/升级/CDK 兑换时把套餐的商业条款（隧道数/月流量/限速）复制到用户名下，
// 本周期内锁定，管理员改套餐只影响新购；可用节点白名单始终实时读组（运营条款）。
// 续期=延期+按当前条款重快照；升级=立即替换（旧期剩余不退）；到期自动失效（懒过期，回落组基线）。
// ExpAt 与 SystemUser.GroupExpAt 同步；0=永久。
type SystemUserMembership struct {
	Base
	UserCode     string `gorm:"column:user_code;uniqueIndex;comment:用户编号"`
	PlanCode     string `gorm:"column:plan_code;comment:会员套餐(用户组)编号"`
	PlanName     string `gorm:"column:plan_name;comment:套餐名(快照)"`
	TierCode     string `gorm:"column:tier_code;default:'';not null;comment:购买档位编号"`
	TunnelLimit  int    `gorm:"column:tunnel_limit;default:0;comment:隧道数上限(快照),0=不限"`
	MonthTraffic int    `gorm:"column:month_traffic;default:0;comment:月流量GB(快照),0=不限"`
	Limiter      int    `gorm:"column:limiter;default:0;comment:速率Mbps(快照),0=不限"`
	RLimiter     int    `gorm:"column:r_limiter;default:0;comment:并发数(快照)"`
	ConnRate     int    `gorm:"column:conn_rate;default:0;comment:连接速率(快照)"`
	CLimiter     int    `gorm:"column:c_limiter;default:0;comment:连接数(快照)"`
	ExpAt        int64  `gorm:"column:exp_at;default:0;index;comment:到期时间,0=永久"`
	OrderCode    string `gorm:"column:order_code;default:'';not null;comment:来源订单"`
	Source       string `gorm:"column:source;default:'';not null;comment:来源cash/points/cdk"`
}
