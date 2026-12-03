// Package reporter 命中上报（PRD R3 / §11.2 POST hit）。
// 有界重试队列＋指数退避；面板恢复后按序补报；队列满丢最旧＋计数日志。
// snippet 入队前截断 ≤512 字节；日志只输出 domain/keyword/计数，绝不输出 snippet。
package reporter

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"review/configs"
	"review/pkg/aggregator"

	"go.uber.org/zap"
)

// hitBody §11.2 POST hit 请求体（冻结契约）。
type hitBody struct {
	Code       string `json:"code"`
	Domain     string `json:"domain"`
	Keyword    string `json:"keyword"`
	Snippet    string `json:"snippet"`
	Direction  string `json:"direction"`
	Method     string `json:"method"`
	Path       string `json:"path"`
	RemoteAddr string `json:"remoteAddr"`
	GatewayId  string `json:"gatewayId"`
	Ts         int64  `json:"ts"`
	Count      int    `json:"count"`
}

// Reporter 上报器。
type Reporter struct {
	url        string
	code       string
	client     *http.Client
	log        *zap.Logger
	queue      chan aggregator.Hit
	backoffMin time.Duration
	backoffMax time.Duration

	dropped     atomic.Int64
	dropMu      sync.Mutex
	lastDropLog time.Time
}

// New 创建上报器。baseURL 为面板地址（无尾斜杠），queueSize ≤0 时取默认。
func New(baseURL, code string, queueSize int, log *zap.Logger) *Reporter {
	if queueSize <= 0 {
		queueSize = configs.ReportQueueSize
	}
	return &Reporter{
		url:        baseURL + "/api/v1/open/review/hit",
		code:       code,
		client:     &http.Client{Timeout: configs.HTTPTimeout},
		log:        log,
		queue:      make(chan aggregator.Hit, queueSize),
		backoffMin: configs.ReportBackoffMin,
		backoffMax: configs.ReportBackoffMax,
	}
}

// Enqueue 非阻塞入队（供 aggregator 窗口末回调）。满则丢最旧＋计数。
func (r *Reporter) Enqueue(h aggregator.Hit) {
	h.Snippet = TruncateSnippet(h.Snippet, configs.SnippetMaxBytes)
	select {
	case r.queue <- h:
		return
	default:
	}
	// 队列满：丢弃最旧，腾位给最新
	select {
	case <-r.queue:
		r.countDrop()
	default:
	}
	select {
	case r.queue <- h:
	default:
		r.countDrop() // 极端竞态：腾位后仍满，丢弃当前项
	}
}

// Pending 返回队列中待上报数量（退出补报宽限判断用）。
func (r *Reporter) Pending() int { return len(r.queue) }

// Dropped 返回累计丢弃数。
func (r *Reporter) Dropped() int64 { return r.dropped.Load() }

func (r *Reporter) countDrop() {
	n := r.dropped.Add(1)
	r.dropMu.Lock()
	if time.Since(r.lastDropLog) >= 5*time.Second {
		r.lastDropLog = time.Now()
		r.log.Warn("上报队列已满，丢弃最旧命中", zap.Int64("droppedTotal", n))
	}
	r.dropMu.Unlock()
}

// Run 阻塞运行上报循环：逐项 POST，失败指数退避重试同一项（期间新命中继续入队），
// 面板恢复后按序补报积压，直到 ctx 取消。
func (r *Reporter) Run(ctx context.Context) {
	backoff := r.backoffMin
	for {
		var h aggregator.Hit
		select {
		case <-ctx.Done():
			return
		case h = <-r.queue:
		}
		for {
			err := r.post(ctx, h)
			if err == nil {
				r.log.Info("命中上报成功",
					zap.String("domain", h.Domain), zap.String("keyword", h.Keyword), zap.Int("count", h.Count))
				backoff = r.backoffMin
				break
			}
			if ctx.Err() != nil {
				return
			}
			r.log.Warn("命中上报失败，退避重试",
				zap.String("domain", h.Domain), zap.String("keyword", h.Keyword), zap.Int("count", h.Count),
				zap.Duration("backoff", backoff), zap.Error(err))
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff):
			}
			backoff *= 2
			if backoff > r.backoffMax {
				backoff = r.backoffMax
			}
		}
	}
}

// post 单次上报；HTTP 200 且信封 code==0 视为成功，其余（含 code==1 入库失败）返回错误触发重试。
func (r *Reporter) post(ctx context.Context, h aggregator.Hit) error {
	body, err := json.Marshal(hitBody{
		Code:       r.code,
		Domain:     h.Domain,
		Keyword:    h.Keyword,
		Snippet:    h.Snippet,
		Direction:  h.Direction,
		Method:     h.Method,
		Path:       h.Path,
		RemoteAddr: h.RemoteAddr,
		GatewayId:  h.GatewayId,
		Ts:         h.Ts,
		Count:      h.Count,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := r.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, configs.MaxResponseBytes))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("面板 HTTP %d", resp.StatusCode)
	}
	var env struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.Unmarshal(data, &env); err != nil {
		return fmt.Errorf("面板响应解析失败: %w", err)
	}
	if env.Code != 0 {
		return fmt.Errorf("面板入库失败 code=%d msg=%s", env.Code, env.Msg)
	}
	return nil
}

// TruncateSnippet 将 snippet 截断至 ≤max 字节，回退到 UTF-8 rune 边界保证合法字符串。
func TruncateSnippet(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	b := []byte(s)[:max]
	for len(b) > 0 && !utf8.Valid(b) {
		b = b[:len(b)-1]
	}
	return string(b)
}
