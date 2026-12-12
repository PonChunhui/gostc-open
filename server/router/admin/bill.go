package admin

import (
	"github.com/gin-gonic/gin"
	"server/controller/admin/bill"
	"server/global"
	"server/router/middleware"
)

func InitBill(group *gin.RouterGroup) {
	g := group.Group("bill", middleware.Auth(global.Jwt), middleware.AuthAdmin())
	g.POST("page", bill.Page)
}
