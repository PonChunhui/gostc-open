package admin

import (
	"github.com/gin-gonic/gin"
	"server/controller/admin/review"
	"server/global"
	"server/router/middleware"
)

func InitReview(group *gin.RouterGroup) {
	g := group.Group("review", middleware.Auth(global.Jwt), middleware.AuthAdmin())
	g.POST("config/page", review.ConfigPage)
	g.POST("config/create", review.ConfigCreate)
	g.POST("config/update", review.ConfigUpdate)
	g.POST("config/delete", review.ConfigDelete)
	g.POST("hit/page", review.HitPage)
}
