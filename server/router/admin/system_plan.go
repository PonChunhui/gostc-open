package admin

import (
	"github.com/gin-gonic/gin"
	"server/controller/admin/system_plan"
	"server/global"
	"server/router/middleware"
)

func InitSystemPlan(group *gin.RouterGroup) {
	g := group.Group("system/plan", middleware.Auth(global.Jwt), middleware.AuthAdmin())
	g.POST("create", system_plan.Create)
	g.POST("update", system_plan.Update)
	g.POST("delete", system_plan.Delete)
	g.POST("page", system_plan.Page)
	g.POST("list", system_plan.List)
}
