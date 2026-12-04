package service

import (
	"errors"
	frpprom "github.com/fatedier/frp/pkg/metrics/prometheus"
	"github.com/fatedier/frp/server/metrics"
	"github.com/lesismal/arpc"
	"sync/atomic"
	"time"
)

type Metrics struct {
	client          *arpc.Client
	clientCount     atomic.Int64
	tunnelCount     atomic.Int64
	connectionCount atomic.Int64
	// prom 同步喂 frp 的 Prometheus 采集器：InitMetrics 直接替换了全局
	// metrics.Server，绕过了 frp 的 aggregate 注册链；不 fan-out 的话
	// metricsServer 的 /metrics 端点恒为零值。
	prom metrics.ServerMetrics
}

func InitMetrics(client *arpc.Client) error {
	m := &Metrics{
		client: client,
		prom:   frpprom.ServerMetrics,
	}
	metrics.Server = m
	go m.reportLoad()
	return nil
}

func (m *Metrics) NewClient() {
	m.clientCount.Add(1)
	m.prom.NewClient()
}

func (m *Metrics) CloseClient() {
	m.clientCount.Add(-1)
	m.prom.CloseClient()
}

// NewProxy frp >= 0.67 接口新增 user/clientID 参数（节点负载统计无需使用）。
func (m *Metrics) NewProxy(name string, proxyType string, user string, clientID string) {
	m.tunnelCount.Add(1)
	m.prom.NewProxy(name, proxyType, user, clientID)
}

func (m *Metrics) CloseProxy(name string, proxyType string) {
	m.tunnelCount.Add(-1)
	m.prom.CloseProxy(name, proxyType)
}

func (m *Metrics) OpenConnection(name string, proxyType string) {
	m.connectionCount.Add(1)
	m.prom.OpenConnection(name, proxyType)
}

func (m *Metrics) CloseConnection(name string, proxyType string) {
	m.connectionCount.Add(-1)
	m.prom.CloseConnection(name, proxyType)
}

// NodeLoadData 节点实时负载上报数据
type NodeLoadData struct {
	ClientCount     int64 `json:"clientCount"`
	TunnelCount     int64 `json:"tunnelCount"`
	ConnectionCount int64 `json:"connectionCount"`
}

// reportLoad 定时上报节点负载，供服务端展示隧道使用情况
func (m *Metrics) reportLoad() {
	for {
		time.Sleep(time.Second * 10)
		if err := m.client.CheckState(); err != nil {
			if !errors.Is(err, arpc.ErrClientReconnecting) {
				return
			}
			continue
		}
		_ = m.client.CallAsync("rpc/node/load", NodeLoadData{
			ClientCount:     max(m.clientCount.Load(), 0),
			TunnelCount:     max(m.tunnelCount.Load(), 0),
			ConnectionCount: max(m.connectionCount.Load(), 0),
		}, func(c *arpc.Context, err error) {
		}, time.Second*5)
	}
}

type TrafficData struct {
	Name      string
	ProxyType string
	Total     int64
}

func (m *Metrics) AddTrafficIn(name string, proxyType string, trafficBytes int64) {
	m.prom.AddTrafficIn(name, proxyType, trafficBytes)
	_ = m.client.CallAsync("rpc/metrics/input", TrafficData{
		Name:      name,
		ProxyType: proxyType,
		Total:     trafficBytes,
	}, func(c *arpc.Context, err error) {
	}, time.Second*10)
}

func (m *Metrics) AddTrafficOut(name string, proxyType string, trafficBytes int64) {
	m.prom.AddTrafficOut(name, proxyType, trafficBytes)
	_ = m.client.CallAsync("rpc/metrics/output", TrafficData{
		Name:      name,
		ProxyType: proxyType,
		Total:     trafficBytes,
	}, func(c *arpc.Context, err error) {
	}, time.Second*10)
}
