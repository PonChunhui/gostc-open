// Package pay 提供可插拔支付网关抽象。本期仅实现沙箱渠道（框架就绪），
// 沙箱默认关闭，需显式启用并配置自定义密钥；真实渠道（支付宝/微信/Stripe）
// 保留接口与配置位，未配置商户资质时拒绝下单。
package pay

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"sync"

	"github.com/shopspring/decimal"
	"server/configs"
	"server/model"
)

// NotifyResult 异步回调验签结果。
type NotifyResult struct {
	OutTradeNo string
	TradeNo    string
	Amount     decimal.Decimal
	OK         bool
}

// 支付链接形态：redirect=浏览器跳转收银台；qrcode=内容为二维码串（微信/支付宝 Native 扫码）。
const (
	PayModeRedirect = "redirect"
	PayModeQRCode   = "qrcode"
)

// CreateResult 网关下单结果。
type CreateResult struct {
	PayURL         string // 跳转 URL 或二维码内容
	PayMode        string // redirect / qrcode
	GatewayOrderNo string // 网关平台订单号（查单/退款用）
}

// Provider 统一支付网关接口。
type Provider interface {
	Name() string
	// Available 渠道当前是否可真实下单。
	Available() bool
	// CreateOrder 创建网关订单，返回支付链接/二维码与平台订单号。
	CreateOrder(order *model.SystemOrder) (CreateResult, error)
	// VerifyNotify 校验异步通知签名并解析订单号/交易号/金额。
	VerifyNotify(params map[string]string) NotifyResult
	// QueryOrder 主动查单（回调丢失补偿），返回订单状态与交易号。
	QueryOrder(order *model.SystemOrder) (status int, tradeNo string, err error)
	// Refund 已支付订单原路退款（沙箱/未接入渠道返回错误）。
	Refund(order *model.SystemOrder, amount decimal.Decimal, reason string) error
}

var (
	mu           sync.RWMutex
	providers    = map[string]Provider{}
	enabledSet   map[string]bool // 白名单集合；nil=不限制
	enabledOrder []string        // 白名单配置顺序（=前端展示顺序，第一个为默认）
)

// Register 注册支付渠道。
func Register(p Provider) {
	mu.Lock()
	defer mu.Unlock()
	providers[p.Name()] = p
}

// Get 获取支付渠道。
func Get(name string) (Provider, bool) {
	mu.RLock()
	defer mu.RUnlock()
	p, ok := providers[name]
	return p, ok
}

// ListAvailable 返回当前可下单的渠道名（供前端渠道下拉）。
// 配置了 pay.providers 白名单时：仅返回白名单内且已就绪的渠道，按白名单顺序（第一个为默认）；
// 未配置时：返回全部已就绪渠道，按名称排序。
func ListAvailable() []string {
	mu.RLock()
	defer mu.RUnlock()
	available := map[string]bool{}
	for name, p := range providers {
		if p.Available() {
			available[name] = true
		}
	}
	var names []string
	if enabledOrder != nil {
		for _, name := range enabledOrder {
			if available[name] {
				names = append(names, name)
			}
		}
	} else {
		for name := range available {
			names = append(names, name)
		}
		sort.Strings(names)
	}
	return names
}

// Enabled 渠道是否允许新下单（pay.providers 白名单限制，未配置=不限制）。
// 仅限制下单入口；存量订单的回调/查单/退款不受影响（Get 不做白名单过滤）。
func Enabled(name string) bool {
	mu.RLock()
	defer mu.RUnlock()
	if enabledSet == nil {
		return true
	}
	return enabledSet[name]
}

// DefaultSandboxKey 沙箱默认签名密钥。公开常量，禁止在生产用作实际密钥：
// 启用沙箱必须显式配置自定义 sandbox-key，否则拒绝注册（防伪造回调）。
const DefaultSandboxKey = "gostc-sandbox"

// Init 按配置注册渠道：沙箱仅在显式启用且密钥合规时注册；零启支付配置商户参数后启用；
// 支付宝/微信/Stripe 直连保留占位。
func Init(cfg configs.Pay) {
	if cfg.SandboxEnable {
		key := cfg.SandboxKey
		if key != "" && key != DefaultSandboxKey {
			Register(&Sandbox{Key: key})
		}
	}
	if cfg.Qqpz.PlatformID != "" && cfg.Qqpz.ApiKey != "" {
		Register(NewQqpz(cfg.Qqpz))
	}
	// 直连渠道占位：未配置资质时 CreateOrder 返回错误。
	Register(&stubProvider{name: "alipay", configured: cfg.Alipay.AppID != ""})
	Register(&stubProvider{name: "wechat", configured: cfg.Wechat.MchID != ""})
	Register(&stubProvider{name: "stripe", configured: cfg.Stripe.SecretKey != ""})
	// 启用白名单：仅数组内渠道可新下单；顺序即展示顺序。留空=不限制。
	mu.Lock()
	if len(cfg.Providers) > 0 {
		enabledOrder = append([]string{}, cfg.Providers...)
		enabledSet = map[string]bool{}
		for _, name := range cfg.Providers {
			enabledSet[name] = true
		}
	} else {
		enabledOrder, enabledSet = nil, nil
	}
	mu.Unlock()
}

// SignSandbox 生成沙箱回调签名：HMAC-SHA256(outTradeNo|amount, key)。
func SignSandbox(key, outTradeNo, amount string) string {
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(outTradeNo + "|" + amount))
	return hex.EncodeToString(mac.Sum(nil))
}

// Sandbox 沙箱渠道：本地模拟下单与回调，用于打通全链路（无真实资金）。
type Sandbox struct {
	Key string
}

func (s *Sandbox) Name() string { return "sandbox" }

func (s *Sandbox) Available() bool { return true }

// SandboxKey 返回已注册沙箱的签名密钥；沙箱未启用时返回空串。
func SandboxKey() string {
	if p, ok := Get("sandbox"); ok {
		if s, ok := p.(*Sandbox); ok {
			return s.Key
		}
	}
	return ""
}

func (s *Sandbox) CreateOrder(order *model.SystemOrder) (CreateResult, error) {
	return CreateResult{
		PayURL:  fmt.Sprintf("/api/v1/public/pay/sandbox/page?order=%s", order.Code),
		PayMode: PayModeRedirect,
	}, nil
}

func (s *Sandbox) VerifyNotify(params map[string]string) NotifyResult {
	outTradeNo := params["out_trade_no"]
	amount := params["amount"]
	sign := params["sign"]
	if outTradeNo == "" || amount == "" || sign == "" {
		return NotifyResult{}
	}
	expect := SignSandbox(s.Key, outTradeNo, amount)
	if !hmac.Equal([]byte(expect), []byte(sign)) {
		return NotifyResult{}
	}
	amt, err := decimal.NewFromString(amount)
	if err != nil {
		return NotifyResult{}
	}
	tradeNo := params["trade_no"]
	if tradeNo == "" {
		tradeNo = "sandbox_" + outTradeNo
	}
	return NotifyResult{OutTradeNo: outTradeNo, TradeNo: tradeNo, Amount: amt, OK: true}
}

func (s *Sandbox) QueryOrder(order *model.SystemOrder) (int, string, error) {
	// 沙箱查单默认未支付，结算以回调为准。
	return model.ORDER_STATUS_PENDING, "", nil
}

func (s *Sandbox) Refund(order *model.SystemOrder, amount decimal.Decimal, reason string) error {
	return errors.New("沙箱渠道不支持退款")
}

// stubProvider 真实渠道占位实现。
type stubProvider struct {
	name       string
	configured bool
}

func (p *stubProvider) Name() string { return p.name }

// Available 真实渠道尚未接入，即使配置了资质也不可直接下单。
func (p *stubProvider) Available() bool { return false }

func (p *stubProvider) CreateOrder(order *model.SystemOrder) (CreateResult, error) {
	if !p.configured {
		return CreateResult{}, errors.New("该支付渠道未配置商户资质，请使用其他渠道")
	}
	return CreateResult{}, errors.New("该支付渠道尚未接入，请使用其他渠道")
}

func (p *stubProvider) VerifyNotify(params map[string]string) NotifyResult {
	return NotifyResult{}
}

func (p *stubProvider) QueryOrder(order *model.SystemOrder) (int, string, error) {
	return 0, "", errors.New("该支付渠道尚未接入")
}

func (p *stubProvider) Refund(order *model.SystemOrder, amount decimal.Decimal, reason string) error {
	return errors.New("该支付渠道尚未接入，不支持退款")
}
