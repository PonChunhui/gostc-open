package service

import (
	"errors"
	"fmt"
	"server/pkg/jwt"
	"server/pkg/utils"
	"server/repository"
	"server/service/common/node_port"
)

type SshCommandReq struct {
	Code string `binding:"required" json:"code" label:"隧道编号"`
	Port string `binding:"required" json:"port" label:"远程端口"`
}

type SshCommandResp struct {
	Command     string `json:"command"`
	NodeAddress string `json:"nodeAddress"`
	SshPort     int    `json:"sshPort"`
	RemotePort  string `json:"remotePort"`
	ProxyName   string `json:"proxyName"`
}

// SshCommand 为端口转发隧道生成免 frpc 的 SSH 反向隧道命令（frp SSH Tunnel Gateway）。
// 授权链：SSH 层免密 → frp 核心校验 --token=节点Code → Login 插件放行 ssh-tunnel →
// NewProxy 插件校验代理名 <隧道Code>_ 前缀 + --metadatas 凭据 + 过期/配额。
// 远程端口仅做生成时空闲校验，不做预留：SSH 代理是临时的，断开即释放，
// 若运行时端口被占用 frps 会拒绝该代理。
func (service *service) SshCommand(claims jwt.Claims, req SshCommandReq) (resp SshCommandResp, err error) {
	db, _, _ := repository.Get("")

	forward, _ := db.GostClientForward.Preload(db.GostClientForward.Node).Where(
		db.GostClientForward.Code.Eq(req.Code),
		db.GostClientForward.UserCode.Eq(claims.Code),
	).First()
	if forward == nil {
		return resp, errors.New("隧道不存在")
	}
	if forward.Enable != 1 {
		return resp, errors.New("隧道已停用，请先启用")
	}

	node := forward.Node
	if node.Code == "" {
		return resp, errors.New("节点错误")
	}
	if node.SshGateway != 1 || node.SshPort <= 0 {
		return resp, errors.New("该节点未开启SSH隧道")
	}

	if !utils.ValidatePort(req.Port) {
		return resp, errors.New("远程端口格式错误")
	}
	if !node_port.ValidPort(node.Code, req.Port, false) {
		return resp, errors.New("端口已被占用或不在节点可用端口范围")
	}

	auth, _ := db.GostAuth.Where(db.GostAuth.TunnelCode.Eq(forward.Code)).First()
	if auth == nil {
		return resp, errors.New("隧道授权信息缺失")
	}

	host, _ := node.GetAddress()
	if host == "" {
		return resp, errors.New("节点地址错误")
	}

	proxyName := forward.Code + "_ssh"
	command := fmt.Sprintf(
		"ssh -R :%s:%s:%s v0@%s -p %d tcp --remote_port %s --proxy_name %s --metadatas user=%s,password=%s --token %s",
		req.Port, forward.TargetIp, forward.TargetPort,
		host, node.SshPort,
		req.Port, proxyName,
		auth.User, auth.Password, node.Code,
	)
	return SshCommandResp{
		Command:     command,
		NodeAddress: host,
		SshPort:     node.SshPort,
		RemotePort:  req.Port,
		ProxyName:   proxyName,
	}, nil
}
