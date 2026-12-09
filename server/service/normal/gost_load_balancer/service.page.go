package service

import (
	"server/pkg/bean"
	"server/pkg/jwt"
	"server/pkg/utils"
	"server/repository"
	cache2 "server/repository/cache"
	"server/repository/query"
	"time"
)

type PageReq struct {
	bean.PageParam
	Name string `json:"name"`
	Type string `json:"type"`
}

type Item struct {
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
	Enable      int      `json:"enable"`
	Remark      string   `json:"remark"`
	MemberCount int      `json:"memberCount"`
	CreatedAt   string   `json:"createdAt"`
	UpdatedAt   string   `json:"updatedAt"`
}

func (service *service) Page(claims jwt.Claims, req PageReq) (list []Item, total int64) {
	db, _, _ := repository.Get("")
	g := db.GostLoadBalancerGroup.Where(db.GostLoadBalancerGroup.UserCode.Eq(claims.Code))
	if req.Name != "" {
		g = g.Where(db.GostLoadBalancerGroup.Name.Like("%" + req.Name + "%"))
	}
	if req.Type != "" {
		g = g.Where(db.GostLoadBalancerGroup.Type.Eq(req.Type))
	}
	groups, total, _ := g.Preload(db.GostLoadBalancerGroup.Node).Order(db.GostLoadBalancerGroup.Id.Desc()).FindByPage(req.GetOffset(), req.GetLimit())
	for _, group := range groups {
		list = append(list, Item{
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
			Enable:      group.Enable,
			Remark:      group.Remark,
			MemberCount: countMembers(db, group.Code),
			CreatedAt:   group.CreatedAt.Format(time.DateTime),
			UpdatedAt:   group.UpdatedAt.Format(time.DateTime),
		})
	}
	return list, total
}

// countMembers 统计组内成员隧道数（端口转发 + 域名解析）。
func countMembers(db *query.Query, groupCode string) int {
	if groupCode == "" {
		return 0
	}
	fc, _ := db.GostClientForward.Where(db.GostClientForward.LoadBalancerGroupCode.Eq(groupCode)).Count()
	hc, _ := db.GostClientHost.Where(db.GostClientHost.LoadBalancerGroupCode.Eq(groupCode)).Count()
	return int(fc + hc)
}
