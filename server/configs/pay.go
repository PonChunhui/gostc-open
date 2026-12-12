package configs

// Pay 支付配置。沙箱默认关闭（生产安全门禁）；零启支付（0qpz 聚合网关）配置商户参数后启用；
// 支付宝/微信/Stripe 直连配置位预留。
type Pay struct {
	// Providers 启用渠道白名单（新下单可选列表）：仅数组内且已就绪的渠道可选，数组顺序即展示顺序（第一个为默认）。
	// 留空=不限制（所有已就绪渠道可用，按名称排序）。不影响存量订单的回调/查单/退款。
	Providers     []string  `yaml:"providers"`
	SandboxEnable bool      `yaml:"sandbox-enable"` // 是否启用沙箱渠道（默认 false，仅演示/联调环境开启）
	SandboxKey    string    `yaml:"sandbox-key"`    // 沙箱回调签名密钥（启用时必填，且不得使用公开默认值）
	Qqpz          QqpzPay   `yaml:"qqpz"`           // 零启支付聚合网关（微信/支付宝 Native 扫码）
	Alipay        AlipayPay `yaml:"alipay"`
	Wechat        WechatPay `yaml:"wechat"`
	Stripe        StripePay `yaml:"stripe"`
}

// QqpzPay 零启支付（https://pay.0qpz.com）子平台商户参数。
// 回调网关在零启控制台配置为 {面板公网地址}/api/v1/public/pay/0qpz/notify（平台按单追加动态令牌）。
type QqpzPay struct {
	BaseURL    string `yaml:"base-url"`    // 网关地址，空=https://pay.0qpz.com
	PlatformID string `yaml:"platform-id"` // 子平台 ID（X-Platform-Id）
	ApiKey     string `yaml:"api-key"`     // 子平台 API Key（X-Api-Key，等同密码，勿泄露/入日志）
	RsaVerify  *bool  `yaml:"rsa-verify"`  // 回调 RSA-SHA256 增强验签，nil/true=开启（推荐），false=仅 HMAC
	TimeoutSec int    `yaml:"timeout-sec"` // HTTP 超时秒，空=10
}

type AlipayPay struct {
	AppID      string `yaml:"app-id"`
	PrivateKey string `yaml:"private-key"`
	PublicKey  string `yaml:"public-key"`
}

type WechatPay struct {
	MchID  string `yaml:"mch-id"`
	AppID  string `yaml:"app-id"`
	APIKey string `yaml:"api-key"`
}

type StripePay struct {
	SecretKey     string `yaml:"secret-key"`
	WebhookSecret string `yaml:"webhook-secret"`
}
