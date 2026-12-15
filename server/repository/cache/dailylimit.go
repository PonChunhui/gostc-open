package cache

import (
	"fmt"
	"time"

	"server/global"
)

const daily_limit_release_key = "gost_plugins:dailylimit:release:%s:%s"

// SetDailyLimitRelease 记录/撤销「今日解除全局限速」。按日期分键 + TTL 到次日，
// 跨日自动失效（次日仍超阈值则重新限速）。
func SetDailyLimitRelease(dateOnly, userCode string, release bool) {
	if global.Cache == nil || userCode == "" {
		return
	}
	key := fmt.Sprintf(daily_limit_release_key, dateOnly, userCode)
	if !release {
		global.Cache.Del(key)
		return
	}
	global.Cache.SetStruct(key, true, untilNextDayTTL())
}

// GetDailyLimitRelease 该用户当日是否已被管理员解除全局限速。
func GetDailyLimitRelease(dateOnly, userCode string) bool {
	if global.Cache == nil || userCode == "" {
		return false
	}
	var released bool
	_ = global.Cache.GetStruct(fmt.Sprintf(daily_limit_release_key, dateOnly, userCode), &released)
	return released
}

// untilNextDayTTL 距今到次日 0 点再留 1 小时余量（对账可能跨越 0 点，避免提前失效）。
func untilNextDayTTL() time.Duration {
	now := time.Now()
	next := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, time.Local)
	return next.Sub(now) + time.Hour
}
