package model

import "github.com/shopspring/decimal"

const (
	TRAFFIC_TIER_STATUS_ON  = 1 // 上架
	TRAFFIC_TIER_STATUS_OFF = 2 // 下架
)

// SystemTrafficTier 流量包档位（后台可管理，改动即时生效）。
// 解析优先级：数据库档位 > 配置文件 traffic.packs > 内置默认；
// 启动时表空则种子内置默认档位（Code 沿用配置 ID，保持订单引用连续）。
// 已购流量包按购买时 GB 快照，不受档位后续改价/下架/删除影响。
type SystemTrafficTier struct {
	Base
	IndexValue int             `gorm:"column:index_value;index;default:1000;comment:排序，升序"`
	GB         int             `gorm:"column:gb;comment:流量GB"`
	Price      decimal.Decimal `gorm:"column:price;default:0;comment:售价(元),积分1:1"`
	Status     int             `gorm:"column:status;default:1;index;comment:状态1上架2下架"`
	Remark     string          `gorm:"column:remark;size:500;default:'';not null;comment:备注"`
}
