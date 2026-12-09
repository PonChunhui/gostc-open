package review

import (
	"server/model"
	"server/pkg/bean"
	"server/service/open/review"

	"github.com/gin-gonic/gin"
)

var svr = service.Service

// Config 审查器拉取配置（契约 PRD §11.2）。
func Config(c *gin.Context) {
	cfg := c.MustGet("reviewConfig").(*model.SystemReviewConfig)
	bean.Response.OkData(c, gin.H{
		"keywords": cfg.GetKeywords(),
		"action":   cfg.Action,
		"enable":   cfg.Enable,
		"version":  cfg.UpdatedAt.UnixNano(),
	})
}

// Hit 审查器上报聚合命中。
func Hit(c *gin.Context) {
	var req service.HitReq
	if err := c.ShouldBindJSON(&req); err != nil {
		bean.Response.Param(c, err)
		return
	}
	cfg := c.MustGet("reviewConfig").(*model.SystemReviewConfig)
	if err := svr.HandleHit(cfg, req); err != nil {
		bean.Response.Fail(c, err.Error())
		return
	}
	bean.Response.Ok(c)
}
