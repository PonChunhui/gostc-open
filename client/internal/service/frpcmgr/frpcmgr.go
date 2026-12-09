// Package frpcmgr 自管 frpc 数据面生命周期（B1/B2 根本/B3）。
//
// 弃用 frp-package wrapper 的全局注册表 + Start/Stop（其 Del 非原子、Stop 二次 close(chan) 会 panic、
// Start 用 sleep+共享 err 存在竞态且 Run 退出无监管），改用 frp-package 公开 API
// client.NewService + Service.Run(ctx) + Service.Close 语义（以 ctx 取消代替 close(chan)），
// GOSTC 自建注册表（map + 每 key 互斥锁）。这不构成 fork：仅调用上游公开 API。
//
//   - B1：先构建/校验新实例再拆旧；构建失败旧隧道不受影响；Run 致命快退则回滚到上一份成功配置。
//   - B2：每 key 互斥锁串行化 Apply/Remove/Stop，ctx 取消 + 代际(generation)标记杜绝二次停止与陈旧 goroutine。
//   - B3：监管 goroutine 等待 Run 返回，非主动停止则按退避(1s×2，上限 60s)重启，不静默死亡。
package frpcmgr

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"time"

	"github.com/fatedier/frp/client"
	"github.com/fatedier/frp/pkg/config/source"
	v1 "github.com/fatedier/frp/pkg/config/v1"
	"gostc-sub/internal/common"
)

// Config 一份 frpc 配置（公共配置 + 代理 + 访问者）。
type Config struct {
	Common      v1.ClientCommonConfig
	ProxyCfgs   []v1.ProxyConfigurer
	VisitorCfgs []v1.VisitorConfigurer
}

const (
	startGrace = time.Second      // 启动观察窗：Run 在窗口内未退出视为已启动（与 wrapper 1s 语义一致，但无竞态）
	stopWait   = 3 * time.Second  // 停止旧实例时等待监管 goroutine 退出的上限
	maxBackoff = 60 * time.Second // B3 重启退避上限
)

type instance struct {
	key string

	mu         sync.Mutex
	cfg        *Config            // 当前期望配置（重启用）
	lastGood   *Config            // 上一份成功启动的配置（B1 回滚目标）
	svc        *client.Service    // 当前运行中的 frp 实例（A 热更新/状态导出用）
	cancel     context.CancelFunc // 当前 Run 的取消函数
	stopped    bool               // 主动停止标记
	generation uint64             // 代际：停止/重应用时递增，使陈旧监管 goroutine 自行退出
	running    bool               // 是否有监管 goroutine 在运行
	exited     chan struct{}      // 当前监管 goroutine 退出时关闭
}

var (
	mu        sync.Mutex
	instances = map[string]*instance{}
)

func getInst(key string) *instance {
	mu.Lock()
	defer mu.Unlock()
	inst, ok := instances[key]
	if !ok {
		inst = &instance{key: key}
		instances[key] = inst
	}
	return inst
}

// buildService 完成配置补全并构建 frpc 实例（含 auth/webserver/vnet 校验）。不做网络连接。
// frp >= 0.68：ProxyCfgs/VisitorCfgs 经 ConfigSourceAggregator 注入，
// Filter/Complete 由 client.NewService 内部完成。
func buildService(cfg Config) (*client.Service, error) {
	commonCfg := cfg.Common
	_ = commonCfg.Complete()
	configSource := source.NewConfigSource()
	if err := configSource.ReplaceAll(cfg.ProxyCfgs, cfg.VisitorCfgs); err != nil {
		return nil, err
	}
	return client.NewService(client.ServiceOptions{
		Common:                 &commonCfg,
		ConfigSourceAggregator: source.NewAggregator(configSource),
	})
}

// Apply 应用配置到 key。成功返回 nil；失败返回 error（旧隧道已回滚或保持不动），调用方据此回报失败。
func Apply(key string, cfg Config) error {
	inst := getInst(key)
	inst.mu.Lock()
	defer inst.mu.Unlock()

	// B1：先构建/校验新实例，失败则旧实例完全不动（不再 break-before-make 杀死旧隧道）
	svc, err := buildService(cfg)
	if err != nil {
		return fmt.Errorf("隧道 %s 配置校验失败: %w", key, err)
	}

	// A 热更新：公共配置未变且实例运行中 → 经 frp 0.72 UpdateConfigSource 原子替换
	// 代理/访问者配置（内部 Filter+Complete+校验），未变化的代理保持连接不断。
	// 失败则回退到下方的重启路径，行为与旧版一致。
	if inst.running && inst.svc != nil && inst.cfg != nil && reflect.DeepEqual(inst.cfg.Common, cfg.Common) {
		if reflect.DeepEqual(inst.cfg.ProxyCfgs, cfg.ProxyCfgs) && reflect.DeepEqual(inst.cfg.VisitorCfgs, cfg.VisitorCfgs) {
			return nil // 配置完全一致，无需任何动作
		}
		commonCfg := cfg.Common
		_ = commonCfg.Complete()
		if e := inst.svc.UpdateConfigSource(&commonCfg, cfg.ProxyCfgs, cfg.VisitorCfgs); e == nil {
			c := cfg
			inst.cfg = &c
			inst.lastGood = &c
			common.Logger.AddLog("client", key+" 隧道配置热更新成功（连接保持）")
			return nil
		} else {
			common.Logger.AddLog("client", key+" 隧道热更新失败，回退重启: "+e.Error())
		}
	}

	inst.stopCurrentLocked()
	inst.cfg = &cfg
	if err := inst.startWithSvcLocked(svc, cfg); err != nil {
		// B1：Run 致命快退 → 回滚到上一份成功配置
		if inst.lastGood != nil {
			lg := *inst.lastGood
			if old, e := buildService(lg); e == nil {
				inst.cfg = &lg
				_ = inst.startWithSvcLocked(old, lg)
			}
		}
		return fmt.Errorf("隧道 %s 启动失败: %w", key, err)
	}
	return nil
}

// startWithSvcLocked 启动已构建的实例并做启动观察。调用方持有 inst.mu。
func (inst *instance) startWithSvcLocked(svc *client.Service, cfg Config) error {
	ctx, cancel := context.WithCancel(context.Background())
	inst.cancel = cancel
	inst.stopped = false
	done := make(chan error, 1)
	go func() { done <- svc.Run(ctx) }()

	select {
	case err := <-done:
		// Run 在观察窗内退出（致命错误，如 vnet 初始化失败）。未 spawn 监管，自行收尾。
		inst.cancel = nil
		inst.svc = nil
		if err == nil {
			err = errors.New("frpc Run 立即退出")
		}
		return err
	case <-time.After(startGrace):
		// 仍在运行 → 视为启动成功，交监管 goroutine（此后 done 由其独占读取）
		lg := cfg
		inst.lastGood = &lg
		inst.svc = svc
		inst.running = true
		inst.exited = make(chan struct{})
		go inst.supervise(inst.generation, done)
		return nil
	}
}

// stopCurrentLocked 主动停止当前实例并等待监管 goroutine 退出（有界）。调用方持有 inst.mu。
func (inst *instance) stopCurrentLocked() {
	inst.generation++ // 使任何陈旧监管 goroutine 在下次检查时退出
	inst.stopped = true
	if inst.cancel != nil {
		inst.cancel()
	}
	exited := inst.exited
	if exited != nil {
		// 解锁等待，避免监管 goroutine 回调取锁时死锁
		inst.mu.Unlock()
		select {
		case <-exited:
		case <-time.After(stopWait):
		}
		inst.mu.Lock()
	}
	inst.cancel = nil
	inst.svc = nil
	inst.running = false
	inst.exited = nil
}

// supervise B3：独占读取当前 Run 结果；非主动停止则退避重启。代际不符或主动停止即退出。
func (inst *instance) supervise(gen uint64, firstDone chan error) {
	defer func() {
		inst.mu.Lock()
		if inst.generation == gen {
			inst.running = false
			inst.cancel = nil
			inst.svc = nil
		}
		e := inst.exited
		if inst.generation == gen {
			inst.exited = nil
		}
		inst.mu.Unlock()
		if e != nil {
			close(e)
		}
	}()

	done := firstDone
	backoff := time.Second
	for {
		err := <-done // 等待当前 Run 退出（主动取消会使其返回）

		inst.mu.Lock()
		stale := inst.generation != gen || inst.stopped
		cfg := inst.cfg
		inst.mu.Unlock()
		if stale || cfg == nil {
			return
		}

		// 非主动退出 → 致命错误，退避重启
		msg := "nil"
		if err != nil {
			msg = err.Error()
		}
		common.Logger.AddLog("client", inst.key+" frpc 异常退出，"+backoff.String()+"后重启: "+msg)
		time.Sleep(backoff)

		inst.mu.Lock()
		stale = inst.generation != gen || inst.stopped
		cfg = inst.cfg
		inst.mu.Unlock()
		if stale || cfg == nil {
			return
		}

		svc, e := buildService(*cfg)
		if e != nil {
			backoff = nextBackoff(backoff)
			d := make(chan error, 1)
			d <- e
			done = d
			continue
		}
		ctx, cancel := context.WithCancel(context.Background())
		inst.mu.Lock()
		if inst.generation != gen || inst.stopped {
			inst.mu.Unlock()
			cancel()
			return
		}
		inst.cancel = cancel
		inst.mu.Unlock()

		nd := make(chan error, 1)
		go func() { nd <- svc.Run(ctx) }()
		select {
		case e := <-nd:
			// 重启仍快退 → 加大退避继续
			backoff = nextBackoff(backoff)
			d := make(chan error, 1)
			d <- e
			done = d
		case <-time.After(startGrace):
			// 重启成功
			backoff = time.Second
			inst.mu.Lock()
			if inst.generation == gen {
				lg := *cfg
				inst.lastGood = &lg
				inst.svc = svc
			}
			inst.mu.Unlock()
			done = nd
		}
	}
}

func nextBackoff(b time.Duration) time.Duration {
	b *= 2
	if b > maxBackoff {
		return maxBackoff
	}
	return b
}

// Remove 停止并删除 key（幂等）。
func Remove(key string) {
	mu.Lock()
	inst, ok := instances[key]
	if ok {
		delete(instances, key)
	}
	mu.Unlock()
	if !ok {
		return
	}
	inst.mu.Lock()
	inst.stopCurrentLocked()
	inst.mu.Unlock()
}

// StopAll 停止并删除全部实例（进程退出/客户端整体停止时用）。
func StopAll() {
	mu.Lock()
	keys := make([]string, 0, len(instances))
	for k := range instances {
		keys = append(keys, k)
	}
	mu.Unlock()
	for _, k := range keys {
		Remove(k)
	}
}

// Has 报告 key 是否有正在运行的实例。
func Has(key string) bool {
	mu.Lock()
	inst, ok := instances[key]
	mu.Unlock()
	if !ok {
		return false
	}
	inst.mu.Lock()
	defer inst.mu.Unlock()
	return inst.running
}

// Keys 返回当前所有实例 key 快照。
func Keys() []string {
	mu.Lock()
	defer mu.Unlock()
	keys := make([]string, 0, len(instances))
	for k := range instances {
		keys = append(keys, k)
	}
	return keys
}

// ProxyStatus 单个代理的工作状态（frp WorkingStatus 的平台侧投影）。
type ProxyStatus struct {
	Name       string `json:"name"`
	Type       string `json:"type"`
	Phase      string `json:"phase"` // new / wait start / start error / running / check failed / closed
	Err        string `json:"err,omitempty"`
	RemoteAddr string `json:"remoteAddr,omitempty"`
}

// StatusSnapshot 导出全部运行中实例的代理工作状态（key→代理状态列表），
// 供客户端周期上报，平台据此细化隧道健康判定与错误展示。
// 仅导出 proxy（stcp/xtcp 的 visitor 侧 frp 未暴露状态接口，由 running 标志覆盖）。
func StatusSnapshot() map[string][]ProxyStatus {
	mu.Lock()
	insts := make([]*instance, 0, len(instances))
	for _, inst := range instances {
		insts = append(insts, inst)
	}
	mu.Unlock()

	out := make(map[string][]ProxyStatus)
	for _, inst := range insts {
		inst.mu.Lock()
		if !inst.running || inst.svc == nil || inst.cfg == nil {
			inst.mu.Unlock()
			continue
		}
		exporter := inst.svc.StatusExporter()
		var list []ProxyStatus
		for _, pc := range inst.cfg.ProxyCfgs {
			base := pc.GetBaseConfig()
			if base == nil {
				continue
			}
			ws, ok := exporter.GetProxyStatus(base.Name)
			if !ok || ws == nil {
				continue
			}
			list = append(list, ProxyStatus{
				Name:       ws.Name,
				Type:       ws.Type,
				Phase:      ws.Phase,
				Err:        ws.Err,
				RemoteAddr: ws.RemoteAddr,
			})
		}
		key := inst.key
		inst.mu.Unlock()
		if len(list) > 0 {
			out[key] = list
		}
	}
	return out
}
