package service

import (
	"errors"

	"server/global"
	"server/pkg/jwt"
	"server/repository"
)

// 默认 STUN 服务器展示列表（仅在面板未配置自建STUN时展示）。
var defaultStunServers = []string{
	"stun.qq.com:3478",
	"stun.miwifi.com:3478",
	"stun.chat.bilibili.com:3478",
}

type NatCheckReq struct {
	Code    string `json:"code" binding:"required"`
	NatType string `json:"natType"` // 客户端探测后上报：EasyNAT / SymmetricNAT / 空(未知)
}

type NatCheckResp struct {
	StunServers   []string `json:"stunServers"`
	NatType       string   `json:"natType"`
	DirectAdvice  string   `json:"directAdvice"`
	RelayFallback bool     `json:"relayFallback"`
	RelayBytes    int64    `json:"relayBytes"`
}

// NatCheck 返回 NAT 预检所需 STUN 服务器与直连建议；客户端上报 NatType 时记录。
// STUN 不可达时 NatType 为空，标记未知但不阻塞隧道使用（中继保底）。
func (service *service) NatCheck(claims jwt.Claims, req NatCheckReq) (NatCheckResp, error) {
	db, _, _ := repository.Get("")
	p2p, err := db.GostClientP2P.Preload(db.GostClientP2P.Node).Where(
		db.GostClientP2P.Code.Eq(req.Code),
		db.GostClientP2P.UserCode.Eq(claims.Code),
	).First()
	if err != nil {
		return NatCheckResp{}, errors.New("隧道不存在")
	}

	natType := p2p.NatType
	if req.NatType != "" {
		switch req.NatType {
		case "EasyNAT", "SymmetricNAT", "Unknown":
			natType = req.NatType
			p2p.NatType = natType
			_ = db.GostClientP2P.Save(p2p)
		default:
			return NatCheckResp{}, errors.New("NAT类型无效")
		}
	}

	// 展示实际下发给客户端的STUN地址；未配置自建STUN时回退到默认展示列表。
	stunServers := defaultStunServers
	if global.Config.P2PStunServer != "" {
		stunServers = []string{global.Config.P2PStunServer}
	}

	// 中继保底真实可用性：隧道开启中继 且 节点未禁用P2P中继。
	relayFallback := p2p.Forward == 1 && p2p.Node.P2PDisableForward != 1

	resp := NatCheckResp{
		StunServers:   stunServers,
		NatType:       natType,
		RelayFallback: relayFallback,
		RelayBytes:    p2p.RelayBytes,
	}
	switch natType {
	case "EasyNAT":
		resp.DirectAdvice = "锥形NAT，直连打洞成功率高，优先尝试XTCP直连。"
	case "SymmetricNAT":
		resp.DirectAdvice = "对称NAT，直连打洞困难，建议启用STCP中继保证连通。"
	default:
		resp.DirectAdvice = "NAT类型未知（STUN不可达或未探测），不阻塞使用，中继保底连通。"
	}
	if !relayFallback {
		resp.DirectAdvice += "（注意：当前未启用中继保底，直连失败将无法连通。）"
	}
	return resp, nil
}
