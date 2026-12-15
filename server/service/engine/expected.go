package engine

import (
	"server/global"
	"server/repository/query"
	"server/service/common/warn_msg"
	"time"

	"go.uber.org/zap"
)

// ExpectedTunnel 期望态中的单条隧道：Kind 用于按类型补推，Tag 与推送路径同源。
type ExpectedTunnel struct {
	Kind string // host / forward / tunnel / proxy / p2p
	Tag  string
}

// ClientExpectedState 由 DB 派生客户端"应当持有"的 key→期望态。
// 与各推送方法使用完全相同的 UpdateTag 公式，并套用相同的 warn_msg 过滤
// （停用/封禁/到期/流量耗尽的隧道不应存在，故不纳入期望态，避免误报漂移）。
// 零 schema 变更：期望 tag 直接由现有 updatedAt 派生，并叠加全局限速后缀（expectedTag）。
func ClientExpectedState(tx *query.Query, clientCode string) map[string]ExpectedTunnel {
	out := make(map[string]ExpectedTunnel)

	hosts, _ := tx.GostClientHost.Preload(tx.GostClientHost.Node).
		Where(tx.GostClientHost.ClientCode.Eq(clientCode)).Find()
	for _, h := range hosts {
		if warn_msg.GetHostWarnMsg(*h) != "" {
			continue
		}
		out[h.Code] = ExpectedTunnel{Kind: "host", Tag: expectedTag(tx, h.UserCode, h.NodeCode, h.Limiter, h.UpdatedAt, h.Node.UpdatedAt)}
	}

	forwards, _ := tx.GostClientForward.Preload(tx.GostClientForward.Node).
		Where(tx.GostClientForward.ClientCode.Eq(clientCode)).Find()
	for _, f := range forwards {
		if warn_msg.GetForwardWarnMsg(*f) != "" {
			continue
		}
		out[f.Code] = ExpectedTunnel{Kind: "forward", Tag: expectedTag(tx, f.UserCode, f.NodeCode, f.Limiter, f.UpdatedAt, f.Node.UpdatedAt)}
	}

	tunnels, _ := tx.GostClientTunnel.Preload(tx.GostClientTunnel.Node).
		Where(tx.GostClientTunnel.ClientCode.Eq(clientCode)).Find()
	for _, t := range tunnels {
		if warn_msg.GetTunnelWarnMsg(*t) != "" {
			continue
		}
		out[t.Code] = ExpectedTunnel{Kind: "tunnel", Tag: expectedTag(tx, t.UserCode, t.NodeCode, t.Limiter, t.UpdatedAt, t.Node.UpdatedAt)}
	}

	proxies, _ := tx.GostClientProxy.Preload(tx.GostClientProxy.Node).
		Where(tx.GostClientProxy.ClientCode.Eq(clientCode)).Find()
	for _, p := range proxies {
		if warn_msg.GetProxyWarnMsg(*p) != "" {
			continue
		}
		out[p.Code] = ExpectedTunnel{Kind: "proxy", Tag: expectedTag(tx, p.UserCode, p.NodeCode, p.Limiter, p.UpdatedAt, p.Node.UpdatedAt)}
	}

	p2ps, _ := tx.GostClientP2P.Preload(tx.GostClientP2P.Node).
		Where(tx.GostClientP2P.ClientCode.Eq(clientCode)).Find()
	for _, p := range p2ps {
		if warn_msg.GetP2PWarnMsg(*p) != "" {
			continue
		}
		out[p.Code] = ExpectedTunnel{Kind: "p2p", Tag: expectedTag(tx, p.UserCode, p.NodeCode, p.Limiter, p.UpdatedAt, p.Node.UpdatedAt)}
	}

	return out
}

// expectedTag 期望态 tag：与推送路径完全同源（tunnelTag + 全局限速后缀），保证对账不抖动。
func expectedTag(tx *query.Query, userCode, nodeCode string, planMbps int, updatedAt, nodeUpdatedAt time.Time) string {
	_, suffix := dailyLimitFor(tx, userCode, nodeCode, planMbps)
	return tunnelTag(updatedAt, nodeUpdatedAt) + suffix
}

// ClientPushByCode 按隧道类型补推单条配置（期望态对账发现缺失/不一致时调用）。
func ClientPushByCode(tx *query.Query, kind, code string) {
	switch kind {
	case "host":
		ClientHostConfig(tx, code)
	case "forward":
		ClientForwardConfig(tx, code)
	case "tunnel":
		ClientTunnelConfig(tx, code)
	case "proxy":
		ClientProxyConfig(tx, code)
	case "p2p":
		ClientP2PConfig(tx, code)
	}
}

// ClientRemoveByKey 通用按 key 下发 remove_config（客户端 remove 处理器与类型无关）。
// C6：期望态对账发现客户端持有"多余 key"（离线期间被删除/封禁的隧道）时清理。
func ClientRemoveByKey(clientCode, key string) {
	engine, ok := EngineRegistry.Get(clientCode)
	if !ok || !engine.GetClient().IsRunning() {
		return
	}
	_ = engine.GetClient().RemoveByKey(key)
}

// RemoveByKey 按 key 下发 remove_config，与具体隧道类型无关（客户端 remove 处理器按 key 删服务）。
func (e *ARpcClientEngine) RemoveByKey(key string) error {
	retryPush("client", e.code, func() error {
		var relay string
		if err := e.client.Call("remove_config", key, &relay, time.Second*30); err != nil {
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
