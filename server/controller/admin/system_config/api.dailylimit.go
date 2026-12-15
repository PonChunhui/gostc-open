package system_config

import (
	"github.com/gin-gonic/gin"
	"server/pkg/bean"
	"server/service/admin/system_config"
)

// DailyLimitList 今日达到全局限速阈值的用户清单（含状态与当前速率）。
func DailyLimitList(c *gin.Context) {
	var req service.DailyLimitListReq
	if err := c.ShouldBindJSON(&req); err != nil {
		bean.Response.Param(c, err)
		return
	}
	bean.Response.OkData(c, svr.DailyLimitList(req))
}

// DailyLimitRelease 解除/恢复某用户当日的全局限速。
func DailyLimitRelease(c *gin.Context) {
	var req service.DailyLimitReleaseReq
	if err := c.ShouldBindJSON(&req); err != nil {
		bean.Response.Param(c, err)
		return
	}
	if err := svr.DailyLimitRelease(req); err != nil {
		bean.Response.Fail(c, err.Error())
		return
	}
	bean.Response.Ok(c)
}
