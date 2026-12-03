package configs

// Reconcile 配置推送对账（独立于已移除的故障转移）。
// 周期重推离线期间丢失的配置推送，并比对客户端应用态做期望态对账兜底。
type Reconcile struct {
	PushReconcileSec int `yaml:"push-reconcile-sec"`
}

// PushReconcileSecOr 返回推送对账周期（秒），未配置或非法时默认 60。
func (r Reconcile) PushReconcileSecOr() int {
	if r.PushReconcileSec <= 0 {
		return 60
	}
	return r.PushReconcileSec
}
