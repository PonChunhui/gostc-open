package task

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"server/global"
	"server/model"
	"server/repository"

	"go.uber.org/zap"
)

// nodeMetricsScrape 周期抓取开启监控端点的节点 frps metricsServer（/metrics），
// 获取真实活跃连接数与注册代理数（frp 0.72 metricsServer，D）。
// 与 metricCollect 同节奏；节点未开启监控端点（MetricsPort=0）时零开销跳过。
func nodeMetricsScrape() {
	cfg := global.Config.Metric
	if !cfg.Enable {
		return
	}
	db, _, log := repository.Get("")
	// gen 查询未含新列，全量取节点后按 MetricsPort 过滤（节点数量级小）。
	nodes, _ := db.GostNode.Find()
	now := time.Now().Unix()
	window := "1m"
	if cfg.AggregateSec > 0 {
		window = fmt.Sprintf("%ds", cfg.AggregateSec)
	}
	client := &http.Client{Timeout: 5 * time.Second}
	for _, node := range nodes {
		if node.MetricsPort <= 0 {
			continue
		}
		active, proxies, err := scrapeNodeMetrics(client, *node)
		if err != nil {
			log.Debug("抓取节点监控指标失败", zap.String("node", node.Code), zap.Error(err))
			continue
		}
		recordCount(db, model.GOST_OBS_ORIGIN_KIND_NODE, node.Code, model.METRIC_ACTIVE_CONNECTIONS, active, now, window)
		recordCount(db, model.GOST_OBS_ORIGIN_KIND_NODE, node.Code, model.METRIC_PROXY_COUNT, proxies, now, window)
	}
}

// scrapeNodeMetrics 抓取单个节点的 /metrics（Basic Auth 凭据来自节点配置）。
func scrapeNodeMetrics(client *http.Client, node model.GostNode) (active, proxies float64, err error) {
	host, _ := node.GetAddress()
	url := fmt.Sprintf("http://%s/metrics", net.JoinHostPort(host, strconv.Itoa(node.MetricsPort)))
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return 0, 0, err
	}
	if node.MetricsUser != "" {
		req.SetBasicAuth(node.MetricsUser, node.MetricsPassword)
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, 0, fmt.Errorf("metrics endpoint returned %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return 0, 0, err
	}
	active, proxies = parseFrpsMetrics(string(body))
	return active, proxies, nil
}

// parseFrpsMetrics 最小 Prometheus 文本格式解析：只对已知指标族求和。
// 跳过注释行；指标名取 '{' 或空格前的部分；值取行末字段——
// label 内容（含转义）不影响求和，无需引入 expfmt 依赖。
func parseFrpsMetrics(text string) (active, proxies float64) {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name := line
		if i := strings.IndexAny(line, "{ "); i >= 0 {
			name = line[:i]
		}
		var target *float64
		switch name {
		case "frp_server_connection_counts":
			target = &active
		case "frp_server_proxy_counts":
			target = &proxies
		default:
			continue
		}
		fields := strings.Fields(line)
		v, err := strconv.ParseFloat(fields[len(fields)-1], 64)
		if err != nil {
			continue
		}
		*target += v
	}
	return active, proxies
}
