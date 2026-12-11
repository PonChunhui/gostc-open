package engine

import (
	"sync"
	"time"

	"server/global"
	"server/pkg/utils"
	"server/repository/cache"

	"go.uber.org/zap"
)

// C4：per-client/node 顺序推送队列。
//
// 原实现每次推送都 go utils.Retry(...)，同一 code 的多个推送 goroutine 并发执行 →
// 应用层乱序覆盖（迟到的旧配置盖掉新配置）、并发 Del/Set 竞态（B2/F6）。
// 改为每个 code 一个串行 worker，按提交顺序逐个执行，从根本上消除乱序与同 key 并发。
//
// 兜底不丢推送：提交非阻塞，队列满或 worker 已停 → 入对账队列（reconcile.go 周期重推）。
// 生命周期：断连/重复注册时 StopPushWorker 显式关闭；另设空闲自退出，
// 防止「推送与断连竞态」遗留的孤儿 worker goroutine 永久泄漏。

const (
	pushQueueSize   = 256
	pushIdleTimeout = 5 * time.Minute
)

type pushTask struct {
	kind string
	code string
	fn   func() error
}

type pushWorker struct {
	key       string
	tasks     chan pushTask
	stop      chan struct{}
	closeOnce sync.Once

	mu      sync.Mutex
	stopped bool
}

var pushWorkers sync.Map // pushWorkerKey(kind,code) -> *pushWorker

func pushWorkerKey(kind, code string) string { return kind + "\x00" + code }

func getPushWorker(kind, code string) *pushWorker {
	key := pushWorkerKey(kind, code)
	if v, ok := pushWorkers.Load(key); ok {
		return v.(*pushWorker)
	}
	w := &pushWorker{
		key:   key,
		tasks: make(chan pushTask, pushQueueSize),
		stop:  make(chan struct{}),
	}
	actual, loaded := pushWorkers.LoadOrStore(key, w)
	if !loaded {
		go actual.(*pushWorker).run()
	}
	return actual.(*pushWorker)
}

// submitPush 非阻塞提交：worker 已停或队列满 → 入对账队列兜底。
func submitPush(kind, code string, fn func() error) {
	w := getPushWorker(kind, code)
	w.mu.Lock()
	if w.stopped {
		w.mu.Unlock()
		cache.EnqueuePush(kind, code)
		return
	}
	select {
	case w.tasks <- pushTask{kind: kind, code: code, fn: fn}:
		w.mu.Unlock()
	default:
		w.mu.Unlock()
		cache.EnqueuePush(kind, code)
	}
}

// StopPushWorker 关闭某 code 的推送 worker（客户端/节点两种 kind 都尝试，幂等）。
// 在断连（HandleDisconnected）与重复注册踢旧连接时调用，避免 goroutine 泄漏。
func StopPushWorker(code string) {
	for _, kind := range []string{"client", "node"} {
		key := pushWorkerKey(kind, code)
		if v, ok := pushWorkers.LoadAndDelete(key); ok {
			w := v.(*pushWorker)
			w.closeOnce.Do(func() { close(w.stop) })
		}
	}
}

func (w *pushWorker) run() {
	idle := time.NewTimer(pushIdleTimeout)
	defer idle.Stop()
	for {
		select {
		case <-w.stop:
			w.retire()
			return
		case <-idle.C:
			// 空闲自退出：仅当注册表中仍是自己时移除，防止覆盖新建 worker。
			pushWorkers.CompareAndDelete(w.key, w)
			w.retire()
			return
		case task := <-w.tasks:
			if !idle.Stop() {
				select {
				case <-idle.C:
				default:
				}
			}
			idle.Reset(pushIdleTimeout)
			w.execute(task)
		}
	}
}

// retire 标记停止并把缓冲中未执行的任务转入对账队列（连接已不可用，交由 reconcile 重推）。
func (w *pushWorker) retire() {
	w.mu.Lock()
	w.stopped = true
	w.mu.Unlock()
	for {
		select {
		case task := <-w.tasks:
			cache.EnqueuePush(task.kind, task.code)
		default:
			return
		}
	}
}

func (w *pushWorker) execute(task pushTask) {
	// 配置隧道增强期2：首试即分类——应用层永久性失败（apply_error 前缀）不重试、
	// 不入对账队列，落库归因+一次性告警；传输层/其他错误维持既有重试语义（合计 6 次尝试）。
	err := task.fn()
	if err == nil {
		notePushSuccess(task.kind, task.code)
		return
	}
	if isCfgApplyError(err) {
		global.Logger.Warn("cfg apply failed (permanent), no retry/reconcile",
			zap.String("kind", task.kind), zap.String("code", task.code), zap.Error(err))
		noteCfgApplyFailure(task.code, err)
		return
	}
	if err = utils.Retry(task.fn, 5, time.Second*5); err != nil {
		global.Logger.Error("push retry exhausted, enqueue reconcile",
			zap.String("kind", task.kind), zap.String("code", task.code), zap.Error(err))
		cache.EnqueuePush(task.kind, task.code)
		alertPushFailed(task.kind, task.code, err)
		return
	}
	notePushSuccess(task.kind, task.code)
}