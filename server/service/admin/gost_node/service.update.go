package service

import (
	"errors"
	"go.uber.org/zap"
	"server/repository"
	cache2 "server/repository/cache"
	"server/service/common/node_port"
	"server/service/engine"
	"strings"
)

type UpdateReq struct {
	Code               string   `binding:"required" json:"code" label:"编号"`
	Name               string   `binding:"required" json:"name" label:"名称"`
	Remark             string   `json:"remark"`
	Rules              []string `json:"rules"`
	Tags               []string `json:"tags"`
	Web                int      `binding:"required" json:"web" label:"是否启用域名解析"`
	Tunnel             int      `binding:"required" json:"tunnel" label:"是否启用私有隧道"`
	Forward            int      `binding:"required" json:"forward" label:"是否启用端口转发"`
	Proxy              int      `binding:"required" json:"proxy" label:"是否启用代理隧道"`
	P2P                int      `binding:"required" json:"p2p" label:"是否启用P2P隧道"`
	Address            string   `binding:"required" json:"address"`
	ReplaceAddress     string   `json:"replaceAddress"`
	Protocol           string   `binding:"required" json:"protocol"`
	WireProtocol       string   `json:"wireProtocol"`
	Domain             string   `json:"domain"`
	DenyDomainPrefix   string   `json:"denyDomainPrefix"`
	AllowDomainMatcher int      `json:"allowDomainMatcher"`
	UrlTpl             string   `json:"urlTpl"`
	HttpPort           string   `json:"httpPort"`
	ForwardPorts       string   `json:"forwardPorts"`
	P2PDisableForward  int      `json:"p2pDisableForward"`
	IndexValue         int      `json:"indexValue"`
	MaxPoolCount       int      `json:"maxPoolCount"`

	LimitResetIndex int `json:"limitResetIndex"`
	LimitTotal      int `json:"limitTotal"`
	LimitKind       int `json:"limitKind"`
	TunnelLimit     int `json:"tunnelLimit"`

	MetricsPort     int    `json:"metricsPort"`
	MetricsUser     string `json:"metricsUser"`
	MetricsPassword string `json:"metricsPassword"`

	SshGateway int `json:"sshGateway"`
	SshPort    int `json:"sshPort"`

	AllowMultiplexer int `json:"allowMultiplexer"`
	AllowPortRange   int `json:"allowPortRange"`
}

func (service *service) Update(req UpdateReq) error {
	db, _, log := repository.Get("")
	node, err := db.GostNode.Where(db.GostNode.Code.Eq(req.Code)).First()
	if err != nil {
		return errors.New("节点不存在")
	}
	// 生成旧的指纹
	oldFingerprint := node.GenerateFingerprint()

	node.Name = req.Name
	node.Remark = req.Remark
	node.Rules = strings.Join(req.Rules, ",")
	node.Tags = strings.Join(req.Tags, ",")

	node.Web = req.Web
	node.Tunnel = req.Tunnel
	node.Forward = req.Forward
	node.Proxy = req.Proxy
	node.P2P = req.P2P
	node.Domain = req.Domain
	node.DenyDomainPrefix = req.DenyDomainPrefix
	node.Address = req.Address
	node.AllowDomainMatcher = req.AllowDomainMatcher
	node.ReplaceAddress = req.ReplaceAddress
	node.HttpPort = req.HttpPort
	node.Protocol = req.Protocol
	// C：wire protocol 仅允许 v1/v2，其余值（含空）归一为 v1；参与指纹，切换即触发客户端配置重推。
	if req.WireProtocol != "v2" {
		req.WireProtocol = "v1"
	}
	node.WireProtocol = req.WireProtocol
	node.UrlTpl = req.UrlTpl
	node.ForwardPorts = req.ForwardPorts
	node.P2PDisableForward = req.P2PDisableForward
	node.IndexValue = req.IndexValue
	node.MaxPoolCount = req.MaxPoolCount

	node.LimitResetIndex = req.LimitResetIndex
	node.LimitTotal = req.LimitTotal
	node.LimitKind = req.LimitKind
	node.TunnelLimit = req.TunnelLimit
	// D：监控端点配置参与指纹，变更即 bump UpdatedAt，节点 frps 重启监听生效。
	if req.MetricsPort < 0 || req.MetricsPort > 65535 {
		return errors.New("监控端点端口不合法")
	}
	if req.MetricsPort > 0 && (req.MetricsUser == "" || req.MetricsPassword == "") {
		return errors.New("启用监控端点必须设置用户名和密码")
	}
	node.MetricsPort = req.MetricsPort
	node.MetricsUser = req.MetricsUser
	node.MetricsPassword = req.MetricsPassword
	// G：SSH 网关配置参与指纹，变更即 bump UpdatedAt，节点 frps 重启监听生效。
	if req.SshGateway == 1 && (req.SshPort <= 0 || req.SshPort > 65535) {
		return errors.New("启用SSH网关必须设置合法端口")
	}
	node.SshGateway = req.SshGateway
	node.SshPort = req.SshPort
	// 节点级策略参与指纹：变更即 bump UpdatedAt，触发该节点客户端配置重推（引擎动态剥离）。
	if req.AllowMultiplexer != 0 {
		req.AllowMultiplexer = 1
	}
	if req.AllowPortRange != 0 {
		req.AllowPortRange = 1
	}
	node.AllowMultiplexer = req.AllowMultiplexer
	node.AllowPortRange = req.AllowPortRange
	// 生成新的指纹
	newFingerprint := node.GenerateFingerprint()
	if oldFingerprint == newFingerprint {
		if err := db.GostNode.Omit(db.GostNode.UpdatedAt).Save(node); err != nil {
			log.Error("修改节点失败", zap.Error(err))
			return errors.New("操作失败")
		}
	} else {
		if err := db.GostNode.Save(node); err != nil {
			log.Error("修改节点失败", zap.Error(err))
			return errors.New("操作失败")
		}
	}
	// 带非零 default 标签的列（策略 default:1、IndexValue default:1000、MaxPoolCount default:5）：
	// GORM Save 会省略零值并把结构体字段重置回默认值，故用归一后的 req 值显式 UpdateSimple 落库。
	if _, err := db.GostNode.Where(db.GostNode.Code.Eq(node.Code)).UpdateSimple(
		db.GostNode.AllowMultiplexer.Value(req.AllowMultiplexer),
		db.GostNode.AllowPortRange.Value(req.AllowPortRange),
		db.GostNode.IndexValue.Value(req.IndexValue),
		db.GostNode.MaxPoolCount.Value(req.MaxPoolCount),
	); err != nil {
		log.Error("设置节点策略失败", zap.Error(err))
		return errors.New("操作失败")
	}
	engine.NodeConfig(db, node.Code)
	engine.ClientAllConfigUpdateByNodeCode(db, node.Code)
	cache2.RefreshNodeObsLimit(node.Code, node.LimitResetIndex)
	cache2.SetNodeInfo(cache2.NodeInfo{
		Code:            node.Code,
		LimitResetIndex: node.LimitResetIndex,
		LimitTotal:      node.LimitTotal,
		LimitKind:       node.LimitKind,
	})
	node_port.Arrange(db, node.Code)
	return nil
}
