package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"server/global"
	"server/model"
	"server/repository/query"
	"server/service/common/frpwire"
	"server/service/common/warn_msg"
	"strconv"
	"time"

	v1 "github.com/fatedier/frp/pkg/config/v1"
	"github.com/lesismal/arpc"
	"go.uber.org/zap"
)

type ARpcClientEngine struct {
	code   string
	client *arpc.Client
}

func (e *ARpcClientEngine) IsRunning() bool {
	return e.client.CheckState() == nil
}

func NewARpcClientEngine(code string, client *arpc.Client) *ARpcClientEngine {
	return &ARpcClientEngine{code: code, client: client}
}

func (e *ARpcClientEngine) Stop(msg string) {
	_ = e.client.CallAsync("stop", msg, func(c *arpc.Context, err error) {

	}, time.Second*30)
}

func (e *ARpcClientEngine) Logger() ([]ClientLogEntry, error) {
	var logs []ClientLogEntry
	if err := e.client.Call("logger", nil, &logs, time.Second*10); err != nil {
		return nil, err
	}
	return logs, nil
}

func (e *ARpcClientEngine) PortCheck(tx *query.Query, ip, port string) error {
	var relay string
	if err := e.client.Call("port_check", port, &relay, time.Second*5); err != nil {
		return err
	}
	if relay != "success" {
		return errors.New(relay)
	}
	return nil
}

// buildHealthCheck 由表单字段构造 frp 健康检查配置；类型为空或间隔≤0 时不启用。
func buildHealthCheck(hcType, path string, interval, timeout, maxFailed int) v1.HealthCheckConfig {
	if hcType == "" || interval <= 0 {
		return v1.HealthCheckConfig{}
	}
	return v1.HealthCheckConfig{
		Type:            hcType,
		Path:            path,
		IntervalSeconds: interval,
		TimeoutSeconds:  timeout,
		MaxFailed:       maxFailed,
	}
}

// forwardBandwidth 端口转发带宽统一按套餐限速（用户侧不再自定义带宽）。
// 恒用套餐 Limiter（mbps→KB），mode=server 由服务端限速；忽略 forward.BandwidthLimit/BandwidthMode 历史值。
func forwardBandwidth(forward model.GostClientForward) (limit, mode string) {
	limit = fmt.Sprintf("%dKB", forward.Limiter*128)
	mode = "server"
	return limit, mode
}

// nodePolicy 按节点策略剥离复用器/范围端口：节点禁止(AllowMultiplexer/AllowPortRange!=1)时
// 返回空值，动态生效且不改写转发记录的历史值。允许(==1)时保留用户设置。
func nodePolicy(forward model.GostClientForward) (mux, portRange string) {
	mux = forward.Multiplexer
	if forward.Node.AllowMultiplexer != 1 {
		mux = ""
	}
	portRange = forward.PortRange
	if forward.Node.AllowPortRange != 1 {
		portRange = ""
	}
	return mux, portRange
}

// tunnelMetadatas 构造代理 Metadatas：鉴权信息 + QoS 限制（B）。
// r_limiter（并发上限）→ maxConn；conn_rate（新建连接速率/秒）→ rLimiter，
// 由节点侧 frp 补丁（server/proxy/proxy.go NewProxy）读取并执行；0 值不下发。
func tunnelMetadatas(auth model.GostAuth, cfg model.GostClientConfig) map[string]string {
	meta := map[string]string{
		"user":     auth.User,
		"password": auth.Password,
	}
	if cfg.RLimiter > 0 {
		meta["maxConn"] = strconv.Itoa(cfg.RLimiter)
	}
	if cfg.ConnRate > 0 {
		meta["rLimiter"] = strconv.Itoa(cfg.ConnRate)
	}
	return meta
}

// admissionIPSet 白名单启用（WhiteEnable==1）且非空时下发 ipSet（B），
// 节点本地拒绝白名单外连接；平台 NewUserConn 插件校验保留作纵深防御。
func admissionIPSet(meta map[string]string, adm model.GostClientAdmission) {
	if adm.WhiteEnable != 1 {
		return
	}
	list := adm.GetWhiteList()
	if len(list) == 0 {
		return
	}
	if data, err := json.Marshal(list); err == nil {
		meta["ipSet"] = string(data)
	}
}

// proxyProtocolVersion H：ProxyProtocol 列 0=关闭 1=v1 2=v2。
func proxyProtocolVersion(v int) string {
	switch v {
	case 1:
		return "v1"
	case 2:
		return "v2"
	default:
		return ""
	}
}

// resolveLoadBalancer 解析成员隧道的负载均衡注入。
// 托管组（groupCode 非空）：以组实体为准，Group=组 Code（全局唯一，防跨用户碰撞）、GroupKey=组密钥；
// 组被停用（Enable!=1）时不注入负载均衡。未入组时回退旧版自由文本字段（向后兼容）。
func resolveLoadBalancer(tx *query.Query, groupCode, legacyGroup, legacyKey string) v1.LoadBalancerConfig {
	if groupCode != "" {
		group, _ := tx.GostLoadBalancerGroup.Where(tx.GostLoadBalancerGroup.Code.Eq(groupCode)).First()
		if group != nil && group.Enable == 1 {
			return v1.LoadBalancerConfig{Group: group.Code, GroupKey: group.GroupKey}
		}
		return v1.LoadBalancerConfig{}
	}
	return v1.LoadBalancerConfig{Group: legacyGroup, GroupKey: legacyKey}
}

func (e *ARpcClientEngine) HostConfig(tx *query.Query, hostCode string) error {
	host, err := tx.GostClientHost.Preload(tx.GostClientHost.Node).Where(tx.GostClientHost.Code.Eq(hostCode)).First()
	if err != nil {
		return err
	}
	warnMsg := warn_msg.GetHostWarnMsg(*host)
	if warnMsg != "" {
		_ = e.RemoveHost(tx, *host, host.Node)
		return errors.New(warnMsg)
	}
	auth, err := tx.GostAuth.Where(tx.GostAuth.TunnelCode.Eq(hostCode)).First()
	if err != nil {
		return err
	}
	var data = buildHostConfig(tx, *host, *auth)

	retryPush("client", e.code, func() error {
		var relay string
		if err := e.client.Call("host_config", data, &relay, time.Second*30); err != nil {
			global.Logger.Error("send message fail", zap.Error(err))
			return err
		}
		if relay != "success" {
			global.Logger.Error("send message fail", zap.String("relay", relay))
			return relayErr(relay)
		}
		return nil
	})
	return nil
}

func (e *ARpcClientEngine) RemoveHost(tx *query.Query, host model.GostClientHost, node model.GostNode) error {
	retryPush("client", e.code, func() error {
		var relay string
		if err := e.client.Call("remove_config", host.Code, &relay, time.Second*30); err != nil {
			global.Logger.Error("send message fail", zap.Error(err))
			return err
		}
		if relay != "success" {
			global.Logger.Error("send message fail", zap.String("relay", relay))
			return relayErr(relay)
		}
		return nil
	})
	return nil
}

func (e *ARpcClientEngine) ForwardConfig(tx *query.Query, forwardCode string) error {
	forward, err := tx.GostClientForward.Preload(tx.GostClientForward.Node).Where(tx.GostClientForward.Code.Eq(forwardCode)).First()
	if err != nil {
		return err
	}
	warnMsg := warn_msg.GetForwardWarnMsg(*forward)
	if warnMsg != "" {
		_ = e.RemoveForward(tx, *forward)
		return errors.New(warnMsg)
	}

	auth, err := tx.GostAuth.Where(tx.GostAuth.TunnelCode.Eq(forwardCode)).First()
	if err != nil {
		return err
	}

	var data = buildForwardConfig(tx, *forward, *auth)

	retryPush("client", e.code, func() error {
		var relay string
		if err := e.client.Call("forward_config", data, &relay, time.Second*30); err != nil {
			global.Logger.Error("send message fail", zap.Error(err))
			return err
		}
		if relay != "success" {
			global.Logger.Error("send message fail", zap.String("relay", relay))
			return relayErr(relay)
		}
		return nil
	})
	return nil
}

func (e *ARpcClientEngine) RemoveForward(tx *query.Query, forward model.GostClientForward) error {
	retryPush("client", e.code, func() error {
		var relay string
		if err := e.client.Call("remove_config", forward.Code, &relay, time.Second*30); err != nil {
			global.Logger.Error("send message fail", zap.Error(err))
			return err
		}
		if relay != "success" {
			global.Logger.Error("send message fail", zap.String("relay", relay))
			return relayErr(relay)
		}
		return nil
	})
	return nil
}

func (e *ARpcClientEngine) TunnelConfig(tx *query.Query, tunnelCode string) error {
	tunnel, err := tx.GostClientTunnel.Preload(tx.GostClientTunnel.Node).Where(tx.GostClientTunnel.Code.Eq(tunnelCode)).First()
	if err != nil {
		return err
	}
	warnMsg := warn_msg.GetTunnelWarnMsg(*tunnel)
	if warnMsg != "" {
		_ = e.RemoveTunnel(tx, *tunnel, tunnel.Node)
		return errors.New(warnMsg)
	}
	auth, err := tx.GostAuth.Where(tx.GostAuth.TunnelCode.Eq(tunnelCode)).First()
	if err != nil {
		return err
	}
	var data = buildTunnelConfig(tx, *tunnel, *auth)

	retryPush("client", e.code, func() error {
		var relay string
		if err := e.client.Call("tunnel_config", data, &relay, time.Second*30); err != nil {
			global.Logger.Error("send message fail", zap.Error(err))
			return err
		}
		if relay != "success" {
			global.Logger.Error("send message fail", zap.String("relay", relay))
			return relayErr(relay)
		}
		return nil
	})
	return nil
}

func (e *ARpcClientEngine) RemoveTunnel(tx *query.Query, tunnel model.GostClientTunnel, node model.GostNode) error {
	retryPush("client", e.code, func() error {
		var relay string
		if err := e.client.Call("remove_config", tunnel.Code, &relay, time.Second*30); err != nil {
			global.Logger.Error("send message fail", zap.Error(err))
			return err
		}
		if relay != "success" {
			global.Logger.Error("send message fail", zap.String("relay", relay))
			return relayErr(relay)
		}
		return nil
	})
	return nil
}

func (e *ARpcClientEngine) P2PConfig(tx *query.Query, p2pCode string) error {
	p2p, err := tx.GostClientP2P.Preload(tx.GostClientP2P.Node).Where(tx.GostClientP2P.Code.Eq(p2pCode)).First()
	if err != nil {
		return err
	}
	warnMsg := warn_msg.GetP2PWarnMsg(*p2p)
	if warnMsg != "" {
		_ = e.RemoveP2P(tx, *p2p)
		return errors.New(warnMsg)
	}

	auth, err := tx.GostAuth.Where(tx.GostAuth.TunnelCode.Eq(p2p.Code)).First()
	if auth == nil {
		return err
	}

	var data = buildP2PConfig(tx, *p2p, *auth)

	retryPush("client", e.code, func() error {
		var relay string
		if err := e.client.Call("p2p_config", data, &relay, time.Second*30); err != nil {
			global.Logger.Error("send message fail", zap.Error(err))
			return err
		}
		if relay != "success" {
			global.Logger.Error("send message fail", zap.String("relay", relay))
			return relayErr(relay)
		}
		return nil
	})
	return nil
}

func (e *ARpcClientEngine) RemoveP2P(tx *query.Query, p2p model.GostClientP2P) error {
	retryPush("client", e.code, func() error {
		var relay string
		if err := e.client.Call("remove_config", p2p.Code, &relay, time.Second*30); err != nil {
			global.Logger.Error("send message fail", zap.Error(err))
			return err
		}
		if relay != "success" {
			global.Logger.Error("send message fail", zap.String("relay", relay))
			return relayErr(relay)
		}
		return nil
	})
	return nil
}

func (e *ARpcClientEngine) ProxyConfig(tx *query.Query, proxyCode string) error {
	proxy, err := tx.GostClientProxy.Preload(tx.GostClientProxy.Node).Where(tx.GostClientProxy.Code.Eq(proxyCode)).First()
	if err != nil {
		return err
	}
	warnMsg := warn_msg.GetProxyWarnMsg(*proxy)
	if warnMsg != "" {
		_ = e.RemoveProxy(tx, *proxy)
		return errors.New(warnMsg)
	}

	auth, err := tx.GostAuth.Where(tx.GostAuth.TunnelCode.Eq(proxyCode)).First()
	if err != nil {
		return err
	}

	var data = buildProxyConfig(tx, *proxy, *auth)

	retryPush("client", e.code, func() error {
		var relay string
		if err := e.client.Call("proxy_config", data, &relay, time.Second*30); err != nil {
			global.Logger.Error("send message fail", zap.Error(err))
			return err
		}
		if relay != "success" {
			global.Logger.Error("send message fail", zap.String("relay", relay))
			return relayErr(relay)
		}
		return nil
	})
	return nil
}

func (e *ARpcClientEngine) RemoveProxy(tx *query.Query, proxy model.GostClientProxy) error {
	retryPush("client", e.code, func() error {
		var relay string
		if err := e.client.Call("remove_config", proxy.Code, &relay, time.Second*30); err != nil {
			global.Logger.Error("send message fail", zap.Error(err))
			return err
		}
		if relay != "success" {
			global.Logger.Error("send message fail", zap.String("relay", relay))
			return relayErr(relay)
		}
		return nil
	})
	return nil
}

// GenerateServerCommonCfg 构造隧道公共 frpc 配置（节点地址/token/鉴权 metas/传输层）。
// 托管推送与官方 frpc 配置导出共用，确保两者语义一致。
func GenerateServerCommonCfg(poolCount int, node model.GostNode, auth model.GostAuth, clientKey string) v1.ClientCommonConfig {
	serverAddr, serverPort := node.GetAddress()
	cfg := v1.ClientCommonConfig{
		// E：ClientID=隧道 key，节点侧可按客户端标识区分连接（0.67+）。
		// 注意：仅托管侧（每隧道单实例）可注入固定 ClientID；visitor 侧禁止，
		// 见 frpwire 包注释（frps 显式 ClientID 唯一性约束，PRD B1）。
		ClientID: clientKey,
		Auth: v1.AuthClientConfig{
			Token: node.Code,
		},
		ServerAddr: serverAddr,
		ServerPort: serverPort,
		Transport: v1.ClientTransportConfig{
			Protocol:  node.Protocol,
			PoolCount: poolCount,
			// 一期 FR1：调短 frpc 心跳与 tcpmux keepalive，加快客户端对节点静默死亡的感知
			// （内核默认心跳 30s/90s、tcpmux keepalive 30s；tcpmux 开启时应用层心跳默认禁用）。
			HeartbeatInterval:       int64(global.Config.Health.HeartbeatIntervalSecOr()),
			HeartbeatTimeout:        int64(global.Config.Health.HeartbeatTimeoutSecOr()),
			TCPMuxKeepaliveInterval: int64(global.Config.Health.HeartbeatIntervalSecOr()),
		},
		Metadatas: map[string]string{
			"user":     auth.User,
			"password": auth.Password,
		},
		LoginFailExit:     new(bool),
		NatHoleSTUNServer: global.Config.P2PStunServer,
	}
	// R1：wire protocol（C）与数据面 TLS（E2/H）经共享注入，与 visitor 侧保持一致。
	frpwire.ApplyWireTLS(&cfg.Transport, node.WireProtocol)
	return cfg
}
