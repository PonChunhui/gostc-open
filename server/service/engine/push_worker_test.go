package engine

import (
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"server/global"
	"server/pkg/memory"
	"server/repository/cache"
)

func setupWorkerCache(t *testing.T) {
	t.Helper()
	global.Cache = memory.NewMemory(filepath.Join(t.TempDir(), "cache.db"), time.Hour)
}

// TestPushWorkerSerialOrder C4：同一 code 的推送按提交顺序串行执行（消除乱序覆盖）。
func TestPushWorkerSerialOrder(t *testing.T) {
	setupWorkerCache(t)
	code := "serial-order-test"
	defer StopPushWorker(code)

	const n = 30
	results := make(chan int, n)
	for i := 0; i < n; i++ {
		i := i
		submitPush("client", code, func() error {
			results <- i
			return nil
		})
	}
	for i := 0; i < n; i++ {
		select {
		case got := <-results:
			if got != i {
				t.Fatalf("推送乱序: 第 %d 个执行的是 %d", i, got)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("等待第 %d 个推送超时", i)
		}
	}
}

// TestPushWorkerConcurrentSameCode C4/F6：50 路并发向同一 code 提交，全部执行且严格串行（无并发 Del/Set）。
func TestPushWorkerConcurrentSameCode(t *testing.T) {
	setupWorkerCache(t)
	code := "concurrent-same-code-test"
	defer StopPushWorker(code)

	var executed, inflight, maxInflight atomic.Int64
	var wg sync.WaitGroup
	const n = 50
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			submitPush("client", code, func() error {
				cur := inflight.Add(1)
				for {
					old := maxInflight.Load()
					if cur <= old || maxInflight.CompareAndSwap(old, cur) {
						break
					}
				}
				time.Sleep(time.Millisecond)
				inflight.Add(-1)
				executed.Add(1)
				return nil
			})
		}()
	}
	wg.Wait()

	deadline := time.Now().Add(10 * time.Second)
	for executed.Load() < n && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if executed.Load() != n {
		t.Fatalf("并发推送丢失: 执行 %d/%d", executed.Load(), n)
	}
	if maxInflight.Load() != 1 {
		t.Fatalf("同 code 推送未串行: 最大并发 %d", maxInflight.Load())
	}
}

// TestPushWorkerRetireDrains C4：worker 停止时把缓冲中未执行任务转入对账队列（不丢推送）。
func TestPushWorkerRetireDrains(t *testing.T) {
	setupWorkerCache(t)
	code := "retire-drain-test"
	w := &pushWorker{
		key:   pushWorkerKey("client", code),
		tasks: make(chan pushTask, 8),
		stop:  make(chan struct{}),
	}
	w.tasks <- pushTask{kind: "client", code: code, fn: func() error { return nil }}
	w.tasks <- pushTask{kind: "client", code: code, fn: func() error { return nil }}
	w.retire()

	if !w.stopped {
		t.Fatal("retire 后应标记 stopped")
	}
	found := false
	for _, p := range cache.ListPushPending() {
		if p.Kind == "client" && p.Code == code {
			found = true
		}
	}
	if !found {
		t.Fatal("retire 应把未执行任务入对账队列")
	}
}

// TestPushWorkerStoppedSubmitEnqueues C4：worker 已停后提交直接入对账队列，不执行 fn。
func TestPushWorkerStoppedSubmitEnqueues(t *testing.T) {
	setupWorkerCache(t)
	code := "stopped-submit-test"
	w := &pushWorker{
		key:   pushWorkerKey("client", code),
		tasks: make(chan pushTask, 8),
		stop:  make(chan struct{}),
	}
	pushWorkers.Store(w.key, w)
	defer pushWorkers.Delete(w.key)
	w.retire()

	var called atomic.Bool
	submitPush("client", code, func() error { called.Store(true); return nil })
	time.Sleep(50 * time.Millisecond)
	if called.Load() {
		t.Fatal("已停 worker 不应执行 fn")
	}
	found := false
	for _, p := range cache.ListPushPending() {
		if p.Kind == "client" && p.Code == code {
			found = true
		}
	}
	if !found {
		t.Fatal("已停 worker 的提交应入对账队列")
	}
}

// TestStopPushWorkerIdempotent C4：重复关闭幂等，不 panic。
func TestStopPushWorkerIdempotent(t *testing.T) {
	setupWorkerCache(t)
	code := "stop-idempotent-test"
	submitPush("client", code, func() error { return nil })
	StopPushWorker(code)
	StopPushWorker(code)
	StopPushWorker(code)
}