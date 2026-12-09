package service

import (
	"testing"
	"time"
)

// TestNextReconnectBackoff A3：指数翻倍且封顶 60s。
func TestNextReconnectBackoff(t *testing.T) {
	b := reconnectBaseBackoff
	seen := map[time.Duration]bool{}
	for i := 0; i < 20; i++ {
		b = nextReconnectBackoff(b)
		if b > reconnectMaxBackoff {
			t.Fatalf("退避超过上限: %v", b)
		}
		seen[b] = true
	}
	if !seen[reconnectMaxBackoff] {
		t.Fatal("多次翻倍后应达到上限 60s")
	}
	if nextReconnectBackoff(reconnectMaxBackoff) != reconnectMaxBackoff {
		t.Fatal("上限处应保持不变")
	}
}

// TestJitterBackoffBounds A3：抖动落在 ±20% 区间内。
func TestJitterBackoffBounds(t *testing.T) {
	base := 10 * time.Second
	for i := 0; i < 1000; i++ {
		d := jitterBackoff(base)
		if d < time.Duration(float64(base)*0.8) || d > time.Duration(float64(base)*1.2) {
			t.Fatalf("抖动越界: %v", d)
		}
	}
	if jitterBackoff(0) != reconnectBaseBackoff {
		t.Fatal("零退避应回落到基础值")
	}
}

// TestSleepReconnectInterruptible A3：退避等待期间 Stop（State=false）应及时打断。
func TestSleepReconnectInterruptible(t *testing.T) {
	State.Set("backoff-key", true)
	done := make(chan bool, 1)
	go func() { done <- sleepReconnect("backoff-key", 30*time.Second) }()
	time.Sleep(150 * time.Millisecond)
	State.Set("backoff-key", false)
	select {
	case ok := <-done:
		if ok {
			t.Fatal("停止后 sleepReconnect 应返回 false")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("停止后应在短时间内打断退避等待")
	}
}