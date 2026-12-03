package open

import (
	"server/controller/open/review"
	"server/router/middleware"

	"github.com/gin-gonic/gin"
)

func InitReview(group *gin.RouterGroup) {
	g := group.Group("", middleware.ReviewCodeAuth())
	g.GET("config", review.Config)
	g.POST("hit", review.Hit)
}
