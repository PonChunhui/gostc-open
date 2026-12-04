package service

import (
	"server/model"
	"server/pkg/bean"
	"server/pkg/utils"
	"server/repository"
	cache2 "server/repository/cache"
	"server/repository/query"
	"time"
)

type PageReq struct {
	bean.PageParam
	Name     string `json:"name"`
	Type     string `json:"type"`
	NodeCode string `json:"nodeCode"`
	UserCode string `json:"userCode"`
}

type Item struct {
	Code        string   `json:"code"`
	Name        string   `json:"name"`
	Type        string   `json:"type"`
	UserCode    string   `json:"userCode"`
	UserAccount string   `json:"userAccount"`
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
	MemberCount int      `json:"memberCount"`
	CreatedAt   string   `json:"createdAt"`
	UpdatedAt   string   `json:"updatedAt"`
}

func (service *service) Page(req PageReq) (list []Item, total int64) {
	db, _, _ := repository.Get("")
	g := db.GostLoadBalancerGroup
	q := g.Where()
	if req.Name != "" {
		q = q.Where(g.Name.Like("%" + req.Name + "%"))
	}
	if req.Type != "" {
		q = q.Where(g.Type.Eq(req.Type))
	}
	if req.NodeCode != "" {
		q = q.Where(g.NodeCode.Eq(req.NodeCode))
	}
	if req.UserCode != "" {
		q = q.Where(g.UserCode.Eq(req.UserCode))
	}
	groups, total, _ := q.Preload(g.Node).Order(g.Id.Desc()).FindByPage(req.GetOffset(), req.GetLimit())
	accounts := userAccounts(db, groups)
	for _, group := range groups {
		list = append(list, Item{
			Code:        group.Code,
			Name:        group.Name,
			Type:        group.Type,
			UserCode:    group.UserCode,
			UserAccount: accounts[group.UserCode],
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
			MemberCount: countMembers(db, group.Code),
			CreatedAt:   group.CreatedAt.Format(time.DateTime),
			UpdatedAt:   group.UpdatedAt.Format(time.DateTime),
		})
	}
	return list, total
}

func userAccounts(db *query.Query, groups []*model.GostLoadBalancerGroup) map[string]string {
	result := make(map[string]string)
	var codes []string
	for _, group := range groups {
		if group.UserCode != "" {
			codes = append(codes, group.UserCode)
		}
	}
	if len(codes) == 0 {
		return result
	}
	users, _ := db.SystemUser.Where(db.SystemUser.Code.In(codes...)).Find()
	for _, u := range users {
		result[u.Code] = u.Account
	}
	return result
}

func countMembers(db *query.Query, groupCode string) int {
	if groupCode == "" {
		return 0
	}
	fc, _ := db.GostClientForward.Where(db.GostClientForward.LoadBalancerGroupCode.Eq(groupCode)).Count()
	hc, _ := db.GostClientHost.Where(db.GostClientHost.LoadBalancerGroupCode.Eq(groupCode)).Count()
	return int(fc + hc)
}
