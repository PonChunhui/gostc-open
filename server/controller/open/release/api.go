package release

import (
	"github.com/gin-gonic/gin"
	"server/pkg/bean"
	"server/service/open/release"
)

var svr = service.Service

// Publish 发布上报：CI 流水线按清单 upsert 下载配置与客户端版本（API Key 鉴权）。
func Publish(c *gin.Context) {
	var req service.Manifest
	if err := c.ShouldBindJSON(&req); err != nil {
		bean.Response.Param(c, err)
		return
	}
	result, err := svr.Publish(req)
	if err != nil {
		bean.Response.Fail(c, err.Error())
		return
	}
	bean.Response.OkData(c, result)
}

// Preview 发布预演：只读返回将新增/更新的条目。
func Preview(c *gin.Context) {
	var req service.Manifest
	if err := c.ShouldBindJSON(&req); err != nil {
		bean.Response.Param(c, err)
		return
	}
	result, err := svr.Preview(req)
	if err != nil {
		bean.Response.Fail(c, err.Error())
		return
	}
	bean.Response.OkData(c, result)
}
