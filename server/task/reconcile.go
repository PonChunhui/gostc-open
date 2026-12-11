package task

import (
	"fmt"
	"server/model"
	"server/repository"
	cache2 "server/repository/cache"
	"server/repository/query"
	"server/service/common/alert"
	"server/service/common/certpick"
	"server/service/engine"
)

// pushAlertThreshold 对账连续失败次数达到该阈值发一次 push_failed 告警（之后不再重复）。
const pushAlertThreshold = 5

// driftAlertThreshold 期望态连续不一致轮数达到该阈值发一次 push_failed 告警。
const driftAlertThreshold = 3

// reconcilePushes 一期 FR4：周期重推离线期间丢失的配置推送（pending 队列驱动）。
// 引擎就绪即重推并出队；仍未就绪则累加尝试次数，达阈值告警。重推若再次失败，
// cmd 层会重新入队，形成自愈循环。
func reconcilePushes() {
	db, _, _ := repository.Get("")
	for _, p := range cache2.ListPushPending() {
		switch p.Kind {
		case "client":
			if !cache2.GetClientOnline(p.Code) || !engine.ClientEngineReady(p.Code) {
				notePushFailure(p)
				continue
			}
			engine.ClientAllConfigUpdateByClientCode(db, p.Code)
			cache2.RemovePushPending("client", p.Code)
		case "node":
			if !cache2.GetNodeOnline(p.Code) || !engine.NodeEngineReady(p.Code) {
				notePushFailure(p)
				continue
			}
			engine.NodeConfig(db, p.Code)
			reconcileNodeGateway(db, p.Code)
			cache2.RemovePushPending("node", p.Code)
		default:
			cache2.RemovePushPending(p.Kind, p.Code)
		}
	}
}

// notePushFailure 引擎仍未就绪：累加尝试次数，达阈值发一次 push_failed 告警。
func notePushFailure(p cache2.PushPending) {
	updated := cache2.BumpPushAttempts(p.Kind, p.Code)
	if updated.Alerted || updated.Attempts < pushAlertThreshold {
		return
	}
	target := model.ALERT_TARGET_CLIENT
	if p.Kind == "node" {
		target = model.ALERT_TARGET_NODE
	}
	alert.DispatchPayload(model.ALERT_EVENT_PUSH_FAILED, target, p.Code, "",
		"配置推送持续失败，等待对账自愈",
		fmt.Sprintf("%s %s 的配置推送多次未送达（引擎离线或重试耗尽），已入对账队列持续重推", p.Kind, p.Code),
		map[string]any{"kind": p.Kind, "code": p.Code, "attempts": updated.Attempts})
	cache2.MarkPushAlerted(p.Kind, p.Code)
}

// reconcileNodeGateway 重推节点上所有启用 host 隧道的网关路由。
// ARpcNodeEngine.Ingress 为空操作，故逐条按当前归属重推（与 doSwitch 网关跟随同构）。
func reconcileNodeGateway(db *query.Query, code string) {
	node, _ := db.GostNode.Where(db.GostNode.Code.Eq(code)).First()
	if node == nil {
		return
	}
	hosts, _ := db.GostClientHost.Where(db.GostClientHost.NodeCode.Eq(code), db.GostClientHost.Enable.Eq(1)).Find()
	for _, h := range hosts {
		domain := h.GetCustomDomain()
		if domain == "" {
			domain = h.DomainPrefix + "." + node.Domain
		}
		cert, key := certpick.ForDomain(db, h, domain)
		engine.NodeAddDomain(db, code, domain, cert, key, h.CustomForceHttps)
	}
}

// reconcileExpectedState C2/C6：期望态对账兜底。客户端周期上报应用态（key→tag），
// 服务端以 DB updatedAt 派生期望态并比对：缺失/不一致 → 按类型补推；客户端多出的 key →
// 下发 Remove（清理离线期间被删除/封禁却残留的隧道）。连续 N 轮不一致发一次 push_failed 告警。
// 与 pending 队列互补：队列覆盖"引擎离线"快速通道，期望态比对覆盖一切静默漂移
// （含 checkUpdate 拒绝、停止再启动死态、同秒 tag 冲突），并顺带重建注册态（C5）。
func reconcileExpectedState() {
	db, _, _ := repository.Get("")
	for code := range cache2.ListClientApplied() {
		if !cache2.GetClientOnline(code) || !engine.ClientEngineReady(code) {
			continue
		}
		applied, ok := cache2.GetClientApplied(code)
		if !ok {
			continue // 陈旧上报不参与比对
		}
		expected := engine.ClientExpectedState(db, code)
		// 配置隧道增强期2：应用失败豁免的 cfg 既不补推也不按"多余"清理（避免误删旧实例/误报漂移）。
		applyFailed := engine.ClientCfgApplyFailed(db, code)
		drift := false
		for key, exp := range expected {
			if tag, present := applied[key]; !present || tag != exp.Tag {
				drift = true
				engine.ClientPushByCode(db, exp.Kind, key)
			}
		}
		for key := range applied {
			if applyFailed[key] {
				continue
			}
			if _, present := expected[key]; !present {
				drift = true
				engine.ClientRemoveByKey(code, key)
			}
		}
		if drift {
			if cache2.BumpClientDrift(code) == driftAlertThreshold {
				alert.DispatchPayload(model.ALERT_EVENT_PUSH_FAILED, model.ALERT_TARGET_CLIENT, code, "",
					"客户端配置与面板持续不一致",
					fmt.Sprintf("客户端 %s 的应用态连续 %d 轮与面板期望态不一致，已自动补推/清理多余隧道", code, driftAlertThreshold),
					map[string]any{"code": code, "rounds": driftAlertThreshold})
			}
		} else {
			cache2.ResetClientDrift(code)
		}
	}
}
