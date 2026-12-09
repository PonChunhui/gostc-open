package service

import (
	"errors"
	"fmt"
	"server/model"
	cache2 "server/repository/cache"
	"server/service/common/alert"
	"server/service/common/tunnel_quota"
	"server/service/common/user_group"
	"strings"
	"time"
)

type NewProxyReq struct {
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
		ProxyName          string            `json:"proxy_name"`
		ProxyType          string            `json:"proxy_type"`
		UseEncryption      bool              `json:"use_encryption"`
		UseCompression     bool              `json:"use_compression"`
		BandwidthLimit     string            `json:"bandwidth_limit"`
		BandwidthLimitMode string            `json:"bandwidth_limit_mode"`
		Group              string            `json:"group"`
		GroupKey           string            `json:"group_key"`
		Metas              map[string]string `json:"metas"`
		Annotations        map[string]string `json:"annotations"`
		RemotePort         int               `json:"remote_port"`
		CustomDomains      []string          `json:"custom_domains"`
		SubDomain          string            `json:"subdomain"`
		Locations          []string          `json:"locations"`
		HTTPUser           string            `json:"http_user"`
		HTTPPwd            string            `json:"http_pwd"`
		HostHeaderRewrite  string            `json:"host_header_rewrite"`
		Headers            map[string]string `json:"headers"`
		ResponseHeaders    map[string]string `json:"response_headers"`
		RouteByHTTPUser    string            `json:"route_by_http_user"`
		Sk                 string            `json:"sk"`
		AllowUsers         []string          `json:"allow_users"`
		Multiplexer        string            `json:"multiplexer"`
	} `json:"content"`
}

func (s *service) NewProxy(req NewProxyReq) (any, error) {
	now := time.Now()
	reqCode := strings.Split(req.Content.ProxyName, "_")[0]
	tunnelCode := cache2.GetGostAuth(req.Content.Metas["user"], req.Content.Metas["password"])
	if reqCode != tunnelCode || tunnelCode == "" {
		return nil, errors.New("unauthorized")
	}
	result := cache2.GetTunnelInfo(tunnelCode)
	if result.Code == "" || (result.ExpAt < now.Unix() && result.ChargingTye == model.GOST_CONFIG_CHARGING_CUCLE_DAY) {
		return nil, errors.New("expired")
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
			alert.Dispatch(model.ALERT_EVENT_TRAFFIC_EXHAUST, model.ALERT_TARGET_NODE, result.NodeCode, result.UserCode,
				"节点流量耗尽告警", "节点 "+result.NodeCode+" 流量已耗尽，隧道 "+tunnelCode+" 无法注册")
			return nil, errors.New("insufficient node traffic")
		}
	}
	if tunnel_quota.Exhausted(result.Code, result.LimitTotal) {
		alert.Dispatch(model.ALERT_EVENT_TRAFFIC_EXHAUST, model.ALERT_TARGET_TUNNEL, result.Code, result.UserCode,
			"隧道流量耗尽告警", "隧道 "+tunnelCode+" 流量包已耗尽")
		return nil, errors.New("insufficient tunnel traffic")
	}
	if groupLimit := user_group.LimitsCached(result.UserCode); groupLimit.MonthTraffic > 0 && user_group.MonthExhausted(result.UserCode, groupLimit.MonthTraffic) {
		alert.Dispatch(model.ALERT_EVENT_TRAFFIC_EXHAUST, model.ALERT_TARGET_ALL, result.UserCode, result.UserCode,
			"用户流量耗尽告警", "用户 "+result.UserCode+" 本月流量已耗尽")
		return nil, errors.New("insufficient user traffic")
	}

	req.Content.BandwidthLimit = fmt.Sprintf("%dKB", result.Limiter*128)
	//req.Content.UseCompression = true
	//req.Content.UseEncryption = true
	cache2.SetTunnelRegistered(tunnelCode, true) // 健康监控：标记隧道已在节点注册
	// G：SSH 网关虚拟客户端没有客户端级 metas，记录会话映射供
	// NewUserConn/NewWorkConn 回退鉴权（上方已完成隧道凭据校验）。
	if req.Content.User.Metas.User == "" && req.Content.User.Metas.Password == "" {
		cache2.SetSshRunTunnel(req.Content.User.RunId, tunnelCode)
	}
	return req.Content, nil
}
