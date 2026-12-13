package service

import (
	"errors"
	"server/pkg/jwt"
	"server/repository"
	"server/service/common/warn_msg"
	"server/service/engine"
)

type ExportFrpcReq struct {
	Code string `binding:"required" json:"code" label:"隧道编号"`
}

type ExportFrpcResp struct {
	Content     string `json:"content"`
	Filename    string `json:"filename"`
	NodeAddress string `json:"nodeAddress"`
}

// ExportFrpc 生成可直接配合 frpc 官方客户端使用的 frpc.toml（托管侧配置）。
func (service *service) ExportFrpc(claims jwt.Claims, req ExportFrpcReq) (resp ExportFrpcResp, err error) {
	db, _, _ := repository.Get("")
	forward, _ := db.GostClientForward.Preload(db.GostClientForward.Node).Where(
		db.GostClientForward.Code.Eq(req.Code),
		db.GostClientForward.UserCode.Eq(claims.Code),
	).First()
	if forward == nil {
		return resp, errors.New("隧道不存在")
	}
	if msg := warn_msg.GetForwardWarnMsg(*forward); msg != "" {
		return resp, errors.New(msg)
	}
	if forward.Node.Code == "" {
		return resp, errors.New("节点错误")
	}
	auth, _ := db.GostAuth.Where(db.GostAuth.TunnelCode.Eq(forward.Code)).First()
	if auth == nil {
		return resp, errors.New("隧道授权信息缺失")
	}
	host, _ := forward.Node.GetAddress()
	if host == "" {
		return resp, errors.New("节点地址错误")
	}
	content, err := engine.ExportForwardFrpc(db, *forward, *auth)
	if err != nil {
		return resp, err
	}
	return ExportFrpcResp{Content: content, Filename: "frpc-" + forward.Code + ".toml", NodeAddress: host}, nil
}
