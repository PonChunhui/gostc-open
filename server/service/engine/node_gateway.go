package engine

import (
	"server/model"
	"server/repository/cache"
	"server/repository/query"
	"server/service/common/certpick"
)

// 节点网关（onebox-agent）域名路由下发。
//
// 背景：默认子域名（DomainPrefix + "." + node.Domain）的网关路由此前仅由
// task.reconcileNodeGateway 在「节点离线待推对账」时下发；创建隧道与节点注册都不下发，
// 导致网关一直在线时路由永不写入，访问 :http-addr 全部 404（frps vhost 本身正常）。
// 这里把下发收敛为可复用入口，并在创建/启用/节点注册时主动调用。

// pushHostGateway 下发单条 host 隧道的网关路由（默认子域名或自定义域名/泛域名）。
// 回填 host.Node 以保证 GetCustomDomain 能读到 AllowDomainMatcher（调用方未必预加载 Node）。
func pushHostGateway(tx *query.Query, node *model.GostNode, host *model.GostClientHost) {
	host.Node = *node
	domain := host.GetCustomDomain()
	if domain == "" {
		domain = host.DomainPrefix + "." + node.Domain
	}
	cert, key := certpick.ForDomain(tx, host, domain)
	NodeAddDomain(tx, host.NodeCode, domain, cert, key, host.CustomForceHttps)
}

// NodeHostGateway 下发单条 host 隧道的网关路由（创建/启用隧道时调用）。
// 仅对声明支持网关路由（注册时 domain=1，即节点 agent 配置了 -proxy-base-url）的节点生效，
// 避免向无网关节点推送触发 "not support" 重试风暴与误告警。
func NodeHostGateway(tx *query.Query, host *model.GostClientHost) {
	if host == nil || !cache.GetNodeCustomDomain(host.NodeCode) {
		return
	}
	node, err := tx.GostNode.Where(tx.GostNode.Code.Eq(host.NodeCode)).First()
	if err != nil || node == nil {
		return
	}
	pushHostGateway(tx, node, host)
}

// NodeGatewaySync 重推节点上所有启用 host 隧道的网关路由（节点注册/对账恢复用）。
// 同样按节点网关能力门控；节点离线时 NodeAddDomain 会自行入对账队列。
func NodeGatewaySync(tx *query.Query, nodeCode string) {
	if !cache.GetNodeCustomDomain(nodeCode) {
		return
	}
	node, err := tx.GostNode.Where(tx.GostNode.Code.Eq(nodeCode)).First()
	if err != nil || node == nil {
		return
	}
	hosts, _ := tx.GostClientHost.Where(
		tx.GostClientHost.NodeCode.Eq(nodeCode),
		tx.GostClientHost.Enable.Eq(1),
	).Find()
	for _, h := range hosts {
		pushHostGateway(tx, node, h)
	}
}
