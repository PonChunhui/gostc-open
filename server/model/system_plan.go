package model

import "github.com/shopspring/decimal"

const (
	PLAN_STATUS_ON  = 1 // 上架（可购买）
	PLAN_STATUS_OFF = 2 // 下架（停止新下单，存量订单按快照结算）
)

// SystemPlan 套餐商品：可在线售卖的会员套餐档位，绑定目标用户组并独立定价/时长。
// 一个用户组可挂多档商品（如月卡/季卡/年卡）；用户组(SystemUserGroup)本身只管权益，不含价格。
// 与节点套餐(GostNodeConfig, 积分购买隧道使用权)是两层概念：本商品用现金购买用户组权益。
type SystemPlan struct {
	Base
	IndexValue   int             `gorm:"column:index_value;index;default:1000;comment:排序，升序"`
	Name         string          `gorm:"column:name;index;comment:商品名称"`
	GroupCode    string          `gorm:"column:group_code;index;comment:目标用户组编号"`
	Price        decimal.Decimal `gorm:"column:price;default:0;comment:售价(元)"`
	DurationDays int             `gorm:"column:duration_days;default:0;comment:有效天数,0=永久"`
	Status       int             `gorm:"column:status;default:1;index;comment:状态1上架2下架"`
	Remark       string          `gorm:"column:remark;size:500;default:'';not null;comment:备注"`
}
