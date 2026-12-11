package service

import (
	"errors"
	v1 "github.com/fatedier/frp/pkg/config/v1"
	"server/model"
	"server/repository"
	"server/service/common/ban"
)

func (s *service) VisitorTunnel(key string) (TunnelConfig, error) {
	db, _, _ := repository.Get("")
	tunnel, err := db.GostClientTunnel.Preload(db.GostClientTunnel.Node).Where(db.GostClientTunnel.VKey.Eq(key)).First()
	if err != nil {
		return TunnelConfig{}, err
	}
	if tunnel.Status == model.STATUS_BANNED || ban.UserBanned(tunnel.UserCode) {
		return TunnelConfig{}, errors.New("banned")
	}

	auth, err := db.GostAuth.Where(db.GostAuth.TunnelCode.Eq(tunnel.Code)).First()
	if auth == nil {
		if err == nil {
			err = errors.New("tunnel auth not found")
		}
		return TunnelConfig{}, err
	}

	return TunnelConfig{
		// R1：共享 visitorCommon（WireProtocol/TLS 对齐托管侧；不注入 ClientID，B1）。
		Common: visitorCommon(tunnel.Node, *auth),
		STCP: v1.STCPVisitorConfig{
			VisitorBaseConfig: v1.VisitorBaseConfig{
				Name: tunnel.Code + "_visitorstcp",
				Type: "stcp",
				Transport: v1.VisitorTransport{
					UseEncryption:  true,
					UseCompression: true,
				},
				SecretKey:  tunnel.VKey + "_stcp",
				ServerName: tunnel.Code + "_stcp",
			},
		},
		SUDP: v1.SUDPVisitorConfig{
			VisitorBaseConfig: v1.VisitorBaseConfig{
				Name: tunnel.Code + "_visitorsudp",
				Type: "sudp",
				Transport: v1.VisitorTransport{
					UseEncryption:  true,
					UseCompression: true,
				},
				SecretKey:  tunnel.VKey + "_sudp",
				ServerName: tunnel.Code + "_sudp",
			},
		},
	}, nil
}
