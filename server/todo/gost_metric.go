package todo

import (
	"server/global"
	"server/model"
)

// gostMetric 清理 gost_metric 上旧版本遗留的冗余单列索引。
// 组合索引 idx_gost_metric_query(origin_kind, origin_code, metric, ts) 已覆盖全部查询面，
// origin_kind/origin_code/metric 三个单列索引只会放大高频写入的索引维护成本。
// 幂等：AutoMigrate 不会删除已存在的索引，这里补删；删过后 HasIndex 为 false 直接跳过。
func gostMetric() {
	m := global.DB.GetDB().Migrator()
	for _, idx := range []string{
		"idx_gost_metric_origin_kind",
		"idx_gost_metric_origin_code",
		"idx_gost_metric_metric",
	} {
		if m.HasIndex(&model.GostMetric{}, idx) {
			_ = m.DropIndex(&model.GostMetric{}, idx)
		}
	}
}
