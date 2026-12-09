// Package review 网关流量镜像（隧道审查一期 Step4，PRD §4 R2 / §11.1）。
// 网关只采样：请求/响应 body 前缀经有界队列非阻塞入队，独立 goroutine 通过
// TCP 长连接写 NDJSON 到审查器。镜像任一环节故障均 fail-open，绝不阻塞请求路径。
package review

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"proxy/configs"

	"go.uber.org/zap"
)

// Event 镜像事件，字段名按 PRD §11.1 冻结（TCP 长连接 NDJSON，每行一个 JSON，无应答）。
type Event struct {
	Domain     string `json:"domain"`
	Direction  string `json:"direction"`  // "req" / "resp"
	Method     string `json:"method"`
	Path       string `json:"path"`
	StatusCode int    `json:"statusCode"` // 仅 resp 有值，req 填 0
	Snippet    string `json:"snippet"`    // body 前缀 ≤ sample-bytes
	RemoteAddr string `json:"remoteAddr"`
	GatewayId  string `json:"gatewayId"`
	Ts         int64  `json:"ts"` // Unix 秒
}

const (
	dialTimeout      = 3 * time.Second  // 建连超时（不阻塞 stop 响应太久）
	writeTimeout     = 3 * time.Second  // 单事件写超时，防止对端假死拖住 goroutine
	backoffMin       = time.Second      // 断线重连退避起点
	backoffMax       = 30 * time.Second // 退避封顶
	dropWarnInterval = 10               // 丢弃计数 warn 限频间隔（秒）
	shutdownWait     = 5 * time.Second  // Close 等待发送 goroutine 退出的上限
)

// mirrorState 一次启用期的镜像运行时。除原子字段外创建后不可变。
type mirrorState struct {
	addr        string
	queueSize   int
	sampleBytes atomic.Int64 // 热更新 sample-bytes 时原地生效，无需重建
	queue       chan Event
	stop        chan struct{}
	done        chan struct{}
	stopOnce    sync.Once
	dropped     atomic.Int64 // 累计丢弃数
	lastWarn    atomic.Int64 // 上次丢弃 warn 的 Unix 秒（限频）
	gatewayId   string
}

var (
	current atomic.Pointer[mirrorState] // nil＝关闭；热路径仅一次原子读
	applyMu sync.Mutex                  // 只串行化 Init/Update/Close，Enqueue 不取此锁
	logger  atomic.Pointer[zap.Logger]
)

// SetLogger 注入网关日志（bootstrap 传 global.Logger）。
// 本包不能直接 import proxy/global：global→pkg/proxy→pkg/review 会成导入环，故用注入。
// 传 nil 恢复静默（测试用）。
func SetLogger(l *zap.Logger) { logger.Store(l) }

func logWarn(msg string, fields ...zap.Field) {
	if l := logger.Load(); l != nil {
		l.Warn(msg, fields...)
	}
}

// Enabled 镜像是否启用。
func Enabled() bool { return current.Load() != nil }

// SampleBytes 当前采样上限；关闭态返回 0，调用方据此决定是否包装 body（关闭态零额外分配）。
func SampleBytes() int {
	if s := current.Load(); s != nil {
		return int(s.sampleBytes.Load())
	}
	return 0
}

// Enqueue 非阻塞入队：队列满立即丢弃并原子计数（限频 warn），绝不阻塞请求路径。
// Ts/GatewayId 为零值时自动补齐。关闭态为 no-op。
func Enqueue(ev Event) {
	s := current.Load()
	if s == nil {
		return
	}
	if ev.Ts == 0 {
		ev.Ts = time.Now().Unix()
	}
	if ev.GatewayId == "" {
		ev.GatewayId = s.gatewayId
	}
	select {
	case s.queue <- ev:
	default:
		total := s.dropped.Add(1)
		now := time.Now().Unix()
		last := s.lastWarn.Load()
		if now-last >= dropWarnInterval && s.lastWarn.CompareAndSwap(last, now) {
			logWarn("review mirror queue full, event dropped",
				zap.Int64("droppedTotal", total),
				zap.Int("queueSize", s.queueSize),
				zap.String("addr", s.addr))
		}
	}
}

// Init 初始化镜像（bootstrap.InitServer 调用）。Enable=false 或 Addr 空＝不启动。
func Init(cfg configs.ReviewConfig) { apply(cfg) }

// Update 配置热更新（watcher 重载处与 service.UpdateHttpProxy 同处调用）。
// 仅 sample-bytes 变化→原子原地生效；addr/queue-size 变化→重建队列与连接；关闭→停止。
func Update(cfg configs.ReviewConfig) { apply(cfg) }

// Close 停止镜像并等待发送 goroutine 退出（幂等，Release 调用）。
func Close() { apply(configs.ReviewConfig{}) }

func apply(cfg configs.ReviewConfig) {
	applyMu.Lock()
	defer applyMu.Unlock()
	old := current.Load()
	if !cfg.Enable || cfg.Addr == "" {
		if old != nil {
			current.Store(nil)
			old.shutdown()
		}
		return
	}
	if old != nil && old.addr == cfg.Addr && old.queueSize == cfg.QueueSizeOr() {
		old.sampleBytes.Store(int64(cfg.SampleBytesOr()))
		return
	}
	if old != nil {
		current.Store(nil)
		old.shutdown()
	}
	s := &mirrorState{
		addr:      cfg.Addr,
		queueSize: cfg.QueueSizeOr(),
		queue:     make(chan Event, cfg.QueueSizeOr()),
		stop:      make(chan struct{}),
		done:      make(chan struct{}),
		gatewayId: hostname(),
	}
	s.sampleBytes.Store(int64(cfg.SampleBytesOr()))
	current.Store(s)
	go s.run()
}

func hostname() string {
	if h, err := os.Hostname(); err == nil && h != "" {
		return h
	}
	return "proxy"
}

func (s *mirrorState) shutdown() {
	s.stopOnce.Do(func() { close(s.stop) })
	select {
	case <-s.done:
	case <-time.After(shutdownWait):
		// 发送 goroutine 可能仍在 dial/write（均有 deadline 上限），不阻塞 Release，它会自行退出。
	}
}

// run 发送 goroutine 主循环：建连→持续写 NDJSON→失败指数退避重连（1s→30s 封顶）。
func (s *mirrorState) run() {
	defer close(s.done)
	defer func() {
		// 兜底 recover：任何 panic 不得冒泡（冒泡会击穿整个进程）。
		if r := recover(); r != nil {
			logWarn("review mirror goroutine panic recovered", zap.Any("panic", r))
		}
	}()
	backoff := backoffMin
	for {
		select {
		case <-s.stop:
			return
		default:
		}
		connected, err := s.connectAndSend()
		if err == nil { // 收到 stop，正常退出
			return
		}
		if connected {
			backoff = backoffMin // 曾成功建连，退避从 1s 重新计
		}
		logWarn("review mirror send failed, reconnecting",
			zap.String("addr", s.addr), zap.Duration("backoff", backoff), zap.Error(err))
		select {
		case <-s.stop:
			return
		case <-time.After(backoff):
		}
		if backoff *= 2; backoff > backoffMax {
			backoff = backoffMax
		}
	}
}

// connectAndSend 建长连接并持续写 NDJSON（每事件 json.Marshal+'\n'）。
// 返回 (是否曾建连, 错误)；err==nil 表示收到 stop。panic 在此 recover，不冒泡。
func (s *mirrorState) connectAndSend() (connected bool, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("review mirror panic: %v", r)
		}
	}()
	conn, derr := net.DialTimeout("tcp", s.addr, dialTimeout)
	if derr != nil {
		return false, derr
	}
	defer conn.Close()
	connected = true
	for {
		select {
		case <-s.stop:
			return true, nil
		case ev := <-s.queue:
			line, merr := json.Marshal(ev)
			if merr != nil {
				continue // 全基础类型，理论不可达；跳过坏事件不影响后续
			}
			line = append(line, '\n')
			if derr := conn.SetWriteDeadline(time.Now().Add(writeTimeout)); derr != nil {
				return true, derr
			}
			if _, werr := conn.Write(line); werr != nil {
				return true, werr
			}
		}
	}
}
