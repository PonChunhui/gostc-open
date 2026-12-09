package puller

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"go.uber.org/zap"
)

// panel 可切换响应的模拟面板。
type panel struct {
	mu     sync.Mutex
	status int
	body   string
}

func (p *panel) set(status int, body string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.status, p.body = status, body
}

func (p *panel) handler(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/api/v1/open/review/config" || r.URL.Query().Get("code") != "code-1" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	p.mu.Lock()
	status, body := p.status, p.body
	p.mu.Unlock()
	w.WriteHeader(status)
	_, _ = w.Write([]byte(body))
}

func okBody(version int64, action, enable int) string {
	return `{"code":0,"data":{"keywords":["k1","k2"],"action":` + strconv.Itoa(action) +
		`,"enable":` + strconv.Itoa(enable) + `,"version":` + strconv.FormatInt(version, 10) + `}}`
}

type recorder struct {
	mu       sync.Mutex
	changes  []Config
	halts    []string
}

func (rec *recorder) onChange(c Config) {
	rec.mu.Lock()
	defer rec.mu.Unlock()
	rec.changes = append(rec.changes, c)
}

func (rec *recorder) onHalt(reason string) {
	rec.mu.Lock()
	defer rec.mu.Unlock()
	rec.halts = append(rec.halts, reason)
}

func (rec *recorder) counts() (int, int) {
	rec.mu.Lock()
	defer rec.mu.Unlock()
	return len(rec.changes), len(rec.halts)
}

func newTestPuller(url string, rec *recorder) *Puller {
	return New(url, "code-1", time.Second, zap.NewNop(), rec.onChange, rec.onHalt)
}

func TestVersionChangeRebuild(t *testing.T) {
	p := &panel{}
	p.set(http.StatusOK, okBody(100, 1, 1))
	srv := httptest.NewServer(http.HandlerFunc(p.handler))
	defer srv.Close()

	rec := &recorder{}
	pull := newTestPuller(srv.URL, rec)
	ctx := context.Background()

	pull.FetchOnce(ctx) // 首次应用 v100
	pull.FetchOnce(ctx) // 同 version 不重建
	if c, h := rec.counts(); c != 1 || h != 0 {
		t.Fatalf("同 version 不应重建: changes=%d halts=%d", c, h)
	}
	if rec.changes[0].Version != 100 || rec.changes[0].Action != 1 || len(rec.changes[0].Keywords) != 2 {
		t.Fatalf("配置透传错误: %+v", rec.changes[0])
	}

	p.set(http.StatusOK, okBody(200, 2, 1)) // version 变化 + action=2
	pull.FetchOnce(ctx)
	if c, h := rec.counts(); c != 2 || h != 0 {
		t.Fatalf("version 变化应重建: changes=%d halts=%d", c, h)
	}
	if rec.changes[1].Version != 200 || rec.changes[1].Action != 2 {
		t.Fatalf("action 必须以面板配置为准: %+v", rec.changes[1])
	}
}

func Test401StopsMatchingAndResumeRebuilds(t *testing.T) {
	p := &panel{}
	p.set(http.StatusOK, okBody(100, 1, 1))
	srv := httptest.NewServer(http.HandlerFunc(p.handler))
	defer srv.Close()

	rec := &recorder{}
	pull := newTestPuller(srv.URL, rec)
	ctx := context.Background()
	pull.FetchOnce(ctx)

	p.set(http.StatusUnauthorized, `{"code":1,"msg":"审查配置编号无效"}`)
	pull.FetchOnce(ctx)
	pull.FetchOnce(ctx) // 重复 401 幂等
	if c, h := rec.counts(); c != 1 || h != 1 {
		t.Fatalf("401 应停止匹配一次: changes=%d halts=%d", c, h)
	}
	pull.mu.Lock()
	applied := pull.applied
	pull.mu.Unlock()
	if applied {
		t.Fatal("401 后 applied 应为 false")
	}

	// 恢复后即使 version 相同也须重建（从停用恢复）
	p.set(http.StatusOK, okBody(100, 1, 1))
	pull.FetchOnce(ctx)
	if c, h := rec.counts(); c != 2 || h != 1 {
		t.Fatalf("恢复后应重建匹配器: changes=%d halts=%d", c, h)
	}
}

func TestNonZeroCodeStopsMatching(t *testing.T) {
	p := &panel{}
	p.set(http.StatusOK, okBody(100, 1, 1))
	srv := httptest.NewServer(http.HandlerFunc(p.handler))
	defer srv.Close()

	rec := &recorder{}
	pull := newTestPuller(srv.URL, rec)
	ctx := context.Background()
	pull.FetchOnce(ctx)

	p.set(http.StatusOK, `{"code":1,"msg":"配置不存在"}`)
	pull.FetchOnce(ctx)
	if _, h := rec.counts(); h != 1 {
		t.Fatalf("code!=0 应停止匹配, halts=%d", h)
	}
}

func TestDisabledStopsMatching(t *testing.T) {
	p := &panel{}
	p.set(http.StatusOK, okBody(100, 1, 1))
	srv := httptest.NewServer(http.HandlerFunc(p.handler))
	defer srv.Close()

	rec := &recorder{}
	pull := newTestPuller(srv.URL, rec)
	ctx := context.Background()
	pull.FetchOnce(ctx)

	p.set(http.StatusOK, okBody(101, 1, 0)) // enable=0
	pull.FetchOnce(ctx)
	if c, h := rec.counts(); c != 1 || h != 1 {
		t.Fatalf("停用应停止匹配: changes=%d halts=%d", c, h)
	}
}

func TestNetworkErrorKeepsLastConfig(t *testing.T) {
	p := &panel{}
	p.set(http.StatusOK, okBody(100, 2, 1))
	srv := httptest.NewServer(http.HandlerFunc(p.handler))

	rec := &recorder{}
	pull := newTestPuller(srv.URL, rec)
	ctx := context.Background()
	pull.FetchOnce(ctx)
	srv.Close() // 面板不可达

	pull.FetchOnce(ctx)
	pull.FetchOnce(ctx)
	if c, h := rec.counts(); c != 1 || h != 0 {
		t.Fatalf("网络错误不得停止匹配或重建: changes=%d halts=%d", c, h)
	}
	pull.mu.Lock()
	applied, version, action := pull.applied, pull.current.Version, pull.current.Action
	pull.mu.Unlock()
	if !applied || version != 100 || action != 2 {
		t.Fatalf("应沿用上一版配置（含 action，不自行升级/降级）: applied=%v version=%d action=%d", applied, version, action)
	}
}

func TestBadResponseKeepsLastConfig(t *testing.T) {
	p := &panel{}
	p.set(http.StatusOK, okBody(100, 1, 1))
	srv := httptest.NewServer(http.HandlerFunc(p.handler))
	defer srv.Close()

	rec := &recorder{}
	pull := newTestPuller(srv.URL, rec)
	ctx := context.Background()
	pull.FetchOnce(ctx)

	for _, body := range []string{"not-json", `{"code":0,"data":{"keywords":"bad-type"}}`} {
		p.set(http.StatusOK, body)
		pull.FetchOnce(ctx)
	}
	p.set(http.StatusInternalServerError, "boom")
	pull.FetchOnce(ctx)

	if c, h := rec.counts(); c != 1 || h != 0 {
		t.Fatalf("坏响应/5xx 应沿用上一版配置: changes=%d halts=%d", c, h)
	}
	pull.mu.Lock()
	applied := pull.applied
	pull.mu.Unlock()
	if !applied {
		t.Fatal("坏响应后仍应处于已应用状态")
	}
}

func TestFirstFetch404NoCrash(t *testing.T) {
	p := &panel{}
	p.set(http.StatusNotFound, `{"code":1,"msg":"not found"}`)
	srv := httptest.NewServer(http.HandlerFunc(p.handler))
	defer srv.Close()

	rec := &recorder{}
	pull := newTestPuller(srv.URL, rec)
	pull.FetchOnce(context.Background()) // 无上一版配置时 404 不崩溃、不回调
	if c, h := rec.counts(); c != 0 || h != 0 {
		t.Fatalf("首次 404 不应回调: changes=%d halts=%d", c, h)
	}
}
