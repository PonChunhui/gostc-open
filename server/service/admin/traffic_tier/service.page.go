package service

import (
	"time"

	"gorm.io/gen"
	"server/pkg/bean"
	"server/repository"
	catalog "server/service/common/traffic"
)

type PageReq struct {
	bean.PageParam
	Status int `json:"status"`
}

type Item struct {
	Code       string `json:"code"`
	IndexValue int    `json:"indexValue"`
	GB         int    `json:"gb"`
	Price      string `json:"price"`
	Status     int    `json:"status"`
	Remark     string `json:"remark"`
	CreatedAt  string `json:"createdAt"`
}

type PageResp struct {
	List      []Item `json:"list"`
	Total     int64  `json:"total"`
	ValidDays int    `json:"validDays"` // 有效期（站点配置 traffic.valid-days）
}

func (service *service) Page(req PageReq) PageResp {
	db, _, _ := repository.Get("")
	var where []gen.Condition
	if req.Status > 0 {
		where = append(where, db.SystemTrafficTier.Status.Eq(req.Status))
	}
	tiers, total, _ := db.SystemTrafficTier.Where(where...).Order(db.SystemTrafficTier.IndexValue.Asc(), db.SystemTrafficTier.Id.Desc()).FindByPage(req.GetOffset(), req.GetLimit())
	resp := PageResp{List: []Item{}, Total: total, ValidDays: catalog.ValidDays()}
	for _, t := range tiers {
		resp.List = append(resp.List, Item{
			Code:       t.Code,
			IndexValue: t.IndexValue,
			GB:         t.GB,
			Price:      t.Price.String(),
			Status:     t.Status,
			Remark:     t.Remark,
			CreatedAt:  t.CreatedAt.Format(time.DateTime),
		})
	}
	return resp
}
