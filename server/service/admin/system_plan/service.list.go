package service

import (
	"gorm.io/gen"
	"server/repository"
)

type ListReq struct {
	Name string `json:"name"`
}

type ListItem struct {
	Code         string `json:"code"`
	Name         string `json:"name"`
	GroupCode    string `json:"groupCode"`
	Price        string `json:"price"`
	DurationDays int    `json:"durationDays"`
}

func (service *service) List(req ListReq) (list []ListItem) {
	db, _, _ := repository.Get("")
	var where []gen.Condition
	if req.Name != "" {
		where = append(where, db.SystemPlan.Name.Like("%"+req.Name+"%"))
	}
	plans, _ := db.SystemPlan.Where(where...).Order(db.SystemPlan.IndexValue.Asc(), db.SystemPlan.Id.Desc()).Find()
	for _, plan := range plans {
		list = append(list, ListItem{
			Code:         plan.Code,
			Name:         plan.Name,
			GroupCode:    plan.GroupCode,
			Price:        plan.Price.String(),
			DurationDays: plan.DurationDays,
		})
	}
	return list
}
