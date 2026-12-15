package dailylimit

import (
	"path/filepath"
	"testing"
	"time"

	"server/global"
	"server/model"
	"server/pkg/memory"
	"server/repository/cache"
)

func setupCache(t *testing.T) {
	t.Helper()
	old := global.Cache
	global.Cache = memory.NewMemory(filepath.Join(t.TempDir(), "cache.db"), time.Hour)
	t.Cleanup(func() { global.Cache = old })
}

// TestPolicyDefaults 策略读取：关闭时恒不命中；老库缺字段时按 50GB/1Mbps 归一化。
func TestPolicyDefaults(t *testing.T) {
	setupCache(t)

	cache.SetSystemConfigGost(model.SystemConfigGost{DailyLimitEnable: "2", DailyLimitGB: 50, DailyLimitMbps: 1})
	if p := Current(); p.Enabled || p.Reached(1<<40) {
		t.Fatalf("关闭状态不应命中: %+v", p)
	}

	cache.SetSystemConfigGost(model.SystemConfigGost{DailyLimitEnable: "1"})
	p := Current()
	if !p.Enabled || p.LimitGB != model.DAILY_LIMIT_DEFAULT_GB || p.RateMbps != model.DAILY_LIMIT_DEFAULT_MBPS {
		t.Fatalf("缺省字段未归一化: %+v", p)
	}
	if p.Reached(49 * GiB) {
		t.Fatal("未达阈值不应命中")
	}
	if !p.Reached(50 * GiB) {
		t.Fatal("达到阈值应命中")
	}
}

// TestTodayUsedBytesOnlyToday 今日流量只统计当天 key：昨日流量不计入。
func TestTodayUsedBytesOnlyToday(t *testing.T) {
	setupCache(t)
	today := time.Now().Format(time.DateOnly)
	yesterday := time.Now().AddDate(0, 0, -1).Format(time.DateOnly)

	cache.IncreaseObs(yesterday, "t1", "c1", "n1", "u1", cache.TunnelObs{InputBytes: 9 * GiB, OutputBytes: 9 * GiB})
	userTotal := cache.IncreaseObs(today, "t1", "c1", "n1", "u1", cache.TunnelObs{InputBytes: 100, OutputBytes: 200})
	if userTotal != 300 {
		t.Fatalf("IncreaseObs 返回的用户当日累计 = %d, want 300", userTotal)
	}
	if got := TodayUsedBytes("u1"); got != 300 {
		t.Fatalf("TodayUsedBytes = %d, want 300（昨日流量不应计入）", got)
	}
	if got := TodayUsedBytes(""); got != 0 {
		t.Fatalf("空用户应为 0，实得 %d", got)
	}
}

// TestEffectiveAndTagSuffix 实际速率取更严格者；只有速率变化才产生 tag 后缀。
func TestEffectiveAndTagSuffix(t *testing.T) {
	cases := []struct {
		plan, rate, want int
	}{
		{plan: 10, rate: 2, want: 2}, // 限速更严格
		{plan: 2, rate: 10, want: 2}, // 套餐更严格，不升速
		{plan: 0, rate: 5, want: 5},  // 套餐不限
		{plan: 0, rate: 0, want: 0},  // 无速率
		{plan: 5, rate: 5, want: 5},  // 相等
	}
	for _, c := range cases {
		if got := Effective(c.plan, c.rate); got != c.want {
			t.Fatalf("Effective(%d,%d) = %d, want %d", c.plan, c.rate, got, c.want)
		}
	}
	if got := TagSuffix(false, 2); got != "" {
		t.Fatalf("速率未变化不应产生后缀: %q", got)
	}
	if got := TagSuffix(true, 2); got != "#d2" {
		t.Fatalf("后缀 = %q, want #d2", got)
	}
	if got := TagSuffix(true, 0); got != "" {
		t.Fatalf("速率 0 不应产生后缀: %q", got)
	}
}

// TestTryMarkPushedPerDay 当日去重：同用户只成功一次，不同用户互不影响。
func TestTryMarkPushedPerDay(t *testing.T) {
	if !TryMarkPushed("u-mark-1") {
		t.Fatal("首次应返回 true")
	}
	if TryMarkPushed("u-mark-1") {
		t.Fatal("同用户当日第二次应返回 false")
	}
	if !TryMarkPushed("u-mark-2") {
		t.Fatal("不同用户应返回 true")
	}
	if TryMarkPushed("") {
		t.Fatal("空用户不应标记")
	}
}

// TestReleasedToday 管理员解除仅当日有效：记录/撤销均即时生效。
func TestReleasedToday(t *testing.T) {
	setupCache(t)
	if ReleasedToday("u-release") {
		t.Fatal("默认不应处于已解除状态")
	}
	SetReleased("u-release", true)
	if !ReleasedToday("u-release") {
		t.Fatal("解除后应读到已解除")
	}
	if ReleasedToday("u-other") {
		t.Fatal("解除应按用户隔离")
	}
	SetReleased("u-release", false)
	if ReleasedToday("u-release") {
		t.Fatal("撤回应恢复为限速状态")
	}
	SetReleased("", true) // 空用户：无副作用
}

// TestCurrentWithoutCache 单测/未初始化环境下不应 panic，按不限制处理。
func TestCurrentWithoutCache(t *testing.T) {
	old := global.Cache
	global.Cache = nil
	t.Cleanup(func() { global.Cache = old })

	if p := Current(); p.Enabled || p.LimitGB != 0 || p.RateMbps != 0 {
		t.Fatalf("无缓存应返回零值策略: %+v", p)
	}
	if got := TodayUsedBytes("u1"); got != 0 {
		t.Fatalf("无缓存应用量为 0，实得 %d", got)
	}
}
