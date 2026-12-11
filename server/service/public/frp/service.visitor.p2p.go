package service

import (
	"errors"
	v1 "github.com/fatedier/frp/pkg/config/v1"
	"server/global"
	"server/model"
	"server/repository"
	"server/service/common/ban"
)

func (s *service) VisitorP2P(key string) (P2PConfig, error) {
	db, _, _ := repository.Get("")
	p2p, err := db.GostClientP2P.Preload(db.GostClientP2P.Node).Where(db.GostClientP2P.VKey.Eq(key)).First()
	if err != nil {
		return P2PConfig{}, err
	}
	if p2p.Status == model.STATUS_BANNED || ban.UserBanned(p2p.UserCode) {
		return P2PConfig{}, errors.New("banned")
	}

	auth, err := db.GostAuth.Where(db.GostAuth.TunnelCode.Eq(p2p.Code)).First()
	if auth == nil {
		if err == nil {
			err = errors.New("p2p auth not found")
		}
		return P2PConfig{}, err
	}

	// R1：共享 visitorCommon（WireProtocol/TLS 对齐托管侧；不注入 ClientID，B1）。
	common := visitorCommon(p2p.Node, *auth)
	common.NatHoleSTUNServer = global.Config.P2PStunServer
	result := P2PConfig{
		Common: common,
		STCP: v1.STCPVisitorConfig{
			VisitorBaseConfig: v1.VisitorBaseConfig{
				Name: p2p.Code + "_visitorp2pstcp",
				Type: "stcp",
				Transport: v1.VisitorTransport{
					UseEncryption:  true,
					UseCompression: true,
				},
				SecretKey:  p2p.VKey,
				ServerName: p2p.Code + "_p2pstcp",
			},
		},
		XTCP: v1.XTCPVisitorConfig{
			VisitorBaseConfig: v1.VisitorBaseConfig{
				Name: p2p.Code + "_visitorp2pxtcp",
				Type: "xtcp",
				Transport: v1.VisitorTransport{
					UseEncryption:  true,
					UseCompression: true,
				},
				SecretKey:  p2p.VKey,
				ServerName: p2p.Code + "_p2pxtcp",
			},
			KeepTunnelOpen:    true,
			MaxRetriesAnHour:  60,
			MinRetryInterval:  60,
			FallbackTo:        p2p.Code + "_visitorp2pstcp",
			FallbackTimeoutMs: 1500,
		},
	}

	// 判断是否需要中继
	if p2p.Forward != 1 || p2p.Node.P2PDisableForward == 1 {
		result.STCP = v1.STCPVisitorConfig{}
		result.XTCP.FallbackTo = ""
	}
	return result, nil
}
