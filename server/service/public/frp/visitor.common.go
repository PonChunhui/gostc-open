package service

import (
	v1 "github.com/fatedier/frp/pkg/config/v1"
	"server/model"
	"server/service/common/frpwire"
)

type TunnelConfig struct {
	Common v1.ClientCommonConfig
	STCP   v1.STCPVisitorConfig
	SUDP   v1.SUDPVisitorConfig
}

type P2PConfig struct {
	Common v1.ClientCommonConfig
	XTCP   v1.XTCPVisitorConfig
	STCP   v1.STCPVisitorConfig
}

// visitorCommon R1：visitor（私有隧道/P2P 访问端）公共配置，tunnel/p2p 共用。
// 与托管侧 generateServerCommonCfg 共享 frpwire 注入（WireProtocol/TLS），
// 但**不注入 ClientID**（B1）：frps 对显式 ClientID 强制唯一，多访客共用同一
// 隧道凭据、各自独立 runID，静态 ClientID 会互斥拒绝；留空时 frps 以 runID
// 兜底且不强制唯一，多访客可并发接入，归因靠 metas。详见 frpwire 包注释。
func visitorCommon(node model.GostNode, auth model.GostAuth) v1.ClientCommonConfig {
	serverAddr, serverPort := node.GetAddress()
	common := v1.ClientCommonConfig{
		Auth: v1.AuthClientConfig{
			Token: node.Code,
		},
		ServerAddr: serverAddr,
		ServerPort: serverPort,
		Transport: v1.ClientTransportConfig{
			Protocol: node.Protocol,
		},
		Metadatas: map[string]string{
			"user":     auth.User,
			"password": auth.Password,
		},
		LoginFailExit: new(bool),
	}
	frpwire.ApplyWireTLS(&common.Transport, node.WireProtocol)
	return common
}
