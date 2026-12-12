package bootstrap

import (
	"server/global"
	paycommon "server/service/common/pay"
)

// InitPay 注册支付渠道（沙箱需显式启用+自定义密钥，真实渠道按配置启用）。
func InitPay() {
	paycommon.Init(global.Config.Pay)
	if _, ok := paycommon.Get("sandbox"); ok {
		global.Logger.Info("init pay providers finish, sandbox enabled")
	} else {
		global.Logger.Warn("init pay providers finish, sandbox disabled (set pay.sandbox-enable=true with a custom pay.sandbox-key to enable)")
	}
}
