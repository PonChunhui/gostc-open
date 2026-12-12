package pay

import (
	"testing"

	"github.com/shopspring/decimal"
	"server/configs"
)

// resetProviders 清空注册表与白名单（门禁/白名单测试用例间隔离）。
func resetProviders() {
	mu.Lock()
	providers = map[string]Provider{}
	enabledSet, enabledOrder = nil, nil
	mu.Unlock()
}

// TestProvidersWhitelist pay.providers 白名单：仅数组内渠道可选、顺序即展示顺序、
// 留空不限制；Get 不受白名单影响（存量订单回调/查单/退款照常）。
func TestProvidersWhitelist(t *testing.T) {
	full := configs.Pay{
		SandboxEnable: true, SandboxKey: "k",
		Qqpz: configs.QqpzPay{PlatformID: "p", ApiKey: "k"},
	}

	t.Run("仅白名单内可选", func(t *testing.T) {
		resetProviders()
		cfg := full
		cfg.Providers = []string{"0qpz"}
		Init(cfg)
		if names := ListAvailable(); len(names) != 1 || names[0] != "0qpz" {
			t.Fatalf("应仅0qpz可选: %v", names)
		}
		if Enabled("sandbox") || !Enabled("0qpz") {
			t.Fatal("白名单判定不符")
		}
		// Get 不受影响：存量沙箱订单的回调/查单仍可路由
		if _, ok := Get("sandbox"); !ok {
			t.Fatal("Get 不应受白名单影响")
		}
	})

	t.Run("数组顺序即展示顺序", func(t *testing.T) {
		resetProviders()
		cfg := full
		cfg.Providers = []string{"sandbox", "0qpz"}
		Init(cfg)
		names := ListAvailable()
		if len(names) != 2 || names[0] != "sandbox" || names[1] != "0qpz" {
			t.Fatalf("应按白名单顺序: %v", names)
		}
	})

	t.Run("未知渠道名忽略", func(t *testing.T) {
		resetProviders()
		cfg := full
		cfg.Providers = []string{"ghost", "0qpz"}
		Init(cfg)
		if names := ListAvailable(); len(names) != 1 || names[0] != "0qpz" {
			t.Fatalf("未注册渠道应忽略: %v", names)
		}
	})

	t.Run("留空不限制", func(t *testing.T) {
		resetProviders()
		Init(full)
		names := ListAvailable()
		if len(names) != 2 || names[0] != "0qpz" || names[1] != "sandbox" {
			t.Fatalf("未配置白名单应全部可用(字母序): %v", names)
		}
		if !Enabled("sandbox") || !Enabled("0qpz") {
			t.Fatal("未配置白名单不应限制")
		}
	})
	resetProviders()
}

// TestInitSandboxGate 沙箱默认关闭；启用须配置非默认自定义密钥，否则拒绝注册。
func TestInitSandboxGate(t *testing.T) {
	cases := []struct {
		name string
		cfg  configs.Pay
		want bool
	}{
		{"默认关闭", configs.Pay{}, false},
		{"启用但空密钥", configs.Pay{SandboxEnable: true}, false},
		{"启用但公开默认密钥", configs.Pay{SandboxEnable: true, SandboxKey: DefaultSandboxKey}, false},
		{"启用+自定义密钥", configs.Pay{SandboxEnable: true, SandboxKey: "custom-key"}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resetProviders()
			Init(c.cfg)
			if _, ok := Get("sandbox"); ok != c.want {
				t.Fatalf("sandbox registered=%v want %v", ok, c.want)
			}
		})
	}
}

// TestListAvailable 仅返回可下单渠道：沙箱启用可用；真实渠道 stub 即使配置资质也不可用。
func TestListAvailable(t *testing.T) {
	resetProviders()
	Init(configs.Pay{
		SandboxEnable: true, SandboxKey: "k",
		Alipay: configs.AlipayPay{AppID: "x"},
		Wechat: configs.WechatPay{MchID: "x"},
		Stripe: configs.StripePay{SecretKey: "x"},
	})
	got := ListAvailable()
	if len(got) != 1 || got[0] != "sandbox" {
		t.Fatalf("可用渠道应仅沙箱, 实得 %v", got)
	}
	resetProviders()
	Init(configs.Pay{})
	if names := ListAvailable(); len(names) != 0 {
		t.Fatalf("沙箱关闭时不应有可用渠道, 实得 %v", names)
	}
}

func TestSignSandboxDeterministic(t *testing.T) {
	a := SignSandbox("k", "order1", "10.50")
	b := SignSandbox("k", "order1", "10.50")
	if a != b || a == "" {
		t.Fatalf("sign not deterministic: %q vs %q", a, b)
	}
	if SignSandbox("k2", "order1", "10.50") == a {
		t.Fatal("different key should produce different sign")
	}
}

func TestSandboxVerifyNotify(t *testing.T) {
	s := &Sandbox{Key: "test-key"}
	amount := "12.34"
	good := map[string]string{
		"out_trade_no": "ord-1",
		"amount":       amount,
		"trade_no":     "wx-999",
		"sign":         SignSandbox("test-key", "ord-1", amount),
	}
	cases := []struct {
		name   string
		params map[string]string
		wantOK bool
	}{
		{"合法签名", good, true},
		{"错误签名", map[string]string{"out_trade_no": "ord-1", "amount": amount, "sign": "bad"}, false},
		{"缺签名", map[string]string{"out_trade_no": "ord-1", "amount": amount}, false},
		{"缺订单号", map[string]string{"amount": amount, "sign": SignSandbox("test-key", "", amount)}, false},
		{"金额被篡改", map[string]string{"out_trade_no": "ord-1", "amount": "99.99", "sign": good["sign"]}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res := s.VerifyNotify(c.params)
			if res.OK != c.wantOK {
				t.Fatalf("OK=%v want %v", res.OK, c.wantOK)
			}
			if c.wantOK {
				if res.OutTradeNo != "ord-1" || res.TradeNo != "wx-999" {
					t.Fatalf("unexpected result %+v", res)
				}
				if !res.Amount.Equal(decimal.RequireFromString(amount)) {
					t.Fatalf("amount=%s want %s", res.Amount, amount)
				}
			}
		})
	}
}
