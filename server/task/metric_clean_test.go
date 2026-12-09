package task

import (
	"testing"
	"time"

	"server/global"
	"server/model"
)

// TestMetricCleanRemovesExpiredOnly 默认保留期（RetentionDays<=0 按 7 天）：只删过期行，保留近期行。
func TestMetricCleanRemovesExpiredOnly(t *testing.T) {
	db := openPhase1DB(t, &model.GostMetric{})
	global.Config.Metric.RetentionDays = 0 // 走默认 7 天
	now := time.Now().Unix()
	expired := now - 8*86400
	fresh := now - 86400
	rows := []*model.GostMetric{
		{OriginKind: 1, OriginCode: "n1", Metric: model.METRIC_INPUT_RATE, Value: 1, Ts: expired},
		{OriginKind: 1, OriginCode: "n1", Metric: model.METRIC_OUTPUT_RATE, Value: 2, Ts: expired + 1},
		{OriginKind: 2, OriginCode: "c1", Metric: model.METRIC_INPUT_RATE, Value: 3, Ts: fresh},
	}
	if err := db.GostMetric.Create(rows...); err != nil {
		t.Fatal(err)
	}
	metricClean()
	got, err := db.GostMetric.Find()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Ts != fresh || got[0].Value != 3 {
		t.Fatalf("应仅保留 1 条近期行, 实得 %+v", got)
	}
}

// TestMetricCleanMultipleBatches 过期行超过单批上限（5000）时循环分批删净，且不误删近期行。
func TestMetricCleanMultipleBatches(t *testing.T) {
	db := openPhase1DB(t, &model.GostMetric{})
	global.Config.Metric.RetentionDays = 7
	defer func() { global.Config.Metric.RetentionDays = 0 }()
	expired := time.Now().Unix() - 8*86400
	const n = 5001 // batchSize + 1，覆盖跨批循环
	rows := make([]*model.GostMetric, 0, n+1)
	for i := 0; i < n; i++ {
		rows = append(rows, &model.GostMetric{OriginKind: 1, OriginCode: "n1", Metric: model.METRIC_INPUT_RATE, Value: float64(i), Ts: expired})
	}
	freshTs := time.Now().Unix()
	rows = append(rows, &model.GostMetric{OriginKind: 1, OriginCode: "n1", Metric: model.METRIC_INPUT_RATE, Value: -1, Ts: freshTs})
	if err := db.GostMetric.CreateInBatches(rows, 2000); err != nil {
		t.Fatal(err)
	}
	metricClean()
	count, err := db.GostMetric.Count()
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("应仅剩 1 条近期行, 实得 %d", count)
	}
	got, _ := db.GostMetric.Find()
	if len(got) != 1 || got[0].Ts != freshTs {
		t.Fatalf("保留行应为近期行, 实得 %+v", got)
	}
}

// TestMetricCleanEmptyTable 空表清理不报错、可重复执行。
func TestMetricCleanEmptyTable(t *testing.T) {
	db := openPhase1DB(t, &model.GostMetric{})
	metricClean()
	metricClean()
	count, err := db.GostMetric.Count()
	if err != nil || count != 0 {
		t.Fatalf("空表清理后应为 0 行, 实得 %d (err=%v)", count, err)
	}
}
