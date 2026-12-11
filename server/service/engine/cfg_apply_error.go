package engine

import (
	"fmt"
	"strings"
	"time"

	"server/global"
	"server/model"
	"server/repository"
	"server/repository/cache"
	"server/repository/query"
	"server/service/common/alert"

	"go.uber.org/zap"
)

// 配置隧道增强期2：应用层失败（配置本身错误，永久性）与传输层失败分类处理。
// 客户端 custom_cfg 应用失败应答带 "apply_error: " 前缀（旧客户端无前缀→按旧路径重试，兼容）。
// 应用失败：落库归因 + 一次性告警 + 出对账队列，不重试不重推；用户修改保存（tag 变化）后恢复。

const cfgApplyErrorPrefix = "apply_error:"

// isCfgApplyError 判定是否配置应用层永久性失败。
func isCfgApplyError(err error) bool {
	return err != nil && strings.Contains(err.Error(), cfgApplyErrorPrefix)
}

// noteCfgApplyFailure 记录应用失败归因（锁定当前内容版本 tag），出对账队列，发一次性告警。
func noteCfgApplyFailure(code string, cause error) {
	if global.DB == nil {
		return
	}
	db, _, log := repository.Get("")
	cfg, _ := db.FrpClientCfg.Where(db.FrpClientCfg.Code.Eq(code)).First()
	if cfg == nil {
		return
	}
	msg := cause.Error()
	msg = strings.TrimPrefix(msg, "agent rejected push: ")
	msg = strings.TrimPrefix(msg, cfgApplyErrorPrefix+" ")
	msg = strings.TrimSpace(msg)

	// 用 UpdateColumns 跳过 gorm 自动 updated_at：归因 tag 必须锁定失败时的内容版本，
	// 若 bump UpdatedAt 会导致期望态 tag 漂移（豁免失效 + 对账误判重推）。
	if err := global.DB.GetDB().Model(&model.FrpClientCfg{}).
		Where("code = ?", code).
		UpdateColumns(map[string]any{
			"apply_error":     msg,
			"apply_error_at":  time.Now().Unix(),
			"apply_error_tag": singleTag(cfg.UpdatedAt),
		}).Error; err != nil {
		log.Error("记录配置隧道应用失败归因失败", zap.String("code", code), zap.Error(err))
		return
	}
	// 永久性失败不再对账重推（期望态亦按 tag 豁免，见 expected.go）。
	cache.RemovePushPending("client", code)
	alert.DispatchPayload(model.ALERT_EVENT_CFG_APPLY_FAILED, model.ALERT_TARGET_CLIENT, cfg.ClientCode, cfg.UserCode,
		"配置隧道应用失败",
		fmt.Sprintf("配置隧道「%s」应用失败，需修改配置后重新保存：%s", cfg.Name, msg),
		map[string]any{"kind": "cfg", "code": code, "cause": msg})
}

// notePushSuccess 推送成功即清除该 code 的历史应用失败归因（仅 cfg 表可能命中，其余类型空操作）。
// UpdateColumns：写零值且跳过自动 updated_at（清除归因不应改变内容版本 tag）。
func notePushSuccess(kind, code string) {
	if kind != "client" || global.DB == nil {
		return
	}
	global.DB.GetDB().Model(&model.FrpClientCfg{}).
		Where("code = ? AND apply_error != ''", code).
		UpdateColumns(map[string]any{"apply_error": "", "apply_error_at": 0, "apply_error_tag": ""})
}

// ClientCfgApplyFailed 返回该客户端"当前内容版本已归因应用失败"的 cfg code 集合。
// 期望态与对账多余清理均豁免这些 key：不重推坏配置，也不误删客户端残留的旧实例。
func ClientCfgApplyFailed(tx *query.Query, clientCode string) map[string]bool {
	out := make(map[string]bool)
	cfgs, _ := tx.FrpClientCfg.Where(tx.FrpClientCfg.ClientCode.Eq(clientCode)).Find()
	for _, c := range cfgs {
		if c.ApplyError != "" && c.ApplyErrorTag == singleTag(c.UpdatedAt) {
			out[c.Code] = true
		}
	}
	return out
}