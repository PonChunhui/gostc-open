// Package bootstrap 审查器装配与生命周期（参照 proxy/bootstrap）。
// 数据流：ndjson 镜像事件 → matcher 匹配 → aggregator 60s 窗口聚合 → reporter 上报面板；
// puller 周期拉取配置，version 变化才重建匹配器。全链路不落盘任何流量/片段。
package bootstrap

import (
	"context"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"review/configs"
	"review/pkg/aggregator"
	"review/pkg/matcher"
	"review/pkg/ndjson"
	"review/pkg/puller"
	"review/pkg/reporter"

	"go.uber.org/zap"
)

// Run 启动审查器并阻塞，直到收到退出信号或镜像监听失败。
func Run(cfg *configs.Config) error {
	log := newLogger()
	defer func() { _ = log.Sync() }()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// 匹配态：m==nil 表示停止匹配（未拉到配置/401/停用）；action 仅记录，处置以面板为准
	var mu sync.RWMutex
	var m matcher.Matcher
	var action int

	rep := reporter.New(cfg.Server, cfg.Code, configs.ReportQueueSize, log)
	agg := aggregator.New(configs.AggregateWindow, rep.Enqueue)

	pull := puller.New(cfg.Server, cfg.Code, cfg.IntervalDuration(), log,
		func(c puller.Config) {
			nm := matcher.New(c.Keywords)
			mu.Lock()
			m = nm
			action = c.Action
			mu.Unlock()
			log.Info("审查配置已应用",
				zap.Int64("version", c.Version), zap.Int("keywords", len(c.Keywords)), zap.Int("action", c.Action))
		},
		func(reason string) {
			mu.Lock()
			m = nil
			mu.Unlock()
			log.Warn("停止匹配，等待配置恢复", zap.String("reason", reason))
		})

	srv := ndjson.New(cfg.Listen, log, func(ev ndjson.Event) {
		mu.RLock()
		mm := m
		mu.RUnlock()
		if mm == nil {
			return
		}
		for _, kw := range mm.Match(ev.Snippet) {
			agg.Add(aggregator.Hit{
				Domain:     ev.Domain,
				Keyword:    kw,
				Snippet:    ev.Snippet,
				Direction:  ev.Direction,
				Method:     ev.Method,
				Path:       ev.Path,
				RemoteAddr: ev.RemoteAddr,
				GatewayId:  ev.GatewayId,
				Ts:         ev.Ts,
			})
		}
	})

	var coreWG sync.WaitGroup // puller + aggregator
	coreWG.Add(2)
	go func() { defer coreWG.Done(); pull.Run(ctx) }()
	go func() { defer coreWG.Done(); agg.Run(ctx) }()

	reportCtx, reportCancel := context.WithCancel(context.Background())
	var repWG sync.WaitGroup
	repWG.Add(1)
	go func() { defer repWG.Done(); rep.Run(reportCtx) }()

	serverErr := make(chan error, 1)
	go func() { serverErr <- srv.ListenAndServe() }()

	log.Info("审查器已启动",
		zap.String("listen", cfg.Listen), zap.String("server", cfg.Server),
		zap.String("code", cfg.Code), zap.Int("interval", cfg.Interval))

	var runErr error
	select {
	case <-ctx.Done():
		log.Info("收到退出信号，开始优雅关闭")
	case err := <-serverErr:
		if err != nil {
			runErr = err
			log.Error("镜像监听失败", zap.Error(err))
		}
	}

	// 优雅关闭：停止接收 → 结算聚合窗口入上报队列 → 给上报器补报宽限 → 退出
	_ = srv.Close()
	stop()
	coreWG.Wait() // agg.Run 退出前 FlushAll，未到期窗口不丢
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && rep.Pending() > 0 {
		time.Sleep(50 * time.Millisecond)
	}
	reportCancel()
	repWG.Wait()
	log.Info("审查器已退出", zap.Int64("reportDropped", rep.Dropped()), zap.Int("lastAction", action))
	return runErr
}
