package task

import (
	"strconv"
	"testing"

	"server/global"
	"server/model"
	"server/service/engine"
)

// TestCfgApplyFailedExemption 配置隧道增强期2：当前内容版本已归因应用失败的 cfg
// 豁免期望态（不对账重推坏配置）；用户修改保存（tag 变化）后自动恢复期望。
func TestCfgApplyFailedExemption(t *testing.T) {
	q := openPhase1DB(t, &model.FrpClientCfg{})

	// cfg1：应用失败且 tag 锁定当前版本 → 豁免（UpdateColumns 保持 UpdatedAt 不变，与生产归因路径一致）
	_ = q.FrpClientCfg.Create(&model.FrpClientCfg{Base: model.Base{Code: "cfg1"}, ClientCode: "c1", Enable: 1})
	c1, _ := q.FrpClientCfg.Where(q.FrpClientCfg.Code.Eq("cfg1")).First()
	tag1 := strconv.FormatInt(c1.UpdatedAt.UnixNano(), 10)
	global.DB.GetDB().Model(&model.FrpClientCfg{}).Where("code = ?", "cfg1").
		UpdateColumns(map[string]any{"apply_error": "bad config", "apply_error_at": 1, "apply_error_tag": tag1})

	// cfg2：应用失败但 tag 是旧版本（用户已修改保存）→ 恢复期望
	_ = q.FrpClientCfg.Create(&model.FrpClientCfg{Base: model.Base{Code: "cfg2"}, ClientCode: "c1", Enable: 1})
	global.DB.GetDB().Model(&model.FrpClientCfg{}).Where("code = ?", "cfg2").
		UpdateColumns(map[string]any{"apply_error": "old failure", "apply_error_at": 1, "apply_error_tag": "stale-tag"})

	// cfg3：正常 → 期望
	_ = q.FrpClientCfg.Create(&model.FrpClientCfg{Base: model.Base{Code: "cfg3"}, ClientCode: "c1", Enable: 1})

	expected := engine.ClientExpectedState(q, "c1")
	if _, ok := expected["cfg1"]; ok {
		t.Fatal("当前版本应用失败的 cfg 应豁免期望态")
	}
	if _, ok := expected["cfg2"]; !ok {
		t.Fatal("tag 已过期（内容已修改）的 cfg 应恢复期望态")
	}
	if _, ok := expected["cfg3"]; !ok {
		t.Fatal("正常 cfg 应纳入期望态")
	}

	failed := engine.ClientCfgApplyFailed(q, "c1")
	if !failed["cfg1"] {
		t.Fatal("cfg1 应在应用失败豁免集合（对账多余清理亦跳过）")
	}
	if failed["cfg2"] || failed["cfg3"] {
		t.Fatal("cfg2/cfg3 不应在豁免集合")
	}
}