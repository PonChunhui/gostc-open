package service

import (
	"errors"
	"net"
	"server/model"
	cache2 "server/repository/cache"
	"server/service/common/ban"
	"server/service/common/tunnel_quota"
	"server/service/common/user_group"
	"strings"
	"time"
)

// {"version":"0.1.0","op":"NewUserConn","content":{"user":{"user":"","metas":{"password":"2l5y63jh3r","user":"5gzxwh2ntg"},"run_id":"ade0a11d3c56d017"},"proxy_name":"bfe50ee4-72b7-495e-84a3-fe43b0a49321_proxy", "proxy_type":"tcp","remote_addr":"127.0.0.1:8151"}}
type NewUserConnReq struct {
	Version string `json:"version"`
	Op      string `json:"op"`
	Content struct {
		User struct {
			User  string `json:"user"`
			Metas struct {
				Password string `json:"password"`
				User     string `json:"user"`
			} `json:"metas"`
			RunId string `json:"run_id"`
		} `json:"user"`
		ProxyName  string `json:"proxy_name"`
		ProxyType  string `json:"proxy_type"`
		RemoteAddr string `json:"remote_addr"`
	} `json:"content"`
}

func (s *service) NewUserConn(req NewUserConnReq) (any, error) {
	now := time.Now()
	reqCode := strings.Split(req.Content.ProxyName, "_")[0]
	tunnelCode := cache2.GetGostAuth(req.Content.User.Metas.User, req.Content.User.Metas.Password)
	if tunnelCode == "" || reqCode != tunnelCode {
		// G：SSH 网关虚拟客户端没有客户端级 metas，回退到 NewProxy 记录的
		// 会话映射，且代理名前缀必须与该会话注册的隧道一致。
		if req.Content.User.Metas.User == "" && req.Content.User.Metas.Password == "" {
			tunnelCode = cache2.GetSshRunTunnel(req.Content.User.RunId)
		}
		if tunnelCode == "" || reqCode != tunnelCode {
			return nil, errors.New("unauthorized")
		}
	}
	result := cache2.GetTunnelInfo(tunnelCode)
	if result.Code == "" || (result.ExpAt < now.Unix() && result.ChargingTye == model.GOST_CONFIG_CHARGING_CUCLE_DAY) {
		return nil, errors.New("expired")
	}
	if ban.TunnelBanned(result.Code) || ban.UserBanned(result.UserCode) {
		return nil, errors.New("banned")
	}
	nodeInfo := cache2.GetNodeInfo(result.NodeCode)
	if nodeInfo.LimitResetIndex != 0 && nodeInfo.LimitTotal > 0 {
		var obsUseTotal int64
		obsLimit := cache2.GetNodeObsLimit(nodeInfo.Code)
		obsInfo := cache2.GetTunnelObs(now.Format(time.DateOnly), result.Code)
		switch nodeInfo.LimitKind {
		case model.GOST_NODE_LIMIT_KIND_ALL:
			obsUseTotal += obsInfo.InputBytes + obsInfo.OutputBytes + obsLimit.InputBytes + obsLimit.OutputBytes
		case model.GOST_NODE_LIMIT_KIND_INPUT:
			obsUseTotal += obsInfo.InputBytes + obsLimit.InputBytes
		case model.GOST_NODE_LIMIT_KIND_OUTPUT:
			obsUseTotal += obsInfo.OutputBytes + obsLimit.OutputBytes
		}
		if obsUseTotal >= int64(nodeInfo.LimitTotal)*1024*1024*1024 {
			return nil, errors.New("insufficient node traffic")
		}
	}
	if tunnel_quota.Exhausted(result.Code, result.LimitTotal) {
		return nil, errors.New("insufficient tunnel traffic")
	}
	if groupLimit := user_group.LimitsCached(result.UserCode); groupLimit.MonthTraffic > 0 && user_group.MonthExhausted(result.UserCode, groupLimit.MonthTraffic) {
		return nil, errors.New("insufficient user traffic")
	}

	ip, _, _ := net.SplitHostPort(req.Content.RemoteAddr)
	if ip == "" {
		return nil, nil
	}
	admissionInfo := cache2.GetAdmissionInfo(tunnelCode)
	if admissionInfo.IsBlackIp(ip) || !admissionInfo.ValidWhiteIp(ip) {
		return nil, errors.New("reject connection")
	}
	// 放行一次用户连接：累加节点周期内新建连接数（指标"连接数"来源）。
	// 客户端上报的瞬时活跃连接数实测恒 0（frp workConn 生命周期语义），故采用周期新建计数。
	go cache2.IncreaseNodeConn(result.NodeCode)
	return nil, nil
}
