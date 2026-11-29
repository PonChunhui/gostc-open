package open

import (
	"github.com/gin-gonic/gin"
	"server/controller/open/release"
	"server/router/middleware"
)

func InitRelease(group *gin.RouterGroup) {
	group.POST("publish", middleware.AuthApi(), release.Publish)
	group.POST("preview", middleware.AuthApi(), release.Preview)
}
