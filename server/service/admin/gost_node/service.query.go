package service

import (
	"errors"
	"server/pkg/utils"
	"server/repository"
	"server/repository/cache"
	"server/service/common/node_rule"
)

type QueryReq struct {
	Code string `binding:"required" json:"code" label:"编号"`
}

type QueryResp struct {
	Code   string `json:"code"`
	Key    string `json:"key"`
	Name   string `json:"name"`
	Remark string `json:"remark"`

	Web     int `json:"web"`
	Tunnel  int `json:"tunnel"`
	Forward int `json:"forward"`
	Proxy   int `json:"proxy"`
	P2P     int `json:"p2p"`

	Domain             string `json:"domain"`
	CustomDomain       int    `json:"customDomain"`
	DenyDomainPrefix   string `json:"denyDomainPrefix"`
	Address            string `json:"address"`
	ReplaceAddress     string `json:"replaceAddress"`
	Protocol           string `json:"protocol"`
	WireProtocol       string `json:"wireProtocol"`
	HttpPort           string `json:"httpPort"`
	AllowDomainMatcher int    `json:"allowDomainMatcher"`

	ForwardPorts string   `json:"forwardPorts"`
	Rules        []string `json:"rules"`
	RuleNames    []string `json:"ruleNames"`
	Tags         []string `json:"tags"`

	IndexValue int `json:"indexValue"`

	TunnelLimit int `json:"tunnelLimit"`

	MetricsPort      int    `json:"metricsPort"`
	MetricsUser      string `json:"metricsUser"`
	MetricsPassword  string `json:"metricsPassword"`
	SshGateway       int    `json:"sshGateway"`
	SshPort          int    `json:"sshPort"`
	AllowMultiplexer int    `json:"allowMultiplexer"`
	AllowPortRange   int    `json:"allowPortRange"`
}

func (service *service) Query(req QueryReq) (QueryResp, error) {
	db, _, _ := repository.Get("")
	node, err := db.GostNode.Where(db.GostNode.Code.Eq(req.Code)).First()
	if err != nil {
		return QueryResp{}, errors.New("节点不存在")
	}
	var ruleNames []string
	for _, rule := range node.GetRules() {
		getRule := node_rule.Registry.GetRule(rule)
		ruleNames = append(ruleNames, getRule.Name())
	}
	return QueryResp{
		Code:               node.Code,
		Key:                node.Key,
		Name:               node.Name,
		Remark:             node.Remark,
		Web:                node.Web,
		Tunnel:             node.Tunnel,
		Forward:            node.Forward,
		Proxy:              node.Proxy,
		P2P:                node.P2P,
		Domain:             node.Domain,
		CustomDomain:       utils.TrinaryOperation(cache.GetNodeCustomDomain(node.Code), 1, 2),
		DenyDomainPrefix:   node.DenyDomainPrefix,
		AllowDomainMatcher: node.AllowDomainMatcher,
		Address:            node.Address,
		ReplaceAddress:     node.ReplaceAddress,
		Protocol:           node.Protocol,
		WireProtocol:       node.WireProtocol,
		HttpPort:           node.HttpPort,
		ForwardPorts:       node.ForwardPorts,
		Rules:              node.GetRules(),
		RuleNames:          ruleNames,
		Tags:               node.GetTags(),
		TunnelLimit:        node.TunnelLimit,
		MetricsPort:        node.MetricsPort,
		MetricsUser:        node.MetricsUser,
		MetricsPassword:    node.MetricsPassword,
		SshGateway:         node.SshGateway,
		SshPort:            node.SshPort,
		AllowMultiplexer:   node.AllowMultiplexer,
		AllowPortRange:     node.AllowPortRange,
	}, nil
}
