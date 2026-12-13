package model

import "github.com/shopspring/decimal"

const (
	CDK_STATUS_UNUSED = 1 // 未使用
	CDK_STATUS_USED   = 2 // 已兑换
	CDK_STATUS_BANNED = 3 // 已停用
)

// 卡密批次类型（订阅制）：会员套餐 / 流量包 / 积分。
const (
	CDK_KIND_GROUP   = "group"   // 会员套餐（GroupCode+GroupDays）
	CDK_KIND_TRAFFIC = "traffic" // 流量包（PackGB）
	CDK_KIND_AMOUNT  = "amount"  // 积分（Amount）
)

// SystemCdkBatch 卡密批次：定义一批卡密兑换后发放的内容。
// Kind 显式区分类型；存量批次 Kind 为空时按字段推导（有 GroupCode=会员，否则积分）。
// GroupDays=0 表示永久有效；流量包有效期取站点 traffic.valid-days 配置。
type SystemCdkBatch struct {
	Base
	Name      string          `gorm:"column:name;size:100;comment:批次名称"`
	Remark    string          `gorm:"column:remark;size:500;default:'';not null;comment:备注"`
	Kind      string          `gorm:"column:kind;size:20;default:'';not null;comment:类型group/traffic/amount,空=存量推导"`
	GroupCode string          `gorm:"column:group_code;size:100;default:'';not null;comment:发放会员套餐编号,空=不发"`
	GroupDays int             `gorm:"column:group_days;default:0;comment:会员有效天数,0=永久"`
	PackGB    int             `gorm:"column:pack_gb;default:0;comment:流量包GB(kind=traffic)"`
	Amount    decimal.Decimal `gorm:"column:amount;default:0;comment:发放积分"`
	Total     int             `gorm:"column:total;default:0;comment:生成数量"`
}

// KindOr 返回批次类型；存量空值按字段推导。
func (b SystemCdkBatch) KindOr() string {
	if b.Kind != "" {
		return b.Kind
	}
	if b.GroupCode != "" {
		return CDK_KIND_GROUP
	}
	if b.PackGB > 0 {
		return CDK_KIND_TRAFFIC
	}
	return CDK_KIND_AMOUNT
}

// SystemCdk 卡密：一卡一密，兑换后记录使用人与时间。
type SystemCdk struct {
	Base
	BatchCode string `gorm:"column:batch_code;size:100;index:idx_system_cdk_batchcode;comment:批次编号"`
	Secret    string `gorm:"column:secret;size:64;uniqueIndex;comment:卡密"`
	Status    int    `gorm:"column:status;size:1;default:1;comment:状态"`
	UserCode  string `gorm:"column:user_code;size:100;index;default:'';not null;comment:兑换用户编号"`
	Account   string `gorm:"column:account;size:100;default:'';not null;comment:兑换账号"`
	UsedAt    int64  `gorm:"column:used_at;default:0;comment:兑换时间戳"`
}
