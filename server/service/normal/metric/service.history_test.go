package service

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
	"server/global"
	"server/model"
	"server/pkg/memory"
	"server/repository/query"
)

// setupMetricDB 临时 SQLite + 迁移 gost_metric，设置 query 默认库与缓存（历史曲线测试共用）。
func setupMetricDB(t *testing.T) (*query.Query, *gorm.DB) {
	t.Helper()
	dir := t.TempDir()
	raw, err := gorm.Open(sqlite.Open(filepath.Join(dir, "t.db")), &gorm.Config{NamingStrategy: schema.NamingStrategy{SingularTable: true}})
	if err != nil {
		t.Fatal(err)
	}
	if err := raw.AutoMigrate(&model.GostMetric{}); err != nil {
		t.Fatal(err)
	}
	q := query.Use(raw)
	query.SetDefault(raw)
	global.Cache = memory.NewMemory(filepath.Join(dir, "cache.db"), time.Hour)
	global.Logger = zap.NewNop()
	t.Cleanup(func() {
		if sqlDB, err := raw.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return q, raw
}

// TestGostMetricQueryIndex AutoMigrate 应建出覆盖历史查询的组合索引；冗余单列索引不再创建。
func TestGostMetricQueryIndex(t *testing.T) {
	_, raw := setupMetricDB(t)
	m := raw.Migrator()
	if !m.HasIndex(&model.GostMetric{}, "idx_gost_metric_query") {
		t.Fatal("缺少组合索引 idx_gost_metric_query")
	}
	if !m.HasIndex(&model.GostMetric{}, "idx_gost_metric_ts") {
		t.Fatal("缺少 ts 独立索引（按时间清理依赖）")
	}
	for _, idx := range []string{"idx_gost_metric_origin_kind", "idx_gost_metric_origin_code", "idx_gost_metric_metric"} {
		if m.HasIndex(&model.GostMetric{}, idx) {
			t.Fatalf("冗余单列索引 %s 不应再创建", idx)
		}
	}
}

// TestHistoryUsesQueryIndex 无 ANALYZE 统计信息时，历史查询计划也必须命中组合索引且无临时排序。
func TestHistoryUsesQueryIndex(t *testing.T) {
	db, raw := setupMetricDB(t)
	base := time.Now().Unix() - 400000
	rows := make([]*model.GostMetric, 0, 3000)
	for kind := 1; kind <= 3; kind++ {
		for _, metric := range []string{model.METRIC_INPUT_RATE, model.METRIC_OUTPUT_RATE} {
			for i := 0; i < 500; i++ {
				rows = append(rows, &model.GostMetric{OriginKind: kind, OriginCode: "n1", Metric: metric, Value: float64(i), Ts: base + int64(i)})
			}
		}
	}
	if err := db.GostMetric.CreateInBatches(rows, 1000); err != nil {
		t.Fatal(err)
	}
	var plans []struct {
		Detail string `gorm:"column:detail"`
	}
	err := raw.Raw(
		"EXPLAIN QUERY PLAN SELECT * FROM gost_metric WHERE origin_kind=? AND origin_code=? AND metric=? AND ts>=? AND ts<=? ORDER BY ts ASC LIMIT 2000",
		1, "n1", model.METRIC_INPUT_RATE, base, base+499,
	).Scan(&plans).Error
	if err != nil {
		t.Fatal(err)
	}
	var joined strings.Builder
	for _, p := range plans {
		joined.WriteString(p.Detail)
		joined.WriteString("\n")
	}
	plan := joined.String()
	if !strings.Contains(plan, "idx_gost_metric_query") {
		t.Fatalf("查询计划未命中组合索引:\n%s", plan)
	}
	if strings.Contains(plan, "TEMP B-TREE") {
		t.Fatalf("查询计划存在临时排序:\n%s", plan)
	}
}

// TestHistoryRangeOrderLimit 历史查询：范围过滤、升序、Limit 2000、空参数短路。
func TestHistoryRangeOrderLimit(t *testing.T) {
	db, _ := setupMetricDB(t)
	svc := &service{}
	base := time.Now().Unix() - 400000
	rows := make([]*model.GostMetric, 0, 2600)
	for i := 0; i < 2500; i++ {
		rows = append(rows, &model.GostMetric{OriginKind: 1, OriginCode: "n1", Metric: model.METRIC_INPUT_RATE, Value: float64(i), Ts: base + int64(i)})
	}
	// 干扰行：不同 metric / origin_code / origin_kind，均不应出现在结果里
	rows = append(rows,
		&model.GostMetric{OriginKind: 1, OriginCode: "n1", Metric: model.METRIC_OUTPUT_RATE, Value: 9001, Ts: base + 100},
		&model.GostMetric{OriginKind: 1, OriginCode: "n2", Metric: model.METRIC_INPUT_RATE, Value: 9002, Ts: base + 100},
		&model.GostMetric{OriginKind: 2, OriginCode: "n1", Metric: model.METRIC_INPUT_RATE, Value: 9003, Ts: base + 100},
	)
	if err := db.GostMetric.CreateInBatches(rows, 1000); err != nil {
		t.Fatal(err)
	}

	t.Run("范围过滤与升序", func(t *testing.T) {
		got := svc.History(HistoryReq{OriginKind: 1, OriginCode: "n1", Metric: model.METRIC_INPUT_RATE, StartTs: base + 100, EndTs: base + 200})
		if len(got) != 101 {
			t.Fatalf("应返回 101 点, 实得 %d", len(got))
		}
		for i, p := range got {
			if p.Ts != base+100+int64(i) || p.Value != float64(100+i) {
				t.Fatalf("第 %d 点应为 ts=%d value=%d, 实得 %+v", i, base+100+int64(i), 100+i, p)
			}
		}
	})

	t.Run("Limit2000截断", func(t *testing.T) {
		got := svc.History(HistoryReq{OriginKind: 1, OriginCode: "n1", Metric: model.METRIC_INPUT_RATE, StartTs: base, EndTs: base + 2499})
		if len(got) != 2000 {
			t.Fatalf("应截断为 2000 点, 实得 %d", len(got))
		}
		if got[0].Ts != base || got[1999].Ts != base+1999 {
			t.Fatalf("应保留最早的 2000 点, 实得首尾 %+v / %+v", got[0], got[1999])
		}
	})

	t.Run("空参数短路", func(t *testing.T) {
		if got := svc.History(HistoryReq{OriginKind: 1, OriginCode: "", Metric: model.METRIC_INPUT_RATE}); len(got) != 0 {
			t.Fatalf("OriginCode 为空应返回空列表, 实得 %d", len(got))
		}
		if got := svc.History(HistoryReq{OriginKind: 1, OriginCode: "n1", Metric: ""}); len(got) != 0 {
			t.Fatalf("Metric 为空应返回空列表, 实得 %d", len(got))
		}
	})

	t.Run("EndTs钳制到当前", func(t *testing.T) {
		now := time.Now().Unix()
		if err := db.GostMetric.Create(
			&model.GostMetric{OriginKind: 1, OriginCode: "n1", Metric: model.METRIC_INPUT_RATE, Value: 11, Ts: now - 5},
			&model.GostMetric{OriginKind: 1, OriginCode: "n1", Metric: model.METRIC_INPUT_RATE, Value: 12, Ts: now + 500},
		); err != nil {
			t.Fatal(err)
		}
		got := svc.History(HistoryReq{OriginKind: 1, OriginCode: "n1", Metric: model.METRIC_INPUT_RATE, StartTs: now - 10, EndTs: now + 1000})
		if len(got) != 1 || got[0].Value != 11 {
			t.Fatalf("EndTs 应钳制到 now 排除未来行, 实得 %+v", got)
		}
	})

	t.Run("StartTs缺省最近24小时", func(t *testing.T) {
		now := time.Now().Unix()
		if err := db.GostMetric.Create(
			&model.GostMetric{OriginKind: 1, OriginCode: "n3", Metric: model.METRIC_INPUT_RATE, Value: 21, Ts: now - 100},
			&model.GostMetric{OriginKind: 1, OriginCode: "n3", Metric: model.METRIC_INPUT_RATE, Value: 22, Ts: now - 90000},
		); err != nil {
			t.Fatal(err)
		}
		got := svc.History(HistoryReq{OriginKind: 1, OriginCode: "n3", Metric: model.METRIC_INPUT_RATE, EndTs: now})
		if len(got) != 1 || got[0].Value != 21 {
			t.Fatalf("缺省 StartTs 应只取最近 24 小时, 实得 %+v", got)
		}
	})
}
