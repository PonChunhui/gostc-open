package service

import (
	"server/model"
	"server/pkg/jwt"
	"server/repository"
	paycommon "server/service/common/pay"
)

// OptionsResp 充值页初始化数据：余额、可用渠道、上架套餐商品、预设金额。
type OptionsResp struct {
	Balance   string     `json:"balance"`
	Providers []string   `json:"providers"`
	Plans     []PlanItem `json:"plans"`
	Presets   []int      `json:"presets"`
}

type PlanItem struct {
	Code         string `json:"code"`
	Name         string `json:"name"`
	GroupCode    string `json:"groupCode"`
	GroupName    string `json:"groupName"`
	Price        string `json:"price"`
	DurationDays int    `json:"durationDays"` // 0=永久
	Remark       string `json:"remark"`
}

func (s *service) Options(claims jwt.Claims) OptionsResp {
	db, _, _ := repository.Get("")
	resp := OptionsResp{
		Providers: paycommon.ListAvailable(),
		Plans:     []PlanItem{},
		Presets:   []int{10, 50, 100, 500},
	}
	if resp.Providers == nil {
		resp.Providers = []string{}
	}
	if user, _ := db.SystemUser.Where(db.SystemUser.Code.Eq(claims.Code)).First(); user != nil {
		resp.Balance = user.Amount.String()
	}
	plans, _ := db.SystemPlan.Where(db.SystemPlan.Status.Eq(model.PLAN_STATUS_ON)).
		Order(db.SystemPlan.IndexValue.Asc(), db.SystemPlan.Id.Desc()).Find()
	for _, p := range plans {
		item := PlanItem{
			Code:         p.Code,
			Name:         p.Name,
			GroupCode:    p.GroupCode,
			Price:        p.Price.String(),
			DurationDays: p.DurationDays,
			Remark:       p.Remark,
		}
		if group, _ := db.SystemUserGroup.Where(db.SystemUserGroup.Code.Eq(p.GroupCode)).First(); group != nil {
			item.GroupName = group.Name
		}
		resp.Plans = append(resp.Plans, item)
	}
	return resp
}
