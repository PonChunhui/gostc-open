// Package dailylimit 全局限速策略（后台「隧道配置」页可开关）。
//
// 语义：每位用户当日流量达到阈值后，其平台托管节点上的隧道限速到站点配置的速率；
// 次日 0 点（服务器本地时间）自动恢复并重新累计——流量按「用户×日期」累计于
// cache.GetUserObs，跨日天然归零，因此无需新增表结构，也不改写隧道自身的套餐限速。
//
// 豁免（管理员账号/用户自建节点）需要查库，由调用方 service/engine 判定后调用本包，
// 本包只做纯策略计算与当日去重，保持无 DB 依赖便于单测。
package dailylimit

import (
	"strconv"
	"sync"
	"time"

	"server/global"
	"server/model"
	"server/repository/cache"
)

// GiB 1GB（与月流量/流量包口径一致，按 1024 进制）。
const GiB int64 = 1024 * 1024 * 1024

// Policy 站点当前生效的全局限速策略。
type Policy struct {
	Enabled  bool
	LimitGB  int // 每用户每日流量阈值(GB)
	RateMbps int // 超限后限速速率(Mbps)
}

// Current 读取站点策略；缓存未初始化（单测环境）时返回零值=不限制。
// 读取侧归一化老库缺失的值，与 model.GetSystemConfigGost 口径一致。
func Current() Policy {
	if global.Cache == nil {
		return Policy{}
	}
	var cfg model.SystemConfigGost
	cache.GetSystemConfigGost(&cfg)
	if cfg.DailyLimitGB <= 0 {
		cfg.DailyLimitGB = model.DAILY_LIMIT_DEFAULT_GB
	}
	if cfg.DailyLimitMbps <= 0 {
		cfg.DailyLimitMbps = model.DAILY_LIMIT_DEFAULT_MBPS
	}
	return Policy{
		Enabled:  cfg.DailyLimitEnable == "1",
		LimitGB:  cfg.DailyLimitGB,
		RateMbps: cfg.DailyLimitMbps,
	}
}

// LimitBytes 阈值字节数。
func (p Policy) LimitBytes() int64 {
	if p.LimitGB <= 0 {
		return 0
	}
	return int64(p.LimitGB) * GiB
}

// TodayUsedBytes 用户当天已用流量（上行+下行），与「近30天已用」同口径。
func TodayUsedBytes(userCode string) int64 {
	if global.Cache == nil || userCode == "" {
		return 0
	}
	obs := cache.GetUserObs(time.Now().Format(time.DateOnly), userCode)
	return obs.InputBytes + obs.OutputBytes
}

// Reached 当日累计是否达到阈值（策略未启用或速率非法时恒为 false）。
func (p Policy) Reached(usedBytes int64) bool {
	if !p.Enabled || p.RateMbps <= 0 {
		return false
	}
	limit := p.LimitBytes()
	return limit > 0 && usedBytes >= limit
}

// Effective 超限后的实际速率：取更严格者。
// 套餐速率 0=不限时直接取限速速率；套餐速率更低时保持套餐速率（不做「升速」）。
func Effective(planMbps, rateMbps int) int {
	if rateMbps <= 0 {
		return planMbps
	}
	if planMbps <= 0 || rateMbps < planMbps {
		return rateMbps
	}
	return planMbps
}

// TagSuffix UpdateTag 后缀：仅当速率真的变化时返回 "#d<Mbps>"。
// 未变化返回空串，使「限速命中但速率不变」的隧道不产生无意义的配置重推。
func TagSuffix(changed bool, effMbps int) string {
	if !changed || effMbps <= 0 {
		return ""
	}
	return "#d" + strconv.Itoa(effMbps)
}

// ReleasedToday 该用户当日是否已被管理员解除全局限速（按日期分键，次日自动失效）。
func ReleasedToday(userCode string) bool {
	if global.Cache == nil || userCode == "" {
		return false
	}
	return cache.GetDailyLimitRelease(time.Now().Format(time.DateOnly), userCode)
}

// SetReleased 解除/恢复该用户当日的全局限速；仅当日有效，次日重新按阈值判定。
func SetReleased(userCode string, release bool) {
	if userCode == "" {
		return
	}
	cache.SetDailyLimitRelease(time.Now().Format(time.DateOnly), userCode, release)
}

var (
	pushedMu    sync.Mutex
	pushedDate  string
	pushedUsers = map[string]struct{}{}
)

// TryMarkPushed 当日「超限已触发推送」去重：首次返回 true，同一天后续返回 false，跨日自动重置。
// 仅进程内去重：推送本身幂等（同 tag 被客户端跳过），多实例部署最多重复推一次，
// 期望态对账（60s）始终兜底。
func TryMarkPushed(userCode string) bool {
	if userCode == "" {
		return false
	}
	today := time.Now().Format(time.DateOnly)
	pushedMu.Lock()
	defer pushedMu.Unlock()
	if pushedDate != today {
		pushedDate = today
		pushedUsers = map[string]struct{}{}
	}
	if _, ok := pushedUsers[userCode]; ok {
		return false
	}
	pushedUsers[userCode] = struct{}{}
	return true
}
