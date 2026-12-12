package pay

import (
	"bytes"
	"crypto"
	"crypto/hmac"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/shopspring/decimal"
	"server/configs"
	"server/model"
)

// QqpzDefaultBaseURL 零启支付官方网关地址。
const QqpzDefaultBaseURL = "https://pay.0qpz.com"

// qqpzSuccessCode 零启支付统一成功码。
const qqpzSuccessCode = 10000000

// Qqpz 零启支付聚合网关（微信/支付宝 Native 扫码）。
// 协议：官方 /api/v1，X-Platform-Id + X-Api-Key 双头认证；
// 回调 HMAC-SHA256（API Key 为密钥）+ 时间戳防重放 + 可选 RSA-SHA256 增强验签。
type Qqpz struct {
	BaseURL    string
	PlatformID string
	ApiKey     string
	RsaVerify  bool
	client     *http.Client

	keyMu   sync.Mutex
	rsaKeys map[string]*rsa.PublicKey // sign_key_id → 平台回调公钥（轮换自动重拉）
}

// NewQqpz 按配置构造零启支付渠道。
func NewQqpz(cfg configs.QqpzPay) *Qqpz {
	base := strings.TrimRight(cfg.BaseURL, "/")
	if base == "" {
		base = QqpzDefaultBaseURL
	}
	timeout := cfg.TimeoutSec
	if timeout <= 0 {
		timeout = 10
	}
	rsaVerify := cfg.RsaVerify == nil || *cfg.RsaVerify
	return &Qqpz{
		BaseURL:    base,
		PlatformID: cfg.PlatformID,
		ApiKey:     cfg.ApiKey,
		RsaVerify:  rsaVerify,
		client:     &http.Client{Timeout: time.Duration(timeout) * time.Second},
		rsaKeys:    map[string]*rsa.PublicKey{},
	}
}

func (q *Qqpz) Name() string { return "0qpz" }

func (q *Qqpz) Available() bool { return q.PlatformID != "" && q.ApiKey != "" }

// post 统一请求：双头认证 + 成功码判定 + data 反序列化。
func (q *Qqpz) post(path string, body any, out any) error {
	buf, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, q.BaseURL+path, bytes.NewReader(buf))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Platform-Id", q.PlatformID)
	req.Header.Set("X-Api-Key", q.ApiKey)
	resp, err := q.client.Do(req)
	if err != nil {
		return fmt.Errorf("支付网关请求失败: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return errors.New("支付网关响应读取失败")
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return errors.New("支付渠道限流，请稍后重试")
	}
	var r struct {
		Success bool            `json:"success"`
		Code    int64           `json:"code"`
		Data    json.RawMessage `json:"data"`
		Error   json.RawMessage `json:"error"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return errors.New("支付网关响应异常")
	}
	// 成功判定与官方 SDK 一致：以 success 为准（退款等接口返回 success=true 但 code=0），
	// 兼容仅返回 code=10000000 的报文。
	if !r.Success && r.Code != qqpzSuccessCode {
		return fmt.Errorf("支付网关返回错误(code=%d)%s", r.Code, qqpzErrMsg(r.Error))
	}
	if out != nil && len(r.Data) > 0 {
		if err := json.Unmarshal(r.Data, out); err != nil {
			return errors.New("支付网关响应解析失败")
		}
	}
	return nil
}

func qqpzErrMsg(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return ""
	}
	for _, k := range []string{"message", "msg", "detail"} {
		if s, ok := m[k].(string); ok && s != "" {
			return ": " + s
		}
	}
	return ""
}

// CreateOrder 创建 Native 支付订单：PC 返回二维码内容(code_url)，微信内移动端返回收银台跳转(redirect_url)。
func (q *Qqpz) CreateOrder(order *model.SystemOrder) (CreateResult, error) {
	if order.Channel != "wxpay" && order.Channel != "alipay" {
		return CreateResult{}, errors.New("请选择微信或支付宝支付方式")
	}
	body := map[string]any{
		"product_title":     order.Subject,
		"merchant_order_no": order.Code,
		"channel":           order.Channel,
		"scene":             "native",
		"amount":            json.Number(order.Amount.StringFixed(2)),
		"attach":            order.UserCode,
	}
	if order.IsMobile == 1 && order.Channel == "wxpay" {
		body["is_mobile"] = true
	}
	var data struct {
		PlatformOrderNo string `json:"platform_order_no"`
		CodeURL         string `json:"code_url"`
		RedirectURL     string `json:"redirect_url"`
	}
	if err := q.post("/api/v1/pay/create", body, &data); err != nil {
		return CreateResult{}, err
	}
	res := CreateResult{GatewayOrderNo: data.PlatformOrderNo, PayURL: data.CodeURL, PayMode: PayModeQRCode}
	if data.RedirectURL != "" {
		res.PayURL = data.RedirectURL
		res.PayMode = PayModeRedirect
	}
	if res.PayURL == "" {
		return CreateResult{}, errors.New("支付网关未返回支付链接")
	}
	return res, nil
}

// QueryOrder 按平台订单号查支付状态（回调丢失补偿）。
func (q *Qqpz) QueryOrder(order *model.SystemOrder) (int, string, error) {
	if order.GatewayOrderNo == "" {
		return model.ORDER_STATUS_PENDING, "", nil
	}
	var data struct {
		StatusCode    int    `json:"status_code"`
		TransactionID string `json:"transaction_id"`
	}
	if err := q.post("/api/v1/pay/query/status", map[string]any{"platform_order_no": order.GatewayOrderNo}, &data); err != nil {
		return 0, "", err
	}
	switch data.StatusCode {
	case 1:
		return model.ORDER_STATUS_PAID, data.TransactionID, nil
	case 2:
		return model.ORDER_STATUS_FAILED, "", nil
	case 3:
		return model.ORDER_STATUS_REFUNDED, "", nil
	case 4:
		return model.ORDER_STATUS_CLOSED, "", nil
	default:
		return model.ORDER_STATUS_PENDING, "", nil
	}
}

// qqpzSignString 回调签名拼接串（官方协议）：
// platform_order_no|merchant_order_no|payment_method|amount(两位小数)|status|transaction_id|sign_nonce|attach|sign_timestamp
func qqpzSignString(params map[string]string, amountFixed string) string {
	return strings.Join([]string{
		params["platform_order_no"],
		params["merchant_order_no"],
		params["payment_method"],
		amountFixed,
		params["status"],
		params["transaction_id"],
		params["sign_nonce"],
		params["attach"],
		params["sign_timestamp"],
	}, "|")
}

// VerifyNotify 回调验签：HMAC-SHA256(API Key) + 时间戳 ±15 分钟防重放 + 可选 RSA-SHA256 增强。
// 仅 status=PAID 视为有效支付通知。
func (q *Qqpz) VerifyNotify(params map[string]string) NotifyResult {
	merchantNo := params["merchant_order_no"]
	platformNo := params["platform_order_no"]
	sign := params["sign"]
	if merchantNo == "" || platformNo == "" || sign == "" || params["status"] != "PAID" {
		return NotifyResult{}
	}
	ts, err := strconv.ParseInt(params["sign_timestamp"], 10, 64)
	if err != nil {
		return NotifyResult{}
	}
	now := time.Now().Unix()
	if ts > now+900 || ts < now-900 {
		return NotifyResult{}
	}
	amt, err := decimal.NewFromString(params["amount"])
	if err != nil {
		return NotifyResult{}
	}
	signStr := qqpzSignString(params, amt.StringFixed(2))
	mac := hmac.New(sha256.New, []byte(q.ApiKey))
	mac.Write([]byte(signStr))
	expect := hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(expect), []byte(sign)) {
		return NotifyResult{}
	}
	if q.RsaVerify && params["sign_rsa"] != "" {
		if !q.verifyRSA(signStr, params) {
			return NotifyResult{}
		}
	}
	tradeNo := params["transaction_id"]
	if tradeNo == "" {
		tradeNo = platformNo
	}
	return NotifyResult{OutTradeNo: merchantNo, TradeNo: tradeNo, Amount: amt, OK: true}
}

// verifyRSA RSA-SHA256 增强验签：与 HMAC 完全相同的拼接串，公钥按 sign_key_id 缓存。
func (q *Qqpz) verifyRSA(signStr string, params map[string]string) bool {
	if params["sign_algo"] != "RSA-SHA256" {
		return false
	}
	sig, err := base64.StdEncoding.DecodeString(params["sign_rsa"])
	if err != nil {
		return false
	}
	key, err := q.publicKey(params["sign_key_id"])
	if err != nil {
		return false
	}
	hash := sha256.Sum256([]byte(signStr))
	return rsa.VerifyPKCS1v15(key, crypto.SHA256, hash[:], sig) == nil
}

// publicKey 拉取并缓存平台回调公钥（公开接口）；未知 key_id（轮换）触发重拉。
func (q *Qqpz) publicKey(keyID string) (*rsa.PublicKey, error) {
	q.keyMu.Lock()
	defer q.keyMu.Unlock()
	if k, ok := q.rsaKeys[keyID]; ok {
		return k, nil
	}
	resp, err := q.client.Get(q.BaseURL + "/api/v1/site/callback-public-key")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	var r struct {
		Success bool  `json:"success"`
		Code    int64 `json:"code"`
		Data    struct {
			Algorithm string `json:"algorithm"`
			KeyID     string `json:"key_id"`
			PublicKey string `json:"public_key"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &r); err != nil || !r.Success || r.Code != qqpzSuccessCode {
		return nil, errors.New("获取回调公钥失败")
	}
	block, _ := pem.Decode([]byte(r.Data.PublicKey))
	if block == nil {
		return nil, errors.New("回调公钥格式错误")
	}
	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	rsaPub, ok := pub.(*rsa.PublicKey)
	if !ok {
		return nil, errors.New("回调公钥类型错误")
	}
	q.rsaKeys[r.Data.KeyID] = rsaPub
	if keyID != "" && keyID != r.Data.KeyID {
		return nil, errors.New("回调公钥版本不匹配")
	}
	return rsaPub, nil
}

// Refund 已支付订单原路退款（仅 status=PAID 可退，到账以微信/支付宝为准）。
func (q *Qqpz) Refund(order *model.SystemOrder, amount decimal.Decimal, reason string) error {
	if order.GatewayOrderNo == "" {
		return errors.New("缺少平台订单号，无法退款")
	}
	body := map[string]any{
		"platform_order_no": order.GatewayOrderNo,
		"refund_amount":     json.Number(amount.StringFixed(2)),
	}
	if reason != "" {
		body["refund_reason"] = reason
	}
	var data struct {
		RefundResult string `json:"refund_result"`
		Message      string `json:"message"`
	}
	return q.post("/api/v1/pay/refund", body, &data)
}
