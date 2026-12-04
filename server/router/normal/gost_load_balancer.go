package normal

import (
	"github.com/gin-gonic/gin"
	"server/controller/normal/gost_load_balancer"
	"server/global"
	"server/router/middleware"
)

func InitGostLoadBalancer(group *gin.RouterGroup) {
	g := group.Group("gost/load/balancer", middleware.Auth(global.Jwt))
	g.POST("create", gost_load_balancer.Create)
	g.POST("page", gost_load_balancer.Page)
	g.POST("detail", gost_load_balancer.Detail)
	g.POST("update", gost_load_balancer.Update)
	g.POST("delete", gost_load_balancer.Delete)
}
