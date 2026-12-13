package model

import "github.com/shopspring/decimal"

const (
	ORDER_STATUS_PENDING  = 0 // 待支付
	ORDER_STATUS_PAID     = 1 // 已支付
	ORDER_STATUS_CLOSED   = 2 // 已关闭
	ORDER_STATUS_FAILED   = 3 // 失败
	ORDER_STATUS_REFUNDED = 4 // 已退款

	ORDER_KIND_RECHARGE = "recharge" // 充值积分
	ORDER_KIND_GROUP    = "group"    // 购买会员套餐档位
	ORDER_KIND_TRAFFIC  = "traffic"  // 购买流量包
)

// SystemOrder 支付订单。OutTradeNo 即 Code（商户订单号），TradeNo 为网关交易号。
// kind=group 时 TargetCode 为套餐商品(SystemPlan)编号，GroupCode/DurationDays 为下单时快照，
// 结算按快照授予，不受商品后续改价/下架/删除影响。
// Channel/PayMode/GatewayOrderNo 为真实渠道（零启支付）下单产物：
// GatewayOrderNo=平台订单号（查单/退款用），PayMode=redirect(跳转)/qrcode(扫码)。
type SystemOrder struct {
	Base
	UserCode       string          `gorm:"column:user_code;index;comment:用户编号"`
	Subject        string          `gorm:"column:subject;comment:订单标题"`
	Kind           string          `gorm:"column:kind;default:'recharge';comment:类型recharge/group"`
	TargetCode     string          `gorm:"column:target_code;comment:套餐商品编号(kind=group)"`
	GroupCode      string          `gorm:"column:group_code;default:'';not null;comment:套餐目标用户组(下单快照)"`
	DurationDays   int             `gorm:"column:duration_days;default:0;comment:时长天数(下单快照):会员有效期/流量包有效期,0=永久"`
	PackGB         int             `gorm:"column:pack_gb;default:0;comment:流量包GB(下单快照,kind=traffic)"`
	Amount         decimal.Decimal `gorm:"column:amount;default:0;comment:金额"`
	Provider       string          `gorm:"column:provider;index;comment:支付渠道"`
	Channel        string          `gorm:"column:channel;default:'';not null;comment:支付方式wxpay/alipay(聚合渠道)"`
	IsMobile       int             `gorm:"column:is_mobile;default:0;comment:微信内移动端下单标识"`
	Status         int             `gorm:"column:status;default:0;index;comment:状态0待支付1已支付2关闭3失败4已退款"`
	TradeNo        string          `gorm:"column:trade_no;comment:网关交易号"`
	GatewayOrderNo string          `gorm:"column:gateway_order_no;default:'';not null;index;comment:网关平台订单号"`
	PayUrl         string          `gorm:"column:pay_url;size:500;default:'';not null;comment:支付跳转链接或二维码内容"`
	PayMode        string          `gorm:"column:pay_mode;size:20;default:'redirect';not null;comment:支付形态redirect/qrcode"`
	PayAt          int64           `gorm:"column:pay_at;default:0;comment:支付时间"`
	ExpAt          int64           `gorm:"column:exp_at;default:0;comment:订单过期时间"`
	NotifyRaw      string          `gorm:"column:notify_raw;type:text;comment:回调原始报文"`
}
