package engine

// frpc_export.go 一键导出 frpc 官方客户端配置（frpc.toml）。
//
// 设计：复用托管推送的配置构造（buildXConfig + GenerateServerCommonCfg），再按客户端
// event.Apply* 的物化语义生成最终 frpc 配置，最后序列化为 TOML。导出配置与 gostc 客户端
// 实际运行的配置语义一致，且全部字段为上游 frp 0.72 标准字段，官方 frpc（默认 strict_config=true）
// 可直接加载。导出为托管侧（proxies，无 visitor），不注入客户端 env 的 ProxyURL。

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/fatedier/frp/pkg/config/types"
	v1 "github.com/fatedier/frp/pkg/config/v1"
	toml "github.com/pelletier/go-toml/v2"
	"server/model"
	"server/pkg/utils"
	"server/repository/cache"
	"server/repository/query"
)

// ---- 配置构造（托管推送与导出共用，纯构造无副作用） ----

func buildForwardConfig(tx *query.Query, forward model.GostClientForward, auth model.GostAuth) ForwardConfig {
	// 全局限速：命中站点策略时改写本次下发的带宽与 tag（不回写库）；未命中保持套餐限速。
	limiter, tagSuffix := dailyLimitFor(tx, forward.UserCode, forward.NodeCode, forward.Limiter)
	forward.Limiter = limiter
	bwLimit, bwMode := forwardBandwidth(forward)
	// 节点级策略：禁止复用器/范围端口时强制剥离（动态生效，不改写转发记录历史值）。
	mux, portRange := nodePolicy(forward)
	fwdMeta := tunnelMetadatas(auth, forward.GostClientConfig)
	admissionIPSet(fwdMeta, forward.GostClientAdmission)
	return ForwardConfig{
		Key:       forward.Code,
		UpdateTag: tunnelTag(forward.UpdatedAt, forward.Node.UpdatedAt) + tagSuffix,
		BaseCfg:   GenerateServerCommonCfg(forward.PoolCount, forward.Node, auth, forward.Code),
		PortRange: portRange,
		TCP: TCPProxyConfig{
			TCPProxyConfig: v1.TCPProxyConfig{
				ProxyBaseConfig: v1.ProxyBaseConfig{
					Name:      forward.Code + "_tcp",
					Type:      "tcp",
					Metadatas: fwdMeta,
					ProxyBackend: v1.ProxyBackend{
						LocalIP:   forward.TargetIp,
						LocalPort: utils.StrMustInt(forward.TargetPort),
					},
					LoadBalancer: resolveLoadBalancer(tx, forward.LoadBalancerGroupCode, forward.LoadBalancerGroup, forward.LoadBalancerGroupKey),
					HealthCheck:  buildHealthCheck(forward.HealthCheckType, forward.HealthCheckPath, forward.HealthCheckInterval, forward.HealthCheckTimeout, forward.HealthCheckMaxFailed),
				},
				RemotePort: utils.StrMustInt(forward.Port),
			},
			Transport: ProxyTransport{
				UseEncryption:        forward.UseEncryption == 1,
				UseCompression:       forward.UseCompression == 1,
				BandwidthLimit:       bwLimit,
				BandwidthLimitMode:   bwMode,
				ProxyProtocolVersion: proxyProtocolVersion(forward.ProxyProtocol),
			},
		},
		UDP: func() UDPProxyConfig {
			// frp 不支持 UDP 负载均衡组（server/group 无 udp 控制器，UDP 代理始终独立抢端口）。
			// 加入托管 TCP 组的转发仅暴露 TCP 代理，避免第二个成员的 UDP 代理因端口冲突注册失败。
			if forward.LoadBalancerGroupCode != "" {
				return UDPProxyConfig{}
			}
			return UDPProxyConfig{
				UDPProxyConfig: v1.UDPProxyConfig{
					ProxyBaseConfig: v1.ProxyBaseConfig{
						Name:      forward.Code + "_udp",
						Type:      "udp",
						Metadatas: fwdMeta,
						ProxyBackend: v1.ProxyBackend{
							LocalIP:   forward.TargetIp,
							LocalPort: utils.StrMustInt(forward.TargetPort),
						},
						LoadBalancer: resolveLoadBalancer(tx, forward.LoadBalancerGroupCode, forward.LoadBalancerGroup, forward.LoadBalancerGroupKey),
						HealthCheck:  buildHealthCheck(forward.HealthCheckType, forward.HealthCheckPath, forward.HealthCheckInterval, forward.HealthCheckTimeout, forward.HealthCheckMaxFailed),
					},
					RemotePort: utils.StrMustInt(forward.Port),
				},
				Transport: ProxyTransport{
					UseEncryption:        forward.UseEncryption == 1,
					UseCompression:       forward.UseCompression == 1,
					BandwidthLimit:       bwLimit,
					BandwidthLimitMode:   bwMode,
					ProxyProtocolVersion: proxyProtocolVersion(forward.ProxyProtocol),
				},
			}
		}(),
		TCPMux: func() TCPMuxProxyConfig {
			if mux == "" {
				return TCPMuxProxyConfig{}
			}
			return TCPMuxProxyConfig{
				TCPMuxProxyConfig: v1.TCPMuxProxyConfig{
					ProxyBaseConfig: v1.ProxyBaseConfig{
						Name:      forward.Code + "_tcpmux",
						Type:      "tcpmux",
						Metadatas: fwdMeta,
						ProxyBackend: v1.ProxyBackend{
							LocalIP:   forward.TargetIp,
							LocalPort: utils.StrMustInt(forward.TargetPort),
						},
						LoadBalancer: resolveLoadBalancer(tx, forward.LoadBalancerGroupCode, forward.LoadBalancerGroup, forward.LoadBalancerGroupKey),
						HealthCheck:  buildHealthCheck(forward.HealthCheckType, forward.HealthCheckPath, forward.HealthCheckInterval, forward.HealthCheckTimeout, forward.HealthCheckMaxFailed),
					},
					Multiplexer:     mux,
					RouteByHTTPUser: forward.RouteByHTTPUser,
				},
				Transport: ProxyTransport{
					UseEncryption:      forward.UseEncryption == 1,
					UseCompression:     forward.UseCompression == 1,
					BandwidthLimit:     bwLimit,
					BandwidthLimitMode: bwMode,
				},
			}
		}(),
	}
}

func buildHostConfig(tx *query.Query, host model.GostClientHost, auth model.GostAuth) HostConfig {
	// 全局限速：命中站点策略时改写本次下发的带宽与 tag（不回写库）。
	limiter, tagSuffix := dailyLimitFor(tx, host.UserCode, host.NodeCode, host.Limiter)
	host.Limiter = limiter
	httpMeta := tunnelMetadatas(auth, host.GostClientConfig)
	admissionIPSet(httpMeta, host.GostClientAdmission)
	return HostConfig{
		Key:       host.Code,
		UpdateTag: tunnelTag(host.UpdatedAt, host.Node.UpdatedAt) + tagSuffix,
		BaseCfg:   GenerateServerCommonCfg(host.PoolCount, host.Node, auth, host.Code),
		IsHttps:   host.TargetHttps == 1,
		Http: HTTPProxyConfig{
			HTTPProxyConfig: v1.HTTPProxyConfig{
				ProxyBaseConfig: v1.ProxyBaseConfig{
					Name:      host.Code + "_http",
					Type:      "http",
					Metadatas: httpMeta,
					ProxyBackend: v1.ProxyBackend{
						LocalIP:   host.TargetIp,
						LocalPort: utils.StrMustInt(host.TargetPort),
					},
					LoadBalancer: resolveLoadBalancer(tx, host.LoadBalancerGroupCode, host.LoadBalancerGroup, host.LoadBalancerGroupKey),
					HealthCheck:  buildHealthCheck(host.HealthCheckType, host.HealthCheckPath, host.HealthCheckInterval, host.HealthCheckTimeout, host.HealthCheckMaxFailed),
				},
				DomainConfig: v1.DomainConfig{
					CustomDomains: []string{
						host.Node.GetDomainHost(host.DomainPrefix, host.GetCustomDomain(), cache.GetNodeCustomDomain(host.NodeCode)),
					},
				},
				Locations:         host.GetLocations(),
				HostHeaderRewrite: host.HostHeaderRewrite,
			},
			Transport: ProxyTransport{
				UseEncryption:        host.UseEncryption == 1,
				UseCompression:       host.UseCompression == 1,
				BandwidthLimit:       fmt.Sprintf("%dKB", host.Limiter*128),
				BandwidthLimitMode:   "client",
				ProxyProtocolVersion: proxyProtocolVersion(host.ProxyProtocol),
			},
		},
	}
}

func buildTunnelConfig(tx *query.Query, tunnel model.GostClientTunnel, auth model.GostAuth) TunnelConfig {
	// 全局限速：命中站点策略时改写本次下发的带宽与 tag（不回写库）。
	limiter, tagSuffix := dailyLimitFor(tx, tunnel.UserCode, tunnel.NodeCode, tunnel.Limiter)
	tunnel.Limiter = limiter
	tunMeta := tunnelMetadatas(auth, tunnel.GostClientConfig)
	return TunnelConfig{
		Key:       tunnel.Code,
		UpdateTag: tunnelTag(tunnel.UpdatedAt, tunnel.Node.UpdatedAt) + tagSuffix,
		BaseCfg:   GenerateServerCommonCfg(tunnel.PoolCount, tunnel.Node, auth, tunnel.Code),
		STCP: STCPProxyConfig{
			STCPProxyConfig: v1.STCPProxyConfig{
				ProxyBaseConfig: v1.ProxyBaseConfig{
					Name:      tunnel.Code + "_stcp",
					Type:      "stcp",
					Metadatas: tunMeta,
					ProxyBackend: v1.ProxyBackend{
						LocalIP:   tunnel.TargetIp,
						LocalPort: utils.StrMustInt(tunnel.TargetPort),
					},
				},
				Secretkey: tunnel.VKey + "_stcp",
			},
			Transport: ProxyTransport{
				UseEncryption:        tunnel.UseEncryption == 1,
				UseCompression:       tunnel.UseCompression == 1,
				BandwidthLimit:       fmt.Sprintf("%dKB", tunnel.Limiter*128),
				BandwidthLimitMode:   "client",
				ProxyProtocolVersion: "",
			},
		},
		SUDP: SUDPProxyConfig{
			SUDPProxyConfig: v1.SUDPProxyConfig{
				ProxyBaseConfig: v1.ProxyBaseConfig{
					Name:      tunnel.Code + "_sudp",
					Type:      "sudp",
					Metadatas: tunMeta,
					ProxyBackend: v1.ProxyBackend{
						LocalIP:   tunnel.TargetIp,
						LocalPort: utils.StrMustInt(tunnel.TargetPort),
					},
				},
				Secretkey: tunnel.VKey + "_sudp",
			},
			Transport: ProxyTransport{
				UseEncryption:        tunnel.UseEncryption == 1,
				UseCompression:       tunnel.UseCompression == 1,
				BandwidthLimit:       fmt.Sprintf("%dKB", tunnel.Limiter*128),
				BandwidthLimitMode:   "client",
				ProxyProtocolVersion: "",
			},
		},
	}
}

func buildP2PConfig(tx *query.Query, p2p model.GostClientP2P, auth model.GostAuth) P2PConfig {
	// 全局限速：命中站点策略时改写本次下发的带宽与 tag（不回写库）；XTCP 直连本身不受带宽限制。
	limiter, tagSuffix := dailyLimitFor(tx, p2p.UserCode, p2p.NodeCode, p2p.Limiter)
	p2p.Limiter = limiter
	p2pMeta := tunnelMetadatas(auth, p2p.GostClientConfig)
	data := P2PConfig{
		Key:       p2p.Code,
		UpdateTag: tunnelTag(p2p.UpdatedAt, p2p.Node.UpdatedAt) + tagSuffix,
		BaseCfg:   GenerateServerCommonCfg(p2p.PoolCount, p2p.Node, auth, p2p.Code),
		XTCP: XTCPProxyConfig{
			XTCPProxyConfig: v1.XTCPProxyConfig{
				ProxyBaseConfig: v1.ProxyBaseConfig{
					Name:      p2p.Code + "_p2pxtcp",
					Type:      "xtcp",
					Metadatas: p2pMeta,
					ProxyBackend: v1.ProxyBackend{
						LocalIP:   p2p.TargetIp,
						LocalPort: utils.StrMustInt(p2p.TargetPort),
					},
				},
				Secretkey: p2p.VKey,
			},
			Transport: ProxyTransport{
				UseEncryption:        p2p.UseEncryption == 1,
				UseCompression:       p2p.UseCompression == 1,
				ProxyProtocolVersion: "",
			},
		},
		STCP: STCPProxyConfig{
			STCPProxyConfig: v1.STCPProxyConfig{
				ProxyBaseConfig: v1.ProxyBaseConfig{
					Name:      p2p.Code + "_p2pstcp",
					Type:      "stcp",
					Metadatas: p2pMeta,
					ProxyBackend: v1.ProxyBackend{
						LocalIP:   p2p.TargetIp,
						LocalPort: utils.StrMustInt(p2p.TargetPort),
					},
				},
				Secretkey: p2p.VKey,
			},
			Transport: ProxyTransport{
				UseEncryption:        p2p.UseEncryption == 1,
				UseCompression:       p2p.UseCompression == 1,
				BandwidthLimit:       fmt.Sprintf("%dKB", p2p.Limiter*128),
				BandwidthLimitMode:   "client",
				ProxyProtocolVersion: "",
			},
		},
	}
	// 判断是否需要中继
	if p2p.Forward != 1 || p2p.Node.P2PDisableForward == 1 {
		data.STCP = STCPProxyConfig{}
	}
	return data
}

func buildProxyConfig(tx *query.Query, proxy model.GostClientProxy, auth model.GostAuth) ProxyConfig {
	// 全局限速：命中站点策略时改写本次下发的带宽与 tag（不回写库）。
	limiter, tagSuffix := dailyLimitFor(tx, proxy.UserCode, proxy.NodeCode, proxy.Limiter)
	proxy.Limiter = limiter
	return ProxyConfig{
		Key:            proxy.Code,
		BaseCfg:        GenerateServerCommonCfg(proxy.PoolCount, proxy.Node, auth, proxy.Code),
		Name:           proxy.Code + "_proxy",
		Port:           utils.StrMustInt(proxy.Port),
		AuthUser:       proxy.AuthUser,
		AuthPwd:        proxy.AuthPwd,
		Metadata:       tunnelMetadatas(auth, proxy.GostClientConfig),
		Limiter:        fmt.Sprintf("%dKB", proxy.Limiter*128),
		UseEncryption:  proxy.UseEncryption,
		UseCompression: proxy.UseCompression,
		UpdateTag:      tunnelTag(proxy.UpdatedAt, proxy.Node.UpdatedAt) + tagSuffix,
	}
}

// ---- 物化（镜像 client/internal/service/event 的 Apply*，生成最终 frpc 配置） ----

func materializeForward(data ForwardConfig) (v1.ClientCommonConfig, []v1.ProxyConfigurer) {
	var proxyCfgs []v1.ProxyConfigurer
	if data.TCP.Name != "" {
		proxyCfgs = append(proxyCfgs, data.TCP.To())
	}
	if data.UDP.Name != "" {
		proxyCfgs = append(proxyCfgs, data.UDP.To())
	}
	if data.TCPMux.Name != "" {
		proxyCfgs = append(proxyCfgs, data.TCPMux.To())
	}
	// 范围端口：展开为多个 TCP 代理（每个远端端口一个，名称唯一）。
	if ports := parsePortRange(data.PortRange); len(ports) > 0 && data.TCP.Name != "" {
		for _, port := range ports {
			tcp := data.TCP
			tcp.TCPProxyConfig.RemotePort = port
			tcp.TCPProxyConfig.ProxyBaseConfig.Name = fmt.Sprintf("%s_range_%d", data.Key, port)
			proxyCfgs = append(proxyCfgs, tcp.To())
		}
	}
	return data.BaseCfg, proxyCfgs
}

func materializeHost(data HostConfig) (v1.ClientCommonConfig, []v1.ProxyConfigurer) {
	if data.IsHttps {
		data.Http.Plugin = v1.TypedClientPluginOptions{
			Type: v1.PluginHTTP2HTTPS,
			ClientPluginOptions: &v1.HTTP2HTTPSPluginOptions{
				Type:      v1.PluginHTTP2HTTPS,
				LocalAddr: data.Http.LocalIP + ":" + strconv.Itoa(data.Http.LocalPort),
			},
		}
	}
	var proxyCfgs []v1.ProxyConfigurer
	if data.Http.Name != "" {
		proxyCfgs = append(proxyCfgs, data.Http.To())
	}
	return data.BaseCfg, proxyCfgs
}

func materializeTunnel(data TunnelConfig) (v1.ClientCommonConfig, []v1.ProxyConfigurer) {
	var proxyCfgs []v1.ProxyConfigurer
	if data.STCP.Name != "" {
		proxyCfgs = append(proxyCfgs, data.STCP.To())
	}
	if data.SUDP.Name != "" {
		proxyCfgs = append(proxyCfgs, data.SUDP.To())
	}
	return data.BaseCfg, proxyCfgs
}

func materializeP2P(data P2PConfig) (v1.ClientCommonConfig, []v1.ProxyConfigurer) {
	var proxyCfgs []v1.ProxyConfigurer
	if data.XTCP.Name != "" {
		proxyCfgs = append(proxyCfgs, data.XTCP.To())
	}
	if data.STCP.Name != "" {
		proxyCfgs = append(proxyCfgs, data.STCP.To())
	}
	return data.BaseCfg, proxyCfgs
}

func materializeProxy(data ProxyConfig) (v1.ClientCommonConfig, []v1.ProxyConfigurer) {
	var proxyCfgs []v1.ProxyConfigurer
	if data.Name != "" {
		quantity, _ := types.NewBandwidthQuantity(data.Limiter)
		proxyCfgs = append(proxyCfgs, &v1.TCPProxyConfig{
			ProxyBaseConfig: v1.ProxyBaseConfig{
				Name: data.Name,
				Type: "tcp",
				Transport: v1.ProxyTransport{
					UseEncryption:        data.UseEncryption == 1,
					UseCompression:       data.UseCompression == 1,
					BandwidthLimit:       quantity,
					BandwidthLimitMode:   "",
					ProxyProtocolVersion: "",
				},
				Metadatas: data.Metadata,
				ProxyBackend: v1.ProxyBackend{
					Plugin: v1.TypedClientPluginOptions{
						Type: "socks5",
						ClientPluginOptions: &v1.Socks5PluginOptions{
							Type:     "socks5",
							Username: data.AuthUser,
							Password: data.AuthPwd,
						},
					},
				},
			},
			RemotePort: data.Port,
		})
	}
	return data.BaseCfg, proxyCfgs
}

// parsePortRange 解析 "8000-8010" 形式的范围端口；非法或超过 1000 个端口时返回 nil（与客户端一致）。
func parsePortRange(s string) []int {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	parts := strings.SplitN(s, "-", 2)
	if len(parts) != 2 {
		return nil
	}
	start, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	end, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err1 != nil || err2 != nil || start <= 0 || end < start || end-start > 1000 {
		return nil
	}
	ports := make([]int, 0, end-start+1)
	for p := start; p <= end; p++ {
		ports = append(ports, p)
	}
	return ports
}

// ---- TOML 序列化（整数安全） ----

// ToFrpcToml 将公共配置 + 代理序列化为 frpc 官方 TOML。
// frp 结构体使用 json tag，故经 JSON→map→TOML；用 UseNumber 保留数字类型，
// 再把整数 json.Number 归一化为 int64，避免 go-toml 把 serverPort 等写成 7000.0。
func ToFrpcToml(common v1.ClientCommonConfig, proxies []v1.ProxyConfigurer) (string, error) {
	cfg := v1.ClientConfig{ClientCommonConfig: common}
	for _, p := range proxies {
		cfg.Proxies = append(cfg.Proxies, v1.TypedProxyConfig{Type: p.GetBaseConfig().Type, ProxyConfigurer: p})
	}
	jb, err := json.Marshal(cfg)
	if err != nil {
		return "", err
	}
	dec := json.NewDecoder(bytes.NewReader(jb))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		return "", err
	}
	normalizeJSONNumbers(m)
	tb, err := toml.Marshal(m)
	if err != nil {
		return "", err
	}
	return string(tb), nil
}

func normalizeJSONNumbers(v any) {
	switch t := v.(type) {
	case map[string]any:
		for k, val := range t {
			if n, ok := val.(json.Number); ok {
				t[k] = numberToGo(n)
			} else {
				normalizeJSONNumbers(val)
			}
		}
	case []any:
		for i, val := range t {
			if n, ok := val.(json.Number); ok {
				t[i] = numberToGo(n)
			} else {
				normalizeJSONNumbers(val)
			}
		}
	}
}

func numberToGo(n json.Number) any {
	s := n.String()
	if strings.ContainsAny(s, ".eE") {
		f, _ := n.Float64()
		return f
	}
	if i, err := n.Int64(); err == nil {
		return i
	}
	f, _ := n.Float64()
	return f
}

// ---- 导出入口（service 层加载实体+鉴权+校验后调用） ----

func ExportForwardFrpc(tx *query.Query, forward model.GostClientForward, auth model.GostAuth) (string, error) {
	common, proxies := materializeForward(buildForwardConfig(tx, forward, auth))
	return ToFrpcToml(common, proxies)
}

func ExportHostFrpc(tx *query.Query, host model.GostClientHost, auth model.GostAuth) (string, error) {
	common, proxies := materializeHost(buildHostConfig(tx, host, auth))
	return ToFrpcToml(common, proxies)
}

func ExportTunnelFrpc(tx *query.Query, tunnel model.GostClientTunnel, auth model.GostAuth) (string, error) {
	common, proxies := materializeTunnel(buildTunnelConfig(tx, tunnel, auth))
	return ToFrpcToml(common, proxies)
}

func ExportP2PFrpc(tx *query.Query, p2p model.GostClientP2P, auth model.GostAuth) (string, error) {
	common, proxies := materializeP2P(buildP2PConfig(tx, p2p, auth))
	return ToFrpcToml(common, proxies)
}

func ExportProxyFrpc(tx *query.Query, proxy model.GostClientProxy, auth model.GostAuth) (string, error) {
	common, proxies := materializeProxy(buildProxyConfig(tx, proxy, auth))
	return ToFrpcToml(common, proxies)
}
