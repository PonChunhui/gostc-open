package engine

import (
	"fmt"

	"server/model"
	"server/service/common/alert"
)

// retryPush 一期 FR4：异步推送重试（5 次、间隔 5s），耗尽后入对账队列，
// 由对账任务（server/task/reconcile.go）周期重推并在持续失败时告警，避免推送丢失静默不可见。
// C1：应用层失败（relay != success）同样视为推送失败，参与重试、入队与告警。
// C4：路由到 per-code 顺序推送 worker（push_worker.go），同 code 串行按提交序执行，
// 消除并发推送的乱序覆盖与同 key Del/Set 竞态；重试/入队/告警逻辑在 worker.execute 中。
func retryPush(kind, code string, fn func() error) {
	submitPush(kind, code, fn)
}

// relayErr 将应用层应答转换为错误：非 success 视为推送失败（C1）。
// 此前此处仅记日志并返回 nil，导致应用层失败一次都不重试、不入队、不告警。
func relayErr(relay string) error {
	if relay != "success" {
		return fmt.Errorf("agent rejected push: %s", relay)
	}
	return nil
}

// alertPushFailed 重试耗尽即发 push_failed 告警（告警系统自带按规则+对象的静默期，默认 5min，不会风暴）。
func alertPushFailed(kind, code string, cause error) {
	target := model.ALERT_TARGET_CLIENT
	if kind == "node" {
		target = model.ALERT_TARGET_NODE
	}
	alert.DispatchPayload(model.ALERT_EVENT_PUSH_FAILED, target, code, "",
		"配置推送失败，等待对账自愈",
		fmt.Sprintf("%s %s 的配置推送重试后仍失败（%s），已入对账队列持续重推", kind, code, cause.Error()),
		map[string]any{"kind": kind, "code": code, "cause": cause.Error()})
}
