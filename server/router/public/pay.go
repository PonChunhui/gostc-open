package public

import (
	"github.com/gin-gonic/gin"
	"server/controller/public/pay"
)

func InitPay(group *gin.RouterGroup) {
	g := group.Group("pay")
	g.POST("notify/:provider", pay.Notify)
	// 零启支付回调：控制台回调网关配置为 .../api/v1/public/pay/0qpz/notify，平台按单追加动态令牌。
	g.POST("0qpz/notify/:token", pay.QqpzNotify)
	g.GET("sandbox/page", pay.SandboxPage)
	g.POST("sandbox/confirm", pay.SandboxConfirm)
}
