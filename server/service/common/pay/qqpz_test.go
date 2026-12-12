package pay

import (
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"server/configs"
	"server/model"
)

const testApiKey = "test-api-key"

// qqpzCallbackParams 构造合法回调参数（HMAC 用测试密钥计算）。
func qqpzCallbackParams(key string, ts int64) map[string]string {
	p := map[string]string{
		"platform_order_no": "WX2601011200001234567",
		"merchant_order_no": "order-0001",
		"payment_method":    "wxpay_native",
		"amount":            "99.00",
		"status":            "PAID",
		"transaction_id":    "4200001234",
		"sign_nonce":        "nonce-abc",
		"attach":            "u1",
		"sign_timestamp":    strconv.FormatInt(ts, 10),
	}
	signStr := qqpzSignString(p, "99.00")
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(signStr))
	p["sign"] = hex.EncodeToString(mac.Sum(nil))
	return p
}

func TestQqpzVerifyNotify(t *testing.T) {
	q := &Qqpz{ApiKey: testApiKey, RsaVerify: false}
	now := time.Now().Unix()

	t.Run("合法回调", func(t *testing.T) {
		res := q.VerifyNotify(qqpzCallbackParams(testApiKey, now))
		if !res.OK || res.OutTradeNo != "order-0001" || res.TradeNo != "4200001234" || !res.Amount.Equal(decimal.RequireFromString("99.00")) {
			t.Fatalf("验签结果不符: %+v", res)
		}
	})
	t.Run("错误签名", func(t *testing.T) {
		p := qqpzCallbackParams("other-key", now)
		if q.VerifyNotify(p).OK {
			t.Fatal("错误密钥签名应拒绝")
		}
	})
	t.Run("金额篡改", func(t *testing.T) {
		p := qqpzCallbackParams(testApiKey, now)
		p["amount"] = "0.01"
		if q.VerifyNotify(p).OK {
			t.Fatal("篡改金额应拒绝")
		}
	})
	t.Run("时间戳过期", func(t *testing.T) {
		if q.VerifyNotify(qqpzCallbackParams(testApiKey, now-901)).OK {
			t.Fatal("超过15分钟应拒绝")
		}
	})
	t.Run("时间戳超前", func(t *testing.T) {
		if q.VerifyNotify(qqpzCallbackParams(testApiKey, now+901)).OK {
			t.Fatal("未来时间戳应拒绝")
		}
	})
	t.Run("非PAID状态", func(t *testing.T) {
		p := qqpzCallbackParams(testApiKey, now)
		p["status"] = "CLOSED"
		if q.VerifyNotify(p).OK {
			t.Fatal("非PAID不应视为支付通知")
		}
	})
	t.Run("金额整数归一化", func(t *testing.T) {
		// collectParams 会把 JSON 数值 99 归一化为 "99.00"；此处直接验证两位小数拼接兼容整数金额。
		p := qqpzCallbackParams(testApiKey, now)
		p["amount"] = "99"
		signStr := qqpzSignString(p, "99.00")
		mac := hmac.New(sha256.New, []byte(testApiKey))
		mac.Write([]byte(signStr))
		p["sign"] = hex.EncodeToString(mac.Sum(nil))
		res := q.VerifyNotify(p)
		if !res.OK || !res.Amount.Equal(decimal.NewFromInt(99)) {
			t.Fatalf("整数金额应兼容: %+v", res)
		}
	})
}

// TestQqpzVerifyRSA RSA-SHA256 增强验签：测试密钥对 + httptest 公钥接口。
func TestQqpzVerifyRSA(t *testing.T) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	pubDER, _ := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	pubPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER}))
	keyID := "test-key-id"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/site/callback-public-key" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": true, "code": qqpzSuccessCode,
			"data": map[string]string{"algorithm": "RSA-SHA256", "key_id": keyID, "public_key": pubPEM},
		})
	}))
	defer srv.Close()

	q := NewQqpz(configs.QqpzPay{BaseURL: srv.URL, PlatformID: "p1", ApiKey: testApiKey})
	now := time.Now().Unix()
	p := qqpzCallbackParams(testApiKey, now)
	signStr := qqpzSignString(p, "99.00")
	hash := sha256.Sum256([]byte(signStr))
	sig, _ := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, hash[:])
	p["sign_rsa"] = base64.StdEncoding.EncodeToString(sig)
	p["sign_algo"] = "RSA-SHA256"
	p["sign_key_id"] = keyID

	if res := q.VerifyNotify(p); !res.OK {
		t.Fatalf("合法RSA应通过: %+v", res)
	}
	// 篡改 RSA 签名
	bad := make([]byte, len(sig))
	copy(bad, sig)
	bad[0] ^= 0xff
	p2 := qqpzCallbackParams(testApiKey, now)
	p2["sign_rsa"] = base64.StdEncoding.EncodeToString(bad)
	p2["sign_algo"] = "RSA-SHA256"
	p2["sign_key_id"] = keyID
	if q.VerifyNotify(p2).OK {
		t.Fatal("篡改RSA签名应拒绝")
	}
	// 关闭 RSA 增强时忽略 sign_rsa
	q2 := NewQqpz(configs.QqpzPay{BaseURL: srv.URL, PlatformID: "p1", ApiKey: testApiKey, RsaVerify: new(bool)})
	if !q2.VerifyNotify(p2).OK {
		t.Fatal("rsa-verify=false 应仅验HMAC")
	}
}

// TestQqpzCreateOrder 下单请求字段/认证头与响应解析（httptest 模拟网关）。
func TestQqpzCreateOrder(t *testing.T) {
	var gotPath, gotPlatform, gotKey string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotPlatform = r.Header.Get("X-Platform-Id")
		gotKey = r.Header.Get("X-Api-Key")
		dec := json.NewDecoder(r.Body)
		dec.UseNumber()
		_ = dec.Decode(&gotBody)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": true, "code": qqpzSuccessCode,
			"data": map[string]any{
				"platform_order_no": "WX123",
				"code_url":          "weixin://wxpay/bizpayurl?pr=xxx",
				"status":            "CREATED",
			},
		})
	}))
	defer srv.Close()

	q := NewQqpz(configs.QqpzPay{BaseURL: srv.URL, PlatformID: "p1", ApiKey: testApiKey})
	order := &model.SystemOrder{
		Base: model.Base{Code: "order-0001"}, Subject: "充值", Amount: decimal.RequireFromString("10.5"),
		Channel: "wxpay", UserCode: "u1",
	}
	res, err := q.CreateOrder(order)
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/api/v1/pay/create" || gotPlatform != "p1" || gotKey != testApiKey {
		t.Fatalf("请求路径/认证头不符: %s %s %s", gotPath, gotPlatform, gotKey)
	}
	if gotBody["scene"] != "native" || gotBody["channel"] != "wxpay" || gotBody["merchant_order_no"] != "order-0001" {
		t.Fatalf("请求字段不符: %+v", gotBody)
	}
	if fmt.Sprint(gotBody["amount"]) != "10.50" {
		t.Fatalf("金额应两位小数: %v", gotBody["amount"])
	}
	if res.PayMode != PayModeQRCode || res.PayURL != "weixin://wxpay/bizpayurl?pr=xxx" || res.GatewayOrderNo != "WX123" {
		t.Fatalf("下单结果不符: %+v", res)
	}

	// 非法 channel
	order.Channel = "paypal"
	if _, err := q.CreateOrder(order); err == nil {
		t.Fatal("非法channel应拒绝")
	}
}

// TestQqpzQueryOrder 查单状态映射。
func TestQqpzQueryOrder(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": true, "code": qqpzSuccessCode,
			"data": map[string]any{"status_code": 1, "transaction_id": "TX999"},
		})
	}))
	defer srv.Close()
	q := NewQqpz(configs.QqpzPay{BaseURL: srv.URL, PlatformID: "p1", ApiKey: testApiKey})
	status, tradeNo, err := q.QueryOrder(&model.SystemOrder{GatewayOrderNo: "WX123"})
	if err != nil || status != model.ORDER_STATUS_PAID || tradeNo != "TX999" {
		t.Fatalf("查单映射不符: %d %s %v", status, tradeNo, err)
	}
	// 无平台订单号：不请求，返回待支付
	status, _, err = q.QueryOrder(&model.SystemOrder{})
	if err != nil || status != model.ORDER_STATUS_PENDING {
		t.Fatalf("无平台订单号应返回待支付: %d %v", status, err)
	}
}

// TestQqpzRefund 退款请求字段。
func TestQqpzRefund(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/pay/refund" {
			http.NotFound(w, r)
			return
		}
		dec := json.NewDecoder(r.Body)
		dec.UseNumber()
		_ = dec.Decode(&gotBody)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": true, "code": qqpzSuccessCode,
			"data": map[string]string{"refund_result": "SUCCESS", "message": "退款成功"},
		})
	}))
	defer srv.Close()
	q := NewQqpz(configs.QqpzPay{BaseURL: srv.URL, PlatformID: "p1", ApiKey: testApiKey})
	err := q.Refund(&model.SystemOrder{GatewayOrderNo: "WX123"}, decimal.RequireFromString("10.50"), "用户申请")
	if err != nil {
		t.Fatal(err)
	}
	if gotBody["platform_order_no"] != "WX123" || fmt.Sprint(gotBody["refund_amount"]) != "10.50" || gotBody["refund_reason"] != "用户申请" {
		t.Fatalf("退款请求不符: %+v", gotBody)
	}
	// 缺平台订单号
	if err := q.Refund(&model.SystemOrder{}, decimal.NewFromInt(1), ""); err == nil {
		t.Fatal("缺平台订单号应拒绝")
	}
}

// TestQqpzErrorResponses 网关错误/限流处理。
func TestQqpzErrorResponses(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/limited" {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": false, "code": 320100409,
			"error": map[string]string{"message": "商户订单号已存在"},
		})
	}))
	defer srv.Close()
	q := NewQqpz(configs.QqpzPay{BaseURL: srv.URL, PlatformID: "p1", ApiKey: testApiKey})
	err := q.post("/dup", map[string]any{}, nil)
	if err == nil {
		t.Fatal("业务错误应返回error")
	}
	// 限流：直接构造请求路径
	req, _ := http.NewRequest("POST", srv.URL+"/limited", nil)
	resp, _ := q.client.Do(req)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatal("限流用例构造失败")
	}
}

// TestQqpzSuccessEnvelope 成功判定与官方 SDK 一致：success=true 即成功（退款接口 code=0）。
func TestQqpzSuccessEnvelope(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": true, "code": 0,
			"data": map[string]string{"refund_result": "SUCCESS"},
		})
	}))
	defer srv.Close()
	q := NewQqpz(configs.QqpzPay{BaseURL: srv.URL, PlatformID: "p1", ApiKey: testApiKey})
	if err := q.Refund(&model.SystemOrder{GatewayOrderNo: "WX1"}, decimal.NewFromInt(1), ""); err != nil {
		t.Fatalf("success=true code=0 应判成功: %v", err)
	}
}

// TestQqpzAvailable 配置齐全才可用。
func TestQqpzAvailable(t *testing.T) {
	if (&Qqpz{}).Available() {
		t.Fatal("空配置不应可用")
	}
	if !(&Qqpz{PlatformID: "p", ApiKey: "k"}).Available() {
		t.Fatal("配置齐全应可用")
	}
	resetProviders()
	Init(configs.Pay{Qqpz: configs.QqpzPay{PlatformID: "p", ApiKey: "k"}})
	if _, ok := Get("0qpz"); !ok {
		t.Fatal("配置后应注册0qpz")
	}
	names := ListAvailable()
	if len(names) != 1 || names[0] != "0qpz" {
		t.Fatalf("可用渠道应仅0qpz: %v", names)
	}
	resetProviders()
}
