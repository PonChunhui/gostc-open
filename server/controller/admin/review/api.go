package review

import (
	"github.com/gin-gonic/gin"
	"server/pkg/bean"
	"server/service/admin/review"
)

var svr = service.Service

func ConfigPage(c *gin.Context) {
	var req service.ConfigPageReq
	if err := c.ShouldBindJSON(&req); err != nil {
		bean.Response.Param(c, err)
		return
	}
	list, total := svr.PageConfig(req)
	bean.Response.OkData(c, bean.NewPage(list, total))
}

func ConfigCreate(c *gin.Context) {
	var req service.ConfigReq
	if err := c.ShouldBindJSON(&req); err != nil {
		bean.Response.Param(c, err)
		return
	}
	code, err := svr.CreateConfig(req)
	if err != nil {
		bean.Response.Fail(c, err.Error())
		return
	}
	bean.Response.OkData(c, gin.H{"code": code})
}

func ConfigUpdate(c *gin.Context) {
	var req service.ConfigReq
	if err := c.ShouldBindJSON(&req); err != nil {
		bean.Response.Param(c, err)
		return
	}
	if err := svr.UpdateConfig(req); err != nil {
		bean.Response.Fail(c, err.Error())
		return
	}
	bean.Response.Ok(c)
}

func ConfigDelete(c *gin.Context) {
	var req struct {
		Code string `json:"code" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		bean.Response.Param(c, err)
		return
	}
	if err := svr.DeleteConfig(req.Code); err != nil {
		bean.Response.Fail(c, err.Error())
		return
	}
	bean.Response.Ok(c)
}

func HitPage(c *gin.Context) {
	var req service.HitPageReq
	if err := c.ShouldBindJSON(&req); err != nil {
		bean.Response.Param(c, err)
		return
	}
	list, total := svr.PageHit(req)
	bean.Response.OkData(c, bean.NewPage(list, total))
}
