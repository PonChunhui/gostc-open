package normal

import (
	"github.com/gin-gonic/gin"
	"server/controller/normal/traffic"
	"server/global"
	"server/router/middleware"
)

func InitTraffic(group *gin.RouterGroup) {
	g := group.Group("traffic-pack", middleware.Auth(global.Jwt))
	g.POST("list", traffic.List)
	g.POST("buy-points", traffic.BuyPoints)
}
