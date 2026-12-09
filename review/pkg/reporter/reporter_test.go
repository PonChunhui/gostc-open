package reporter

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"review/pkg/aggregator"

	"go.uber.org/zap"
)

func fastReporter(baseURL string, queueSize int) *Reporter {
	r := New(baseURL, "code-1", queueSize, zap.NewNop())
	r.backoffMin = 5 * time.Millisecond
	r.backoffMax = 20 * time.Millisecond
	return r
}

func sampleHit(snippet string) aggregator.Hit {
	return aggregator.Hit{
		Domain: "a.example.com", Keyword: "k1", Snippet: snippet,
		Direction: "req", Method: "GET", Path: "/x",
		RemoteAddr: "1.2.3.4:5678", GatewayId: "gw-1", Ts: 1730000000, Count: 3,
	}
}

func waitBody(t *testing.T, ch <-chan hitBody) hitBody {
	t.Helper()
	select {
	case b := <-ch:
		return b
	case <-time.After(3 * time.Second):
		t.Fatal("等待上报超时")
		return hitBody{}
	}
}

func TestReportSuccess(t *testing.T) {
	received := make(chan hitBody, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/open/review/hit" {
			t.Errorf("请求方法/路径错误: %s %s", r.Method, r.URL.Path)
		}
		if ct := r.Header.Get("Content-Type"); ct != "application/json" {
			t.Errorf("Content-Type 错误: %s", ct)
		}
		data, _ := io.ReadAll(r.Body)
		var b hitBody
		if err := json.Unmarshal(data, &b); err != nil {
			t.Errorf("body 解析失败: %v", err)
		}
		received <- b
		_, _ = w.Write([]byte(`{"code":0}`))
	}))
	defer srv.Close()

	r := fastReporter(srv.URL, 8)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go r.Run(ctx)

	r.Enqueue(sampleHit("evidence"))
	b := waitBody(t, received)
	if b.Code != "code-1" || b.Domain != "a.example.com" || b.Keyword != "k1" ||
		b.Direction != "req" || b.Method != "GET" || b.Path != "/x" ||
		b.RemoteAddr != "1.2.3.4:5678" || b.GatewayId != "gw-1" || b.Ts != 1730000000 || b.Count != 3 {
		t.Fatalf("§11.2 字段不符: %+v", b)
	}
	if b.Snippet != "evidence" {
		t.Fatalf("snippet 错误: %q", b.Snippet)
	}
}

func TestReportRetryOnHTTPFailure(t *testing.T) {
	var attempts atomic.Int32
	received := make(chan hitBody, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := attempts.Add(1)
		if n <= 2 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		data, _ := io.ReadAll(r.Body)
		var b hitBody
		_ = json.Unmarshal(data, &b)
		received <- b
		_, _ = w.Write([]byte(`{"code":0}`))
	}))
	defer srv.Close()

	r := fastReporter(srv.URL, 8)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go r.Run(ctx)

	r.Enqueue(sampleHit("evidence"))
	waitBody(t, received)
	if n := attempts.Load(); n != 3 {
		t.Fatalf("应重试至第 3 次成功，attempts=%d", n)
	}
}

func TestReportRetryOnEnvelopeFailure(t *testing.T) {
	var attempts atomic.Int32
	received := make(chan hitBody, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := attempts.Add(1)
		if n == 1 {
			_, _ = w.Write([]byte(`{"code":1,"msg":"db down"}`)) // 入库失败 → 审查器重试
			return
		}
		data, _ := io.ReadAll(r.Body)
		var b hitBody
		_ = json.Unmarshal(data, &b)
		received <- b
		_, _ = w.Write([]byte(`{"code":0}`))
	}))
	defer srv.Close()

	r := fastReporter(srv.URL, 8)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go r.Run(ctx)

	r.Enqueue(sampleHit("evidence"))
	waitBody(t, received)
	if n := attempts.Load(); n != 2 {
		t.Fatalf("code=1 应触发重试，attempts=%d", n)
	}
}

func TestReportBacklogAfterRecovery(t *testing.T) {
	// 面板先不可达（连接拒绝），恢复后积压按序补报
	var down atomic.Bool
	down.Store(true)
	received := make(chan hitBody, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if down.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		data, _ := io.ReadAll(r.Body)
		var b hitBody
		_ = json.Unmarshal(data, &b)
		received <- b
		_, _ = w.Write([]byte(`{"code":0}`))
	}))
	defer srv.Close()

	r := fastReporter(srv.URL, 8)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go r.Run(ctx)

	r.Enqueue(sampleHit("h1"))
	r.Enqueue(sampleHit("h2"))
	time.Sleep(30 * time.Millisecond) // 期间失败退避
	down.Store(false)
	b1 := waitBody(t, received)
	b2 := waitBody(t, received)
	if b1.Snippet != "h1" || b2.Snippet != "h2" {
		t.Fatalf("恢复后应按序补报积压，got %q %q", b1.Snippet, b2.Snippet)
	}
}

func TestReportSnippetTruncated(t *testing.T) {
	received := make(chan hitBody, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		var b hitBody
		_ = json.Unmarshal(data, &b)
		received <- b
		_, _ = w.Write([]byte(`{"code":0}`))
	}))
	defer srv.Close()

	r := fastReporter(srv.URL, 8)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go r.Run(ctx)

	r.Enqueue(sampleHit(strings.Repeat("a", 600)))
	b := waitBody(t, received)
	if len(b.Snippet) != 512 {
		t.Fatalf("snippet 应截断至 512 字节，got %d", len(b.Snippet))
	}
}

func TestTruncateSnippet(t *testing.T) {
	cases := []struct {
		name string
		in   string
		max  int
		want int // 期望字节数
	}{
		{"短串不截断", "abc", 512, 3},
		{"恰好上限", strings.Repeat("a", 512), 512, 512},
		{"超限截断", strings.Repeat("a", 600), 512, 512},
		{"多字节回退rune边界", strings.Repeat("测", 300), 512, 510}, // 512/3=170 个整 rune
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := TruncateSnippet(c.in, c.max)
			if len(got) != c.want {
				t.Fatalf("字节数期望 %d，got %d", c.want, len(got))
			}
			if !utf8.ValidString(got) {
				t.Fatal("截断后必须是合法 UTF-8")
			}
			if !strings.HasPrefix(c.in, got) {
				t.Fatal("截断必须保留前缀")
			}
		})
	}
}

func TestQueueFullDropOldest(t *testing.T) {
	r := New("http://127.0.0.1:0", "code-1", 2, zap.NewNop()) // 不启动 Run，队列只进不出
	h1, h2, h3 := sampleHit("h1"), sampleHit("h2"), sampleHit("h3")
	r.Enqueue(h1)
	r.Enqueue(h2)
	r.Enqueue(h3) // 满 → 丢最旧 h1
	if r.Dropped() != 1 {
		t.Fatalf("丢弃计数应为 1，got %d", r.Dropped())
	}
	if r.Pending() != 2 {
		t.Fatalf("队列应保留 2 项，got %d", r.Pending())
	}
	first := <-r.queue
	second := <-r.queue
	if first.Snippet != "h2" || second.Snippet != "h3" {
		t.Fatalf("应丢最旧留最新，got %q %q", first.Snippet, second.Snippet)
	}
}
