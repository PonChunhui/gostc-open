package service

import (
	"errors"
	"server/pkg/jwt"
	"server/pkg/utils"
	"server/repository"
	cache2 "server/repository/cache"
)

type DetailReq struct {
	Code string `binding:"required" json:"code"`
}

type Member struct {
	Code         string `json:"code"`
	Kind         string `json:"kind"`
	Name         string `json:"name"`
	TargetIp     string `json:"targetIp"`
	TargetPort   string `json:"targetPort"`
	Port         string `json:"port"`
	Domain       string `json:"domain"`
	ClientCode   string `json:"clientCode"`
	ClientName   string `json:"clientName"`
	ClientOnline int    `json:"clientOnline"`
	Enable       int    `json:"enable"`
	HealthStatus int    `json:"healthStatus"`
	LastError    string `json:"lastError"`
}

type DetailResp struct {
	Code        string   `json:"code"`
	Name        string   `json:"name"`
	Type        string   `json:"type"`
	NodeCode    string   `json:"nodeCode"`
	NodeName    string   `json:"nodeName"`
	NodeAddress string   `json:"nodeAddress"`
	NodeOnline  int      `json:"nodeOnline"`
	Port        string   `json:"port"`
	Domain      string   `json:"domain"`
	Locations   []string `json:"locations"`
	GroupKey    string   `json:"groupKey"`
	Enable      int      `json:"enable"`
	Remark      string   `json:"remark"`
	Members     []Member `json:"members"`
}

func (service *service) Detail(claims jwt.Claims, req DetailReq) (DetailResp, error) {
	db, _, _ := repository.Get("")
	group, _ := db.GostLoadBalancerGroup.Where(
		db.GostLoadBalancerGroup.Code.Eq(req.Code),
		db.GostLoadBalancerGroup.UserCode.Eq(claims.Code),
	).Preload(db.GostLoadBalancerGroup.Node).First()
	if group == nil {
		return DetailResp{}, errors.New("负载均衡组不存在")
	}
	resp := DetailResp{
		Code:        group.Code,
		Name:        group.Name,
		Type:        group.Type,
		NodeCode:    group.NodeCode,
		NodeName:    group.Node.Name,
		NodeAddress: group.Node.Address,
		NodeOnline:  utils.TrinaryOperation(cache2.GetNodeOnline(group.NodeCode), 1, 2),
		Port:        group.Port,
		Domain:      group.Domain,
		Locations:   group.GetLocations(),
		GroupKey:    group.GroupKey,
		Enable:      group.Enable,
		Remark:      group.Remark,
	}
	forwards, _ := db.GostClientForward.Where(db.GostClientForward.LoadBalancerGroupCode.Eq(group.Code)).Preload(db.GostClientForward.Client).Find()
	for _, f := range forwards {
		h := cache2.GetTunnelHealth(f.Code)
		resp.Members = append(resp.Members, Member{
			Code:         f.Code,
			Kind:         "forward",
			Name:         f.Name,
			TargetIp:     f.TargetIp,
			TargetPort:   f.TargetPort,
			Port:         f.Port,
			ClientCode:   f.ClientCode,
			ClientName:   f.Client.Name,
			ClientOnline: utils.TrinaryOperation(cache2.GetClientOnline(f.ClientCode), 1, 2),
			Enable:       f.Enable,
			HealthStatus: h.HealthStatus,
			LastError:    h.LastError,
		})
	}
	hosts, _ := db.GostClientHost.Where(db.GostClientHost.LoadBalancerGroupCode.Eq(group.Code)).Preload(db.GostClientHost.Client).Find()
	for _, h := range hosts {
		health := cache2.GetTunnelHealth(h.Code)
		resp.Members = append(resp.Members, Member{
			Code:         h.Code,
			Kind:         "host",
			Name:         h.Name,
			TargetIp:     h.TargetIp,
			TargetPort:   h.TargetPort,
			Domain:       group.Domain,
			ClientCode:   h.ClientCode,
			ClientName:   h.Client.Name,
			ClientOnline: utils.TrinaryOperation(cache2.GetClientOnline(h.ClientCode), 1, 2),
			Enable:       h.Enable,
			HealthStatus: health.HealthStatus,
			LastError:    health.LastError,
		})
	}
	return resp, nil
}
