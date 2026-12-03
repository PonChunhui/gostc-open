package service

import (
	"math/rand"
	"time"
)

// A3：控制面重连退避参数。指数退避（1s 起、×2、上限 60s）+ ±20% 抖动，
// 避免面板重启/网络抖动时大量客户端同步紧密重连（惊群）。连接稳定运行后重置。
const (
	reconnectBaseBackoff    = time.Second
	reconnectMaxBackoff     = 60 * time.Second
	reconnectStableThreshold = 60 * time.Second
)

// nextReconnectBackoff 指数翻倍，封顶 60s。
func nextReconnectBackoff(b time.Duration) time.Duration {
	b *= 2
	if b > reconnectMaxBackoff {
		b = reconnectMaxBackoff
	}
	return b
}

// jitterBackoff 在退避基础上叠加 ±20% 随机抖动，打散同步重连。
func jitterBackoff(b time.Duration) time.Duration {
	if b <= 0 {
		return reconnectBaseBackoff
	}
	factor := 0.8 + rand.Float64()*0.4 // [0.8, 1.2)
	return time.Duration(float64(b) * factor)
}

// sleepReconnect 可被 Stop 打断的退避等待：分片睡眠并复查运行态，
// 返回 false 表示期间客户端已停止，调用方应退出重连循环。
func sleepReconnect(key string, d time.Duration) bool {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if !State.Get(key) {
			return false
		}
		time.Sleep(100 * time.Millisecond)
	}
	return State.Get(key)
}