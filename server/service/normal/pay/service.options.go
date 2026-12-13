package service

import (
	"strconv"
	"strings"

	"server/model"
	"server/pkg/jwt"
	"server/repository"
	paycommon "server/service/common/pay"
)

// OptionsResp 充值页初始化数据：余额、可用渠道、会员套餐（含权益与时长档位）、预设金额。
type OptionsResp struct {
	Balance   string     `json:"balance"`
	Providers []string   `json:"providers"`
	Plans     []PlanItem `json:"plans"`
	Presets   []int      `json:"presets"`
}

// PlanItem 会员套餐（用户组）+ 内嵌时长价格档位。仅包含有上架档位的套餐（可售卖）。
type PlanItem struct {
	Code         string     `json:"code"` // 会员套餐(用户组)编号
	Name         string     `json:"name"`
	Remark       string     `json:"remark"`
	NodeScope    string     `json:"nodeScope"` // 全部节点 / N 个节点
	TunnelLimit  int        `json:"tunnelLimit"`
	MonthTraffic int        `json:"monthTraffic"`
	Limiter      int        `json:"limiter"`
	RLimiter     int        `json:"rLimiter"`
	ConnRate     int        `json:"connRate"`
	CLimiter     int        `json:"cLimiter"`
	Tiers        []TierItem `json:"tiers"`
}

// TierItem 售卖档位（SystemPlan）：现金价 × 时长。
type TierItem struct {
	Code         string `json:"code"`
	Name         string `json:"name"`
	Price        string `json:"price"`
	DurationDays int    `json:"durationDays"` // 0=永久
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
	groups, _ := db.SystemUserGroup.Order(db.SystemUserGroup.IndexValue.Asc(), db.SystemUserGroup.Id.Desc()).Find()
	for _, g := range groups {
		tiers, _ := db.SystemPlan.Where(
			db.SystemPlan.GroupCode.Eq(g.Code),
			db.SystemPlan.Status.Eq(model.PLAN_STATUS_ON),
		).Order(db.SystemPlan.IndexValue.Asc(), db.SystemPlan.Id.Desc()).Find()
		if len(tiers) == 0 {
			continue // 无上架档位=非售卖套餐（免费组/管理组）
		}
		nodeScope := "全部节点"
		if g.NodeCodes != "" {
			n := len(strings.Split(g.NodeCodes, ","))
			nodeScope = strconv.Itoa(n) + " 个节点"
		}
		item := PlanItem{
			Code:         g.Code,
			Name:         g.Name,
			Remark:       g.Remark,
			NodeScope:    nodeScope,
			TunnelLimit:  g.TunnelLimit,
			MonthTraffic: g.MonthTraffic,
			Limiter:      g.Limiter,
			RLimiter:     g.RLimiter,
			ConnRate:     g.ConnRate,
			CLimiter:     g.CLimiter,
			Tiers:        []TierItem{},
		}
		for _, t := range tiers {
			item.Tiers = append(item.Tiers, TierItem{
				Code:         t.Code,
				Name:         t.Name,
				Price:        t.Price.String(),
				DurationDays: t.DurationDays,
			})
		}
		resp.Plans = append(resp.Plans, item)
	}
	return resp
}
