package task

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"

	"server/model"
)

const frpsMetricsSample = `# HELP frp_server_client_counts The current client counts of frps
# TYPE frp_server_client_counts gauge
frp_server_client_counts 3
# HELP frp_server_proxy_counts The current proxy counts
# TYPE frp_server_proxy_counts gauge
frp_server_proxy_counts{type="tcp"} 5
frp_server_proxy_counts{type="http"} 2
# HELP frp_server_proxy_counts_detailed The current number of proxies grouped by type and name
# TYPE frp_server_proxy_counts_detailed gauge
frp_server_proxy_counts_detailed{name="a",type="tcp"} 1
frp_server_proxy_counts_detailed{name="b",type="tcp"} 1
# HELP frp_server_connection_counts The current connection counts
# TYPE frp_server_connection_counts gauge
frp_server_connection_counts{name="a",type="tcp"} 4
frp_server_connection_counts{name="b,escaped\"label",type="http"} 6
# HELP frp_server_traffic_in The total in traffic
# TYPE frp_server_traffic_in counter
frp_server_traffic_in{name="a",type="tcp"} 1024
`

func TestParseFrpsMetrics(t *testing.T) {
	active, proxies := parseFrpsMetrics(frpsMetricsSample)
	if active != 10 {
		t.Fatalf("active connections = %v, want 10", active)
	}
	if proxies != 7 {
		t.Fatalf("proxy count = %v, want 7 (detailed 族不得重复计入)", proxies)
	}
}

func TestParseFrpsMetricsEmpty(t *testing.T) {
	active, proxies := parseFrpsMetrics("# only comments\n\n")
	if active != 0 || proxies != 0 {
		t.Fatalf("empty text should yield zeros, got %v/%v", active, proxies)
	}
}

func TestScrapeNodeMetrics(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "mon" || pass != "secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path != "/metrics" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(frpsMetricsSample))
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(u.Port())

	node := model.GostNode{
		Address:         "127.0.0.1:9", // host 取自 Address，端口用 MetricsPort
		MetricsPort:     port,
		MetricsUser:     "mon",
		MetricsPassword: "secret",
	}
	active, proxies, err := scrapeNodeMetrics(srv.Client(), node)
	if err != nil {
		t.Fatalf("scrape failed: %v", err)
	}
	if active != 10 || proxies != 7 {
		t.Fatalf("got %v/%v, want 10/7", active, proxies)
	}

	// 凭据错误 → 401 → 报错不落指标。
	node.MetricsPassword = "wrong"
	if _, _, err := scrapeNodeMetrics(srv.Client(), node); err == nil {
		t.Fatal("expected error for wrong credentials")
	}
}
