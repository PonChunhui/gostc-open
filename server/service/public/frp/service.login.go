package service

import (
	"errors"
	"server/model"
	cache2 "server/repository/cache"
	"server/service/common/ban"
	"time"
)

// {"version":"0.1.0","op":"Login","content":{"version":"0.63.0","os":"windows","arch":"amd64","privilege_key":"2932ca6e85efa28d5913b4260dd0049b","timestamp":1749310313,"metas":{"password":"2l5y63jh3r","user":"5gzxwh2ntg"},"client_spec":{},"pool_count":1,"client_address":"127.0.0.1:8145"}}

type LoginReq struct {
	Version string `json:"version"`
	Op      string `json:"op"`
	Content struct {
		Version      string `json:"version"`
		Os           string `json:"os"`
		Arch         string `json:"arch"`
		PrivilegeKey string `json:"privilege_key"`
		Timestamp    int    `json:"timestamp"`
		Metas        struct {
			Password string `json:"password"`
			User     string `json:"user"`
		} `json:"metas"`
		ClientSpec struct {
			Type string `json:"type"`
		} `json:"client_spec"`
		PoolCount     int    `json:"pool_count"`
		ClientAddress string `json:"client_address"`
	} `json:"content"`
}

func (s *service) Login(req LoginReq) (any, error) {
	// G：SSH 隧道网关的虚拟客户端（client_spec.type=ssh-tunnel）无法携带客户端级
	// metas（frp SSH 模式不注册 --meta flag）。其准入由两道既有闸门保证：
	//  1. frps 核心强制 token 校验（未配 authorizedKeysFile → NoClientAuth，token=节点 Code）；
	//  2. NewProxy 插件按 --metadatas 凭据 + 代理名 <隧道Code>_ 前缀校验隧道归属/过期/封禁/配额。
	// 故此处对 ssh-tunnel 直接放行，普通客户端仍走 metas 凭据校验。
	if req.Content.ClientSpec.Type == "ssh-tunnel" {
		return nil, nil
	}
	now := time.Now()
	code := cache2.GetGostAuth(req.Content.Metas.User, req.Content.Metas.Password)
	if code == "" {
		return nil, errors.New("unauthorized")
	}
	result := cache2.GetTunnelInfo(code)
	if result.Code == "" || (result.ExpAt < now.Unix() && result.ChargingTye == model.GOST_CONFIG_CHARGING_CUCLE_DAY) {
		return nil, errors.New("expired")
	}
	if ban.TunnelBanned(result.Code) || ban.UserBanned(result.UserCode) {
		return nil, errors.New("banned")
	}
	return nil, nil
}
