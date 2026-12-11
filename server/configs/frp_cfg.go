package configs

// FrpCfg 配置隧道（原生 FRPC/FRPS 配置）相关开关。
type FrpCfg struct {
	// VerifyOnSave 保存门禁：开启时 Create/Update 强制静态校验，失败阻断保存；
	// 默认 false（仅前端"校验"按钮提示，不阻断），见 PRD R7/§9.2。
	VerifyOnSave bool `yaml:"verify-on-save"`
}