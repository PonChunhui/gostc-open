package admin

import (
	"github.com/gin-gonic/gin"
	"server/controller/admin/pay"
	"server/global"
	"server/router/middleware"
)

func InitPay(group *gin.RouterGroup) {
	g := group.Group("pay", middleware.Auth(global.Jwt), middleware.AuthAdmin())
	g.POST("page", pay.Page)
	g.POST("refund", pay.Refund)
}
