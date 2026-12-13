// Package traffic 流量包档位目录：数据库档位优先（后台可管理、即时生效），
// 表空时回落配置文件 traffic.packs / 内置默认。已购包按购买时 GB 快照，不受档位变更影响。
package traffic

import (
	"github.com/shopspring/decimal"
	"server/global"
	"server/model"
	"server/repository/query"
)

// Tier 统一档位视图。
type Tier struct {
	ID    string
	GB    int
	Price decimal.Decimal
}

// List 可购买档位（上架）。DB 有记录即以 DB 为准（全下架=无可购），否则配置兜底。
func List(db *query.Query) []Tier {
	total, _ := db.SystemTrafficTier.Count()
	if total > 0 {
		tiers, _ := db.SystemTrafficTier.Where(db.SystemTrafficTier.Status.Eq(model.TRAFFIC_TIER_STATUS_ON)).
			Order(db.SystemTrafficTier.IndexValue.Asc(), db.SystemTrafficTier.Id.Desc()).Find()
		list := make([]Tier, 0, len(tiers))
		for _, t := range tiers {
			list = append(list, Tier{ID: t.Code, GB: t.GB, Price: t.Price})
		}
		return list
	}
	return configTiers()
}

// Resolve 按 ID 解析可购档位（上架）；不存在/下架返回 nil。
func Resolve(db *query.Query, id string) *Tier {
	total, _ := db.SystemTrafficTier.Count()
	if total > 0 {
		t, _ := db.SystemTrafficTier.Where(
			db.SystemTrafficTier.Code.Eq(id),
			db.SystemTrafficTier.Status.Eq(model.TRAFFIC_TIER_STATUS_ON),
		).First()
		if t == nil {
			return nil
		}
		return &Tier{ID: t.Code, GB: t.GB, Price: t.Price}
	}
	for _, t := range configTiers() {
		if t.ID == id {
			return &t
		}
	}
	return nil
}

// ValidDays 流量包有效期天数（站点配置，默认 30）。
func ValidDays() int {
	return global.Config.Traffic.ValidDaysOr()
}

func configTiers() []Tier {
	list := []Tier{}
	for _, p := range global.Config.Traffic.PacksOr() {
		price, err := decimal.NewFromString(p.Price)
		if err != nil {
			continue
		}
		list = append(list, Tier{ID: p.ID, GB: p.GB, Price: price})
	}
	return list
}

// SeedDefaults 表空时种子内置默认档位（Code 沿用配置 ID，保持订单引用连续）；幂等。
func SeedDefaults(db *query.Query) {
	total, _ := db.SystemTrafficTier.Count()
	if total > 0 {
		return
	}
	defaults := []struct {
		code  string
		gb    int
		price int64
		index int
	}{
		{"pack-10gb", 10, 5, 10},
		{"pack-50gb", 50, 20, 20},
		{"pack-100gb", 100, 35, 30},
	}
	for _, d := range defaults {
		_ = db.SystemTrafficTier.Create(&model.SystemTrafficTier{
			Base:       model.Base{Code: d.code},
			IndexValue: d.index,
			GB:         d.gb,
			Price:      decimal.NewFromInt(d.price),
			Status:     model.TRAFFIC_TIER_STATUS_ON,
		})
	}
}
