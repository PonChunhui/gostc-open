package configs

// Traffic 流量包配置：唯一加购品，档位由配置定义（GB×售价），购买叠加会员月流量额度。
// 留空时使用内置默认档位；积分购买按 1:1 折算（售价元=积分数）。
type Traffic struct {
	Packs     []TrafficPack `yaml:"packs"`
	ValidDays int           `yaml:"valid-days"` // 有效期天数，空=30
}

// TrafficPack 流量包档位。
type TrafficPack struct {
	ID    string `yaml:"id"`    // 档位ID（订单 TargetCode）
	GB    int    `yaml:"gb"`    // 流量GB
	Price string `yaml:"price"` // 售价(元)，积分 1:1
}

// PacksOr 返回配置档位；未配置时返回内置默认档位。
func (t Traffic) PacksOr() []TrafficPack {
	if len(t.Packs) > 0 {
		return t.Packs
	}
	return []TrafficPack{
		{ID: "pack-10gb", GB: 10, Price: "5"},
		{ID: "pack-50gb", GB: 50, Price: "20"},
		{ID: "pack-100gb", GB: 100, Price: "35"},
	}
}

// ValidDaysOr 有效期天数，默认 30。
func (t Traffic) ValidDaysOr() int {
	if t.ValidDays > 0 {
		return t.ValidDays
	}
	return 30
}

// PackByID 按 ID 查档位。
func (t Traffic) PackByID(id string) *TrafficPack {
	for _, p := range t.PacksOr() {
		if p.ID == id {
			return &p
		}
	}
	return nil
}
