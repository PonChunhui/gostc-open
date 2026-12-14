package common

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// parseUrl 的探测必须有总超时：面板黑洞时不能把节点重连路径挂住。
func TestParseURLTotalTimeoutOnSlowServer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(500 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	old := urlProbeTimeout
	urlProbeTimeout = 50 * time.Millisecond
	defer func() { urlProbeTimeout = old }()

	start := time.Now()
	got := parseUrl(srv.URL)
	elapsed := time.Since(start)

	if got != srv.URL {
		t.Fatalf("parseUrl = %q, want original %q", got, srv.URL)
	}
	if elapsed > 400*time.Millisecond {
		t.Fatalf("parseUrl took %s, want bounded by total timeout", elapsed)
	}
}

// 重定向链也要共用同一个总预算，而不是每跳各算一次。
func TestParseURLRedirectChainTotalTimeout(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(30 * time.Millisecond)
		http.Redirect(w, r, srv.URL+"/next", http.StatusFound)
	}))
	defer srv.Close()

	old := urlProbeTimeout
	urlProbeTimeout = 80 * time.Millisecond
	defer func() { urlProbeTimeout = old }()

	start := time.Now()
	_ = parseUrl(srv.URL)
	elapsed := time.Since(start)

	// 无总超时时 10 跳 × 30ms = 300ms；有总超时应明显更短。
	if elapsed > 200*time.Millisecond {
		t.Fatalf("redirect chain took %s, want shared deadline", elapsed)
	}
}
