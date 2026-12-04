package model

import (
	"fmt"
	"net"
	"strconv"
	"strings"
)

const (
	GOST_NODE_LIMIT_KIND_ALL    = 0 // 全部流量
	GOST_NODE_LIMIT_KIND_INPUT  = 1 // 上行流量
	GOST_NODE_LIMIT_KIND_OUTPUT = 2 // 下行流量
)

type GostNode struct {
	Base
	IndexValue         int    `gorm:"column:index_value;index;default:1000;comment:排序，升序"`
	Key                string `gorm:"column:key;size:100;uniqueIndex"`
	Name               string `gorm:"column:name;index;comment:名称"`
	Remark             string `gorm:"column:remark;comment:节点介绍"`
	Web                int    `gorm:"column:web;size:1;default:2;comment:WEB功能"`
	Tunnel             int    `gorm:"column:tunnel;size:1;default:2;comment:私有隧道功能"`
	Forward            int    `gorm:"column:forward;size:1;default:2;comment:端口转发功能"`
	Proxy              int    `gorm:"column:proxy;size:1;default:2;comment:代理隧道功能"`
	P2P                int    `gorm:"column:p2p;size:1;default:2;comment:P2P隧道功能"`
	Domain             string `gorm:"column:domain;comment:基础域名"`
	DenyDomainPrefix   string `gorm:"column:deny_domain_prefix;comment:不允许的域名前缀"`
	AllowDomainMatcher int    `gorm:"column:allow_domain_matcher;comment:自定义域名是否允许泛域名"`
	UrlTpl             string `gorm:"column:url_tpl;comment:URL模板"`
	Protocol           string `gorm:"column:protocol;comment:协议"`
	// C：frp 内部 wire protocol 版本（0.69+）。v2 登录后协商 AEAD 控制通道加密，
	// UDP/SUDP 载荷用二进制编码；frps 自动识别，无需节点侧配置。空值按 v1 处理。
	WireProtocol      string           `gorm:"column:wire_protocol;size:10;default:'v1';comment:frp wire协议版本 v1/v2"`
	Address           string           `gorm:"column:address;comment:服务地址"`
	HttpPort          string           `gorm:"column:http_port;comment:HTTP流量端口"`
	ReplaceAddress    string           `gorm:"column:replace_address;comment:替换地址"`
	ForwardPorts      string           `gorm:"column:forward_ports;comment:转发端口组"`
	P2PDisableForward int              `gorm:"column:p2p_disable_forward;size:1;default:0;comment:是否禁用中继"`
	Rules             string           `gorm:"column:rules;comment:规则限制"`
	Tags              string           `gorm:"column:tags;comment:标签"`
	Configs           []GostNodeConfig `gorm:"foreignKey:NodeCode;references:Code"`
	MaxPoolCount      int              `gorm:"column:max_pool_count;default:5;comment:复用连接最大数量"`
	LimitResetIndex   int              `gorm:"column:limit_reset_index;comment:重置日期索引"`
	LimitTotal        int              `gorm:"column:limit_total;comment:预警流量(GB)"`
	LimitKind         int              `gorm:"column:limit_kind;size:1;default:0;comment:限制方式"`
	TunnelLimit       int              `gorm:"column:tunnel_limit;default:0;comment:隧道数量上限，0表示不限制"`
	// D：frp 0.72 metricsServer 独立监控端点（/metrics、/healthz）。
	// Port=0 关闭；开启时必须设置 User/Password（Basic Auth 保护 /metrics）。
	MetricsPort     int    `gorm:"column:metrics_port;default:0;comment:监控端点端口，0关闭"`
	MetricsUser     string `gorm:"column:metrics_user;size:100;comment:监控端点用户名"`
	MetricsPassword string `gorm:"column:metrics_password;size:100;comment:监控端点密码"`
	// G：frp SSH Tunnel Gateway——用户无需 frpc，标准 ssh -R 即可建代理。
	// SshGateway=1 且 SshPort>0 时启用；token 仍为节点 Code（frps 核心校验），
	// 隧道级授权由 NewProxy 插件（--metadatas + 代理名 <隧道Code>_ 前缀）执行。
	SshGateway int `gorm:"column:ssh_gateway;size:1;default:0;comment:SSH隧道网关，1启用"`
	SshPort    int `gorm:"column:ssh_port;default:0;comment:SSH网关端口，0关闭"`
	// 节点级高级能力策略：约束该节点下端口转发可启用的高级选项。1允许0禁止，默认1（向后兼容）。
	AllowMultiplexer int `gorm:"column:allow_multiplexer;size:1;default:1;comment:允许复用器，1允许0禁止"`
	AllowPortRange   int `gorm:"column:allow_port_range;size:1;default:1;comment:允许范围端口，1允许0禁止"`
}

// 生成更新指纹，对比指纹判断是否需要标记更新
func (n GostNode) GenerateFingerprint() string {
	return fmt.Sprintf("%s|%s|%s|%s|%s|%d|%s|%d|%s|%s|%d|%d|%d|%d", n.Domain, n.Protocol, n.Address, n.HttpPort, n.ReplaceAddress, n.AllowDomainMatcher, n.WireProtocol, n.MetricsPort, n.MetricsUser, n.MetricsPassword, n.SshGateway, n.SshPort, n.AllowMultiplexer, n.AllowPortRange)
}

func (n GostNode) GetAddress() (host string, port int) {
	var address = n.Address
	if n.ReplaceAddress != "" {
		address = n.ReplaceAddress
	}
	splitHost, splitPort, _ := net.SplitHostPort(address)
	port, _ = strconv.Atoi(splitPort)
	return splitHost, port
}

func (n GostNode) GetOriginAddress() (host string, port int) {
	var address = n.Address
	splitHost, splitPort, _ := net.SplitHostPort(address)
	port, _ = strconv.Atoi(splitPort)
	return splitHost, port
}

func (n GostNode) GetDomainFull(domainPrefix string, customDomain string, enableCustom bool) string {
	if enableCustom && customDomain != "" {
		if n.UrlTpl == "" {
			return customDomain
		}
		return strings.ReplaceAll(n.UrlTpl, "{{DOMAIN}}", customDomain)
	}
	if n.UrlTpl != "" {
		return strings.ReplaceAll(n.UrlTpl, "{{DOMAIN}}", domainPrefix+"."+n.Domain)
	}
	return domainPrefix + "." + n.Domain
}

func (n GostNode) GetDomainHost(domainPrefix string, customDomain string, enableCustom bool) string {
	if enableCustom && customDomain != "" {
		return customDomain
	}
	return domainPrefix + "." + n.Domain
}

func (n GostNode) GetRules() (result []string) {
	for _, rule := range strings.Split(n.Rules, ",") {
		if rule == "" {
			continue
		}
		result = append(result, rule)
	}
	if len(result) == 0 {
		result = append(result, "")
	}
	return result
}

func (n GostNode) GetTags() (result []string) {
	for _, tag := range strings.Split(n.Tags, ",") {
		if tag == "" {
			continue
		}
		result = append(result, tag)
	}
	if len(result) == 0 {
		result = append(result, "暂无标签")
	}
	return
}

func (n GostNode) CheckDomainPrefix(prefix string) bool {
	for _, allow := range strings.Split(n.DenyDomainPrefix, "\n") {
		if allow == "" {
			continue
		}
		if prefix == allow {
			return false
		}
	}
	return true
}

func (n GostNode) GetPorts(excludePort []string) (result map[string]bool) {
	result = make(map[string]bool)
	var excludePortMap = make(map[string]bool)
	for _, port := range excludePort {
		excludePortMap[port] = true
	}
	for _, v1 := range strings.Split(strings.ReplaceAll(n.ForwardPorts, " ", ""), ",") {
		if v1 == "" {
			continue
		}
		if _, err := strconv.Atoi(v1); err == nil {
			result[v1] = true
			continue
		}
		portGroup := strings.Split(v1, "-")
		if len(portGroup) != 2 {
			continue
		}
		start, err := strconv.Atoi(portGroup[0])
		if err != nil {
			continue
		}
		end, err := strconv.Atoi(portGroup[1])
		if err != nil {
			continue
		}
		if start >= end {
			continue
		}
		for {
			if start > end {
				break
			}
			result[strconv.Itoa(start)] = true
			start++
		}
	}
	for k, _ := range excludePortMap {
		delete(result, k)
	}
	return result
}
