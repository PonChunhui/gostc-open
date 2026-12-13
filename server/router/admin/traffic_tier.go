package admin

import (
	"github.com/gin-gonic/gin"
	"server/controller/admin/traffic_tier"
	"server/global"
	"server/router/middleware"
)

func InitTrafficTier(group *gin.RouterGroup) {
	g := group.Group("traffic-tier", middleware.Auth(global.Jwt), middleware.AuthAdmin())
	g.POST("create", traffic_tier.Create)
	g.POST("update", traffic_tier.Update)
	g.POST("delete", traffic_tier.Delete)
	g.POST("page", traffic_tier.Page)
}
