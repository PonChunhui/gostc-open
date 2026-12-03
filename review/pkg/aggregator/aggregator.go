// Package aggregator 同 domain+keyword 60s 窗口聚合（PRD R3）。
// 窗口自首次命中起算，count 累加，窗口末上报一次；证据字段取窗口内首次命中。
package aggregator

import (
	"context"
	"sync"
	"time"

	"review/configs"
)

// Hit 聚合上报单元（对应 §11.2 hit body，code 由 reporter 补充）。
type Hit struct {
	Domain     string
	Keyword    string
	Snippet    string
	Direction  string
	Method     string
	Path       string
	RemoteAddr string
	GatewayId  string
	Ts         int64 // Unix 秒（首次命中时间）
	Count      int
}

type key struct {
	domain  string
	keyword string
}

type entry struct {
	hit      Hit
	deadline time.Time
}

// Aggregator 窗口聚合器。emit 在锁内调用，必须非阻塞（reporter.Enqueue 满足）。
type Aggregator struct {
	window time.Duration
	tick   time.Duration
	now    func() time.Time
	emit   func(Hit)

	mu      sync.Mutex
	entries map[key]*entry
}

// New 创建聚合器。window 为聚合窗口，emit 为窗口末上报回调。
func New(window time.Duration, emit func(Hit)) *Aggregator {
	tick := time.Second
	if window < 10*tick {
		tick = window / 10
		if tick <= 0 {
			tick = time.Millisecond
		}
	}
	return &Aggregator{
		window:  window,
		tick:    tick,
		now:     time.Now,
		emit:    emit,
		entries: make(map[key]*entry),
	}
}

// Add 记录一次命中（h.Count 按 1 计）。同 domain+keyword 窗口内累加，窗口外先结算旧窗口再开新窗口。
func (a *Aggregator) Add(h Hit) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	k := key{h.Domain, h.Keyword}
	if e, ok := a.entries[k]; ok {
		if now.Before(e.deadline) {
			e.hit.Count++
			return
		}
		// 已到期但尚未被 ticker 结算：先上报旧窗口
		a.emit(e.hit)
		delete(a.entries, k)
	}
	h.Count = 1
	if len(a.entries) >= configs.AggregatorMaxKeys {
		// 软上限：立即上报新命中，防内存膨胀（不丢数据）
		a.emit(h)
		return
	}
	a.entries[k] = &entry{hit: h, deadline: now.Add(a.window)}
}

// Run 阻塞运行结算循环；ctx 取消时 FlushAll 后退出。
func (a *Aggregator) Run(ctx context.Context) {
	ticker := time.NewTicker(a.tick)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			a.FlushAll()
			return
		case <-ticker.C:
			a.flushExpired(a.now())
		}
	}
}

// flushExpired 结算所有到期窗口（窗口末上报一次）。
func (a *Aggregator) flushExpired(now time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for k, e := range a.entries {
		if !now.Before(e.deadline) {
			a.emit(e.hit)
			delete(a.entries, k)
		}
	}
}

// FlushAll 立即结算全部未到期窗口（退出/测试用）。
func (a *Aggregator) FlushAll() {
	a.mu.Lock()
	defer a.mu.Unlock()
	for k, e := range a.entries {
		a.emit(e.hit)
		delete(a.entries, k)
	}
}
