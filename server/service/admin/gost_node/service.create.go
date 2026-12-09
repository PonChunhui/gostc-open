package service

import (
	"errors"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"server/model"
	"server/repository"
	cache2 "server/repository/cache"
	"server/service/common/node_port"
	"strings"
)

type CreateReq struct {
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
	HttpPort           string   `json:"httpPort"`
	Domain             string   `json:"domain"`
	DenyDomainPrefix   string   `json:"denyDomainPrefix"`
	AllowDomainMatcher int      `json:"allowDomainMatcher"`
	UrlTpl             string   `json:"urlTpl"`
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

func (service *service) Create(req CreateReq) error {
	db, _, log := repository.Get("")
	// C：wire protocol 仅允许 v1/v2，其余值（含空）归一为 v1。
	if req.WireProtocol != "v2" {
		req.WireProtocol = "v1"
	}
	// D：监控端点开启时必须设置 Basic Auth 凭据，避免裸暴露 /metrics。
	if req.MetricsPort < 0 || req.MetricsPort > 65535 {
		return errors.New("监控端点端口不合法")
	}
	if req.MetricsPort > 0 && (req.MetricsUser == "" || req.MetricsPassword == "") {
		return errors.New("启用监控端点必须设置用户名和密码")
	}
	// G：SSH 网关开启时必须指定合法端口。
	if req.SshGateway == 1 && (req.SshPort <= 0 || req.SshPort > 65535) {
		return errors.New("启用SSH网关必须设置合法端口")
	}
	// 节点级策略：仅 0/1 合法，非法值归一为 1（允许）。
	if req.AllowMultiplexer != 0 {
		req.AllowMultiplexer = 1
	}
	if req.AllowPortRange != 0 {
		req.AllowPortRange = 1
	}
	var node = model.GostNode{
		Key:                uuid.NewString(),
		Name:               req.Name,
		Remark:             req.Remark,
		Web:                req.Web,
		Tunnel:             req.Tunnel,
		Forward:            req.Forward,
		Proxy:              req.Proxy,
		P2P:                req.P2P,
		Domain:             req.Domain,
		DenyDomainPrefix:   req.DenyDomainPrefix,
		AllowDomainMatcher: req.AllowDomainMatcher,
		Address:            req.Address,
		ReplaceAddress:     req.ReplaceAddress,
		UrlTpl:             req.UrlTpl,
		Protocol:           req.Protocol,
		WireProtocol:       req.WireProtocol,
		HttpPort:           req.HttpPort,
		ForwardPorts:       req.ForwardPorts,
		P2PDisableForward:  req.P2PDisableForward,
		Rules:              strings.Join(req.Rules, ","),
		Tags:               strings.Join(req.Tags, ","),
		IndexValue:         req.IndexValue,
		LimitResetIndex:    req.LimitResetIndex,
		LimitTotal:         req.LimitTotal,
		LimitKind:          req.LimitKind,
		MaxPoolCount:       req.MaxPoolCount,
		TunnelLimit:        req.TunnelLimit,
		MetricsPort:        req.MetricsPort,
		MetricsUser:        req.MetricsUser,
		MetricsPassword:    req.MetricsPassword,
		SshGateway:         req.SshGateway,
		SshPort:            req.SshPort,
		AllowMultiplexer:   req.AllowMultiplexer,
		AllowPortRange:     req.AllowPortRange,
	}
	if err := db.GostNode.Create(&node); err != nil {
		log.Error("新增节点失败", zap.Error(err))
		return errors.New("操作失败")
	}
	// 带非零 default 标签的列（策略 default:1、IndexValue default:1000、MaxPoolCount default:5），
	// GORM Create 会省略零值并把结构体字段重置回默认值；用归一后的 req 值 UpdateSimple 逐列显式写值。
	if _, err := db.GostNode.Where(db.GostNode.Code.Eq(node.Code)).UpdateSimple(
		db.GostNode.AllowMultiplexer.Value(req.AllowMultiplexer),
		db.GostNode.AllowPortRange.Value(req.AllowPortRange),
		db.GostNode.IndexValue.Value(req.IndexValue),
		db.GostNode.MaxPoolCount.Value(req.MaxPoolCount),
	); err != nil {
		log.Error("设置节点策略失败", zap.Error(err))
		return errors.New("操作失败")
	}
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
