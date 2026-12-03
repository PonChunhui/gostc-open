package proxy

import (
	"io"
	"net/http"
	"net/http/httputil"
	"sync"

	"proxy/pkg/review"
)

// 隧道审查一期 Step4：网关只采样，关键词逻辑在审查器（PRD §3/§4 R2）。
// 关闭态（review 未启用）仅一次原子读即返回，不包装、不分配，零额外开销。

// sampleRequest Rewrite 内请求采样：包装 r.Out.Body 为 capped tee，仅复制前 N 字节；
// body 为 nil（GET 等）也入队头事件（snippet 空）。
func sampleRequest(r *httputil.ProxyRequest) {
	n := review.SampleBytes()
	if n <= 0 || r == nil || r.In == nil || r.Out == nil {
		return
	}
	ev := review.Event{
		Domain:     r.In.Host,
		Direction:  "req",
		Method:     r.In.Method,
		RemoteAddr: r.In.RemoteAddr,
		StatusCode: 0, // 契约：req 恒 0
	}
	if r.In.URL != nil {
		ev.Path = r.In.URL.Path
	}
	if r.Out.Body == nil {
		review.Enqueue(ev)
		return
	}
	r.Out.Body = newCappedTee(r.Out.Body, n, ev)
}

// sampleResponse ModifyResponse 内响应采样（101 由调用方先行跳过；流式响应同样只采前缀）。
func sampleResponse(resp *http.Response) {
	n := review.SampleBytes()
	if n <= 0 || resp == nil || resp.Body == nil {
		return
	}
	ev := review.Event{
		Direction:  "resp",
		StatusCode: resp.StatusCode,
	}
	if req := resp.Request; req != nil {
		ev.Domain = req.Header.Get("X-Forwarded-Host")
		if ev.Domain == "" {
			ev.Domain = req.Host
		}
		if ev.Domain == "" && req.URL != nil {
			ev.Domain = req.URL.Host
		}
		ev.Method = req.Method
		ev.RemoteAddr = req.RemoteAddr
		if req.URL != nil {
			ev.Path = req.URL.Path
		}
	}
	resp.Body = newCappedTee(resp.Body, n, ev)
}

// cappedTee 自定义 io.ReadCloser：全部字节原样透传给原消费者（Read 原样返回底层
// (n, err)，不截断/不改变原始流），仅前 limit 字节复制到 buf；读满 limit 或
// EOF/读错误/Close 时把已捕获前缀作为镜像事件入队（恰好一次）。
type cappedTee struct {
	src   io.ReadCloser
	limit int
	ev    review.Event

	mu   sync.Mutex // Read 与 Close 可能来自不同 goroutine
	buf  []byte
	done bool
}

func newCappedTee(src io.ReadCloser, limit int, ev review.Event) *cappedTee {
	return &cappedTee{src: src, limit: limit, ev: ev, buf: make([]byte, 0, limit)}
}

func (t *cappedTee) Read(p []byte) (int, error) {
	n, err := t.src.Read(p)
	if n > 0 || err != nil {
		t.mu.Lock()
		if n > 0 && !t.done && len(t.buf) < t.limit {
			remain := t.limit - len(t.buf)
			take := n
			if take > remain {
				take = remain
			}
			t.buf = append(t.buf, p[:take]...)
			if len(t.buf) >= t.limit {
				t.emitLocked() // 读满 N：立即入队，不等流结束（大 body/流式只采前缀）
			}
		}
		if err != nil {
			t.emitLocked() // EOF/读错误：入队已捕获前缀
		}
		t.mu.Unlock()
	}
	return n, err
}

func (t *cappedTee) Close() error {
	t.mu.Lock()
	t.emitLocked() // 流被提前关闭（取消/异常）也要入队已捕获前缀
	t.mu.Unlock()
	return t.src.Close()
}

// emitLocked 恰好一次入队；recover 兜底，镜像 panic 不得冒泡到请求路径。
func (t *cappedTee) emitLocked() {
	if t.done {
		return
	}
	t.done = true
	ev := t.ev
	ev.Snippet = string(t.buf)
	defer func() { _ = recover() }()
	review.Enqueue(ev)
}
