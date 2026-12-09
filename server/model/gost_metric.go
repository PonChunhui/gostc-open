package model

// 指标名称。
const (
	METRIC_CONNECTIONS  = "connections"  // 当前连接数（gauge）
	METRIC_INPUT_RATE   = "input_rate"   // 上行速率 bytes/s
	METRIC_OUTPUT_RATE  = "output_rate"  // 下行速率 bytes/s
	METRIC_TUNNEL_COUNT = "tunnel_count" // 隧道数
	METRIC_CLIENT_COUNT = "client_count" // 在线客户端数
	// D：来自节点 frps metricsServer（/metrics）的真实活跃指标。
	METRIC_ACTIVE_CONNECTIONS = "active_connections" // frps 当前活跃用户连接数（gauge）
	METRIC_PROXY_COUNT        = "proxy_count"        // frps 当前注册代理数（gauge）
)

// GostMetric 聚合后的历史指标时序（按窗口落库，供历史曲线查询）。
type GostMetric struct {
	Base
	// 历史曲线查询 (origin_kind, origin_code, metric, ts 范围 + ts 排序) 走组合索引，
	// 避免大表下规划器误选低选择性单列索引导致的全索引扫描。
	OriginKind int     `gorm:"column:origin_kind;index:idx_gost_metric_query,priority:1"`
	OriginCode string  `gorm:"column:origin_code;size:100;index:idx_gost_metric_query,priority:2"`
	Metric     string  `gorm:"column:metric;size:50;index:idx_gost_metric_query,priority:3"`
	Value      float64 `gorm:"column:value"`
	Window     string  `gorm:"column:window;size:20"`                        // 聚合窗口，如 1m/5m/1h
	Ts         int64   `gorm:"column:ts;index;index:idx_gost_metric_query,priority:4"` // 窗口时间戳（秒）；独立索引供按 ts 清理
}
