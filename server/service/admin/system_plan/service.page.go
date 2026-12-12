package service

import (
	"time"

	"gorm.io/gen"
	"server/pkg/bean"
	"server/repository"
)

type PageReq struct {
	bean.PageParam
	Name      string `json:"name"`
	GroupCode string `json:"groupCode"`
	Status    int    `json:"status"`
}

type Item struct {
	Code         string `json:"code"`
	IndexValue   int    `json:"indexValue"`
	Name         string `json:"name"`
	GroupCode    string `json:"groupCode"`
	GroupName    string `json:"groupName"`
	Price        string `json:"price"`
	DurationDays int    `json:"durationDays"`
	Status       int    `json:"status"`
	Remark       string `json:"remark"`
	CreatedAt    string `json:"createdAt"`
}

func (service *service) Page(req PageReq) (list []Item, total int64) {
	db, _, _ := repository.Get("")
	var where []gen.Condition
	if req.Name != "" {
		where = append(where, db.SystemPlan.Name.Like("%"+req.Name+"%"))
	}
	if req.GroupCode != "" {
		where = append(where, db.SystemPlan.GroupCode.Eq(req.GroupCode))
	}
	if req.Status > 0 {
		where = append(where, db.SystemPlan.Status.Eq(req.Status))
	}
	plans, total, _ := db.SystemPlan.Where(where...).Order(db.SystemPlan.IndexValue.Asc(), db.SystemPlan.Id.Desc()).FindByPage(req.GetOffset(), req.GetLimit())
	for _, plan := range plans {
		var groupName string
		if group, _ := db.SystemUserGroup.Where(db.SystemUserGroup.Code.Eq(plan.GroupCode)).First(); group != nil {
			groupName = group.Name
		}
		list = append(list, Item{
			Code:         plan.Code,
			IndexValue:   plan.IndexValue,
			Name:         plan.Name,
			GroupCode:    plan.GroupCode,
			GroupName:    groupName,
			Price:        plan.Price.String(),
			DurationDays: plan.DurationDays,
			Status:       plan.Status,
			Remark:       plan.Remark,
			CreatedAt:    plan.CreatedAt.Format(time.DateTime),
		})
	}
	return list, total
}
