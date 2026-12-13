package service

import (
	"time"

	"server/pkg/jwt"
	"server/repository"
	catalog "server/service/common/traffic"
	"server/service/common/user_group"
)

type PackItem struct {
	ID    string `json:"id"`
	GB    int    `json:"gb"`
	Price string `json:"price"` // 元；积分 1:1
}

type ActivePack struct {
	GB     int    `json:"gb"`
	ExpAt  string `json:"expAt"`
	Source string `json:"source"`
}

type ListResp struct {
	Packs     []PackItem   `json:"packs"`
	Active    []ActivePack `json:"active"`
	ActiveGB  int          `json:"activeGB"`
	ValidDays int          `json:"validDays"`
}

// List 流量包档位（配置）+ 用户未到期包。
func (s *service) List(claims jwt.Claims) ListResp {
	db, _, _ := repository.Get("")
	resp := ListResp{
		Packs:     []PackItem{},
		Active:    []ActivePack{},
		ValidDays: catalog.ValidDays(),
	}
	for _, t := range catalog.List(db) {
		resp.Packs = append(resp.Packs, PackItem{ID: t.ID, GB: t.GB, Price: t.Price.String()})
	}
	packs, _ := db.SystemTrafficPack.Where(
		db.SystemTrafficPack.UserCode.Eq(claims.Code),
		db.SystemTrafficPack.ExpAt.Gt(time.Now().Unix()),
	).Order(db.SystemTrafficPack.ExpAt.Asc()).Find()
	for _, p := range packs {
		resp.Active = append(resp.Active, ActivePack{
			GB:     p.GB,
			ExpAt:  time.Unix(p.ExpAt, 0).Format(time.DateTime),
			Source: p.Source,
		})
	}
	resp.ActiveGB = user_group.ActivePackGB(db, claims.Code)
	return resp
}
