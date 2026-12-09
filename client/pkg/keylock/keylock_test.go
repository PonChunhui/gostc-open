package keylock

import (
	"sync"
	"testing"
)

func TestGetSameKeyReturnsSameLock(t *testing.T) {
	if Get("k1") != Get("k1") {
		t.Fatal("同 key 必须返回同一把锁")
	}
	if Get("k1") == Get("k2") {
		t.Fatal("不同 key 必须返回不同的锁")
	}
}

func TestGetConcurrentSafe(t *testing.T) {
	var wg sync.WaitGroup
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			mu := Get("concurrent-key")
			mu.Lock()
			mu.Unlock()
		}()
	}
	wg.Wait()
}

// B2 回归：同 key 的并发临界区必须被串行化（无锁时 counter++ 会丢更新）。
func TestLockSerializesAccess(t *testing.T) {
	const workers, iters = 16, 500
	var counter int
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			mu := Get("serialize-test")
			for j := 0; j < iters; j++ {
				mu.Lock()
				counter++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if counter != workers*iters {
		t.Fatalf("临界区未串行化：got %d want %d", counter, workers*iters)
	}
}
