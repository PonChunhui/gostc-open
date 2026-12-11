package service

import (
	"server/pkg/jwt"
	"server/service/common/cfgverify"
)

type VerifyReq struct {
	Type    string `binding:"required" json:"type" label:"配置类型"`
	Content string `binding:"required" json:"content" label:"配置内容"`
}

// Verify 配置隧道下发前静态校验（纯静态、无副作用；featuregate 隔离见 cfgverify 包注释）。
func (service *service) Verify(claims jwt.Claims, req VerifyReq) cfgverify.Result {
	return cfgverify.Verify(req.Type, req.Content)
}