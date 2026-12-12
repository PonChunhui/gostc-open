package normal

import (
	"github.com/gin-gonic/gin"
	"server/controller/normal/bill"
	"server/global"
	"server/router/middleware"
)

func InitBill(group *gin.RouterGroup) {
	g := group.Group("bill", middleware.Auth(global.Jwt))
	g.POST("page", bill.Page)
}
