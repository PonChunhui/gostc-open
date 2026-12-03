// Package puller 周期拉取面板审查配置（PRD R3 / §11.2）。
//
// 状态规则（fail-safe）：
//   - HTTP 200 且 code==0 且 enable==1：version 变化（或从停用恢复）才回调 onChange 重建匹配器；
//   - HTTP 401/404、code!=0、enable!=1：回调 onHalt 停止匹配，每 interval 继续重试拉取；
//   - 网络错误/5xx/响应解析失败：沿用上一版配置继续匹配，绝不自行升级动作（action 以面板配置为准）。
package puller

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"

	"review/configs"

	"go.uber.org/zap"
)

// Config 面板下发的审查配置（§11.2 GET config data）。
type Config struct {
	Keywords []string `json:"keywords"`
	Action   int      `json:"action"` // 1=记录 2=记录+自动封禁（处置由面板执行，审查器只透传记录）
	Enable   int      `json:"enable"`
	Version  int64    `json:"version"` // UpdatedAt UnixNano
}

type envelope struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data Config `json:"data"`
}

// Puller 配置拉取器。onChange/onHalt 在拉取 goroutine 内串行回调。
type Puller struct {
	url      string
	client   *http.Client
	interval time.Duration
	log      *zap.Logger
	onChange func(Config)
	onHalt   func(reason string)

	mu      sync.Mutex
	applied bool   // 当前是否处于「已应用配置、允许匹配」状态
	version int64  // 最近一次应用的 version
	current Config // 最近一次应用的配置（网络错误时沿用）
}

// New 创建拉取器。baseURL 为面板地址（无尾斜杠），code 为配置编号。
func New(baseURL, code string, interval time.Duration, log *zap.Logger, onChange func(Config), onHalt func(string)) *Puller {
	return &Puller{
		url:      baseURL + "/api/v1/open/review/config?code=" + url.QueryEscape(code),
		client:   &http.Client{Timeout: configs.HTTPTimeout},
		interval: interval,
		log:      log,
		onChange: onChange,
		onHalt:   onHalt,
	}
}

// Run 阻塞运行：立即拉取一次，随后每 interval 拉取，直到 ctx 取消。
func (p *Puller) Run(ctx context.Context) {
	p.FetchOnce(ctx)
	ticker := time.NewTicker(p.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.FetchOnce(ctx)
		}
	}
}

// FetchOnce 执行一次拉取并按状态规则迁移。
func (p *Puller) FetchOnce(ctx context.Context) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.url, nil)
	if err != nil {
		p.log.Warn("构造配置请求失败", zap.Error(err))
		return
	}
	resp, err := p.client.Do(req)
	if err != nil {
		// 网络错误：沿用上一版配置继续匹配（不 halt、不升级动作）
		p.log.Warn("拉取审查配置失败，沿用上一版配置", zap.Error(err))
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusNotFound {
		p.halt(fmt.Sprintf("面板拒绝（HTTP %d）：配置编号无效或已删除", resp.StatusCode))
		return
	}
	if resp.StatusCode != http.StatusOK {
		p.log.Warn("拉取审查配置异常，沿用上一版配置", zap.Int("httpStatus", resp.StatusCode))
		return
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, configs.MaxResponseBytes))
	if err != nil {
		p.log.Warn("读取配置响应失败，沿用上一版配置", zap.Error(err))
		return
	}
	var env envelope
	if err := json.Unmarshal(body, &env); err != nil {
		p.log.Warn("解析配置响应失败，沿用上一版配置", zap.Error(err))
		return
	}
	if env.Code != 0 {
		p.halt(fmt.Sprintf("面板拒绝（code=%d）：%s", env.Code, env.Msg))
		return
	}
	if env.Data.Enable != 1 {
		p.halt("审查配置已停用")
		return
	}

	p.mu.Lock()
	rebuild := !p.applied || p.version != env.Data.Version
	if rebuild {
		p.applied = true
		p.version = env.Data.Version
		p.current = env.Data
	}
	p.mu.Unlock()

	if rebuild {
		p.onChange(env.Data)
	}
}

// halt 停止匹配（幂等：仅在状态迁移时回调），保留每 interval 重试拉取。
func (p *Puller) halt(reason string) {
	p.mu.Lock()
	wasApplied := p.applied
	p.applied = false
	p.mu.Unlock()
	if wasApplied {
		p.onHalt(reason)
	} else {
		p.log.Debug("配置仍不可用，继续重试拉取", zap.String("reason", reason))
	}
}
