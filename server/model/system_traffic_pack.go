package model

// 流量包来源。
const (
	TRAFFIC_PACK_SOURCE_CASH   = "cash"   // 现金购买
	TRAFFIC_PACK_SOURCE_POINTS = "points" // 积分购买
	TRAFFIC_PACK_SOURCE_CDK    = "cdk"    // 卡密兑换
)

// SystemTrafficPack 用户流量包（唯一加购品）：购买时快照 GB 数，叠加到会员月流量额度，
// 到期未用完作废。月流量额度 = 会员快照月流量 + 未到期流量包 GB 合计（0=不限时包无意义）。
type SystemTrafficPack struct {
	Base
	UserCode  string `gorm:"column:user_code;index;comment:用户编号"`
	PackID    string `gorm:"column:pack_id;comment:档位ID(配置)"`
	GB        int    `gorm:"column:gb;comment:流量GB(快照)"`
	ExpAt     int64  `gorm:"column:exp_at;index;comment:到期时间"`
	OrderCode string `gorm:"column:order_code;default:'';not null;comment:来源订单(现金)"`
	Source    string `gorm:"column:source;default:'';not null;comment:来源cash/points"`
}
