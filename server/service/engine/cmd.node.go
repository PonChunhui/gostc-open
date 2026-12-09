package engine

import (
	"server/repository/cache"
	"server/repository/query"
)

func NodeStop(code string, msg string) {
	engine, ok := EngineRegistry.Get(code)
	if !ok {
		return
	}
	if !engine.GetNode().IsRunning() {
		return
	}
	engine.GetNode().Stop(msg)
}

func NodeIngress(tx *query.Query, code string) {
	engine, ok := EngineRegistry.Get(code)
	if !ok {
		return
	}
	if !engine.GetNode().IsRunning() {
		return
	}
	engine.GetNode().Ingress(tx)
}

func NodeConfig(tx *query.Query, code string) {
	engine, ok := EngineRegistry.Get(code)
	if !ok || !engine.GetNode().IsRunning() {
		cache.EnqueuePush("node", code) // 一期 FR4：离线丢失入对账队列
		return
	}
	engine.GetNode().Config(tx)
}

func NodePortCheck(tx *query.Query, code string, port string) error {
	engine, ok := EngineRegistry.Get(code)
	if !ok {
		return nil
	}
	if !engine.GetNode().IsRunning() {
		return nil
	}
	return engine.GetNode().PortCheck(tx, "", port)
}

func NodeAddDomain(tx *query.Query, code, domain, cert, key string, forceHttps int) {
	engine, ok := EngineRegistry.Get(code)
	if !ok || !engine.GetNode().IsRunning() {
		cache.EnqueuePush("node", code) // 一期 FR4：离线丢失入对账队列
		return
	}
	engine.GetNode().CustomDomain(tx, domain, cert, key, forceHttps)
}

// NodeRenewDomain 续期推送：仅更新证书，保留已有 target 与 force-https（哨兵 -1）。
func NodeRenewDomain(tx *query.Query, code, domain, cert, key string) {
	NodeAddDomain(tx, code, domain, cert, key, -1)
}

// NodeRemoveDomain 移除节点网关上的域名路由（转移/解绑/删证书清理源网关）。
func NodeRemoveDomain(tx *query.Query, code, domain string, purgeCert bool) {
	engine, ok := EngineRegistry.Get(code)
	if !ok || !engine.GetNode().IsRunning() {
		cache.EnqueuePush("node", code) // 一期 FR4：离线丢失入对账队列
		return
	}
	engine.GetNode().RemoveDomain(tx, domain, purgeCert)
}
