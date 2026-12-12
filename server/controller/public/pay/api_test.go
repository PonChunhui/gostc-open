package pay

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func newJSONContext(t *testing.T, body string) *gin.Context {
	t.Helper()
	gin.SetMode(gin.TestMode)
	req := httptest.NewRequest("POST", "/notify", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = req
	return c
}

// TestCollectParamsJSONNumbers 零启数值报文：amount 归一化两位小数，时间戳整数原样。
func TestCollectParamsJSONNumbers(t *testing.T) {
	c := newJSONContext(t, `{"platform_order_no":"WX1","merchant_order_no":"m1","amount":99,"sign_timestamp":1767225660,"attach":"u1"}`)
	p := collectParams(c)
	if p["amount"] != "99.00" {
		t.Fatalf("整数金额应归一化两位小数: %q", p["amount"])
	}
	if p["sign_timestamp"] != "1767225660" {
		t.Fatalf("时间戳应原样: %q", p["sign_timestamp"])
	}
	if p["merchant_order_no"] != "m1" || p["attach"] != "u1" {
		t.Fatalf("字符串字段应原样: %+v", p)
	}
}

// TestCollectParamsJSONDecimal 小数金额补齐两位。
func TestCollectParamsJSONDecimal(t *testing.T) {
	c := newJSONContext(t, `{"amount":99.5,"sign_timestamp":1767225660}`)
	p := collectParams(c)
	if p["amount"] != "99.50" {
		t.Fatalf("金额应补齐两位: %q", p["amount"])
	}
}

// TestCollectParamsSandboxStrings 沙箱字符串报文不受影响。
func TestCollectParamsSandboxStrings(t *testing.T) {
	c := newJSONContext(t, `{"out_trade_no":"o1","amount":"10","trade_no":"t1","sign":"abc"}`)
	p := collectParams(c)
	if p["out_trade_no"] != "o1" || p["amount"] != "10" || p["sign"] != "abc" {
		t.Fatalf("字符串报文应原样: %+v", p)
	}
}

// TestCollectParamsForm 表单报文兼容。
func TestCollectParamsForm(t *testing.T) {
	gin.SetMode(gin.TestMode)
	req := httptest.NewRequest("POST", "/notify", strings.NewReader("out_trade_no=o1&amount=10&sign=abc"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = req
	p := collectParams(c)
	if p["out_trade_no"] != "o1" || p["amount"] != "10" {
		t.Fatalf("表单报文应解析: %+v", p)
	}
}
