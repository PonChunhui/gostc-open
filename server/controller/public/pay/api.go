package pay

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"server/model"
	"server/pkg/bean"
	"server/repository"
	paycommon "server/service/common/pay"
	payservice "server/service/normal/pay"
)

// collectParams 归一化回调参数为字符串映射：表单直取；JSON 用 UseNumber 保留数值精度
// （amount 归一化两位小数，sign_timestamp 等整数原样），兼容沙箱字符串报文与零启数值报文。
func collectParams(c *gin.Context) map[string]string {
	params := map[string]string{}
	_ = c.Request.ParseForm()
	for k, v := range c.Request.PostForm {
		if len(v) > 0 {
			params[k] = v[0]
		}
	}
	if len(params) == 0 {
		var raw map[string]any
		dec := json.NewDecoder(c.Request.Body)
		dec.UseNumber()
		if err := dec.Decode(&raw); err == nil {
			for k, v := range raw {
				switch val := v.(type) {
				case string:
					params[k] = val
				case json.Number:
					if k == "amount" {
						if d, err := decimal.NewFromString(val.String()); err == nil {
							params[k] = d.StringFixed(2)
							continue
						}
					}
					params[k] = val.String()
				case bool:
					params[k] = strconv.FormatBool(val)
				}
			}
		}
	}
	return params
}

// Notify 支付渠道异步回调入口（公开，无需登录）。验签→结算→应答 success/fail。
// 回调原始报文落库 NotifyRaw 供对账（验签失败也留痕，best-effort）。
func Notify(c *gin.Context) {
	provider, ok := paycommon.Get(c.Param("provider"))
	if !ok {
		c.String(http.StatusBadRequest, "unknown provider")
		return
	}
	params := collectParams(c)
	if outTradeNo := params["out_trade_no"]; outTradeNo != "" {
		if raw, err := json.Marshal(params); err == nil {
			db, _, _ := repository.Get("")
			_, _ = db.SystemOrder.Where(db.SystemOrder.Code.Eq(outTradeNo)).
				UpdateSimple(db.SystemOrder.NotifyRaw.Value(string(raw)))
		}
	}
	res := provider.VerifyNotify(params)
	if !res.OK {
		c.String(http.StatusOK, "fail")
		return
	}
	if err := payservice.SettleOrder(res.OutTradeNo, res.TradeNo, res.Amount); err != nil {
		c.String(http.StatusOK, "fail")
		return
	}
	c.String(http.StatusOK, "success")
}

// QqpzNotify 零启支付回调入口（公开）。回调地址为 {回调网关}/{每单动态令牌}，令牌仅路由占位，
// 安全由 HMAC-SHA256 + 时间戳防重放 + RSA 增强验签保证。
// 应答协议：成功/幂等→HTTP 200；非法签名→HTTP 200 "fail"（停止无效重试）；
// 结算失败→HTTP 500（触发平台 5s/30s/2min/10min/30min 重试）。
func QqpzNotify(c *gin.Context) {
	provider, ok := paycommon.Get("0qpz")
	if !ok {
		c.String(http.StatusBadRequest, "provider disabled")
		return
	}
	raw, err := io.ReadAll(io.LimitReader(c.Request.Body, 1<<20))
	if err != nil {
		c.String(http.StatusBadRequest, "bad body")
		return
	}
	c.Request.Body = io.NopCloser(bytes.NewReader(raw))
	params := collectParams(c)
	// 原始报文留痕（best-effort，验签失败也保留，供对账）
	if merchantNo := params["merchant_order_no"]; merchantNo != "" {
		db, _, _ := repository.Get("")
		_, _ = db.SystemOrder.Where(db.SystemOrder.Code.Eq(merchantNo)).
			UpdateSimple(db.SystemOrder.NotifyRaw.Value(string(raw)))
	}
	res := provider.VerifyNotify(params)
	if !res.OK {
		c.String(http.StatusOK, "fail")
		return
	}
	// 渠道隔离：0qpz 回调只结算 0qpz 订单，防止跨渠道混淆。
	db, _, _ := repository.Get("")
	if order, _ := db.SystemOrder.Where(db.SystemOrder.Code.Eq(res.OutTradeNo)).First(); order == nil || order.Provider != "0qpz" {
		c.String(http.StatusOK, "fail")
		return
	}
	if err := payservice.SettleOrder(res.OutTradeNo, res.TradeNo, res.Amount); err != nil {
		c.String(http.StatusInternalServerError, "fail")
		return
	}
	c.String(http.StatusOK, "success")
}

// SandboxPage 沙箱收银台（模拟支付页），供联调手动确认。沙箱未启用时 404。
func SandboxPage(c *gin.Context) {
	if _, ok := paycommon.Get("sandbox"); !ok {
		c.String(http.StatusNotFound, "sandbox disabled")
		return
	}
	code := c.Query("order")
	c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(`<!doctype html><html><head><meta charset="utf-8"><title>沙箱支付</title></head>
<body style="font-family:sans-serif;max-width:480px;margin:60px auto;text-align:center">
<h2>沙箱收银台</h2><p>订单号：`+code+`</p>
<button id="pay" style="padding:10px 28px;font-size:16px">模拟支付成功</button>
<p id="msg"></p>
<script>
document.getElementById('pay').onclick=async()=>{
  const r=await fetch('/api/v1/public/pay/sandbox/confirm',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({code:'`+code+`'})});
  const j=await r.json();document.getElementById('msg').innerText=j.code===0?'支付成功，积分已到账':'失败：'+(j.msg||'');
};
</script></body></html>`))
}

// SandboxConfirm 沙箱模拟回调：构造带签名的回调参数走与真实渠道一致的验签+结算路径。
// 守卫：沙箱已启用、订单存在、渠道为 sandbox、待支付且未过期。
func SandboxConfirm(c *gin.Context) {
	if _, ok := paycommon.Get("sandbox"); !ok {
		c.String(http.StatusNotFound, "sandbox disabled")
		return
	}
	var req struct {
		Code string `json:"code" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		bean.Response.Param(c, err)
		return
	}
	db, _, _ := repository.Get("")
	order, err := db.SystemOrder.Where(db.SystemOrder.Code.Eq(req.Code)).First()
	if err != nil {
		bean.Response.Fail(c, "订单不存在")
		return
	}
	if order.Provider != "sandbox" {
		bean.Response.Fail(c, "非沙箱订单")
		return
	}
	if order.Status != model.ORDER_STATUS_PENDING {
		bean.Response.Fail(c, "订单状态不允许支付")
		return
	}
	if order.ExpAt > 0 && order.ExpAt <= time.Now().Unix() {
		bean.Response.Fail(c, "订单已过期")
		return
	}
	provider, ok := paycommon.Get(order.Provider)
	if !ok {
		bean.Response.Fail(c, "渠道不存在")
		return
	}
	amount := order.Amount.String()
	params := map[string]string{
		"out_trade_no": order.Code,
		"amount":       amount,
		"trade_no":     "sandbox_" + order.Code,
		"sign":         paycommon.SignSandbox(paycommon.SandboxKey(), order.Code, amount),
	}
	res := provider.VerifyNotify(params)
	if !res.OK {
		bean.Response.Fail(c, "验签失败")
		return
	}
	if err := payservice.SettleOrder(res.OutTradeNo, res.TradeNo, res.Amount); err != nil {
		bean.Response.Fail(c, err.Error())
		return
	}
	bean.Response.Ok(c)
}
