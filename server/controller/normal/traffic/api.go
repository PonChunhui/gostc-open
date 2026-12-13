package traffic

import (
	"github.com/gin-gonic/gin"
	"server/pkg/bean"
	"server/router/middleware"
	"server/service/normal/traffic"
)

var svr = service.Service

func List(c *gin.Context) {
	bean.Response.OkData(c, svr.List(middleware.GetClaims(c)))
}

func BuyPoints(c *gin.Context) {
	var req service.BuyReq
	if err := c.ShouldBindJSON(&req); err != nil {
		bean.Response.Param(c, err)
		return
	}
	if err := svr.BuyPoints(middleware.GetClaims(c), req); err != nil {
		bean.Response.Fail(c, err.Error())
		return
	}
	bean.Response.Ok(c)
}
