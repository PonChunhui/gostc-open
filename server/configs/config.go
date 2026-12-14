package configs

import (
	"time"
)

type Config struct {
	Address    string        `yaml:"address"`
	AuthKey    string        `yaml:"auth-key"`
	AuthExp    time.Duration `yaml:"auth-exp"`
	AuthRenew  time.Duration `yaml:"auth-renew"`
	DbType     string        `yaml:"db-type"`
	Sqlite     Sqlite        `yaml:"sqlite"`
	Mysql      Mysql         `yaml:"mysql"`
	Cache      Cache         `yaml:"cache"`
	Encrypt    Encrypt       `yaml:"encrypt"`
	Health     Health        `yaml:"health"`
	Metric     Metric        `yaml:"metric"`
	Audit      Audit         `yaml:"audit"`
	ACME       ACME          `yaml:"acme"`
	DBResolver DBResolver    `yaml:"db-resolver"`
	Pay        Pay           `yaml:"pay"`
	Traffic    Traffic       `yaml:"traffic"`
	Reconcile  Reconcile     `yaml:"reconcile"`
	Review     Review        `yaml:"review"`
	// P2PStunServer 下发给P2P两端frpc的NatHoleSTUNServer地址。
	// 留空时frp使用内置默认stun.easyvoip.com:3478（国内大多不可达）。
	// 应指向自建双IP STUN的主应答器，例如 "124.222.160.204:3478"。
	P2PStunServer string `yaml:"p2p-stun-server"`
	// DataPlaneTLS E2：数据面 frpc→frps 的 TLS 开关（frp 原生 transport.tls.enable，零 fork/零 schema）。
	// nil 沿用 frp 默认（启用 TLS，向后兼容）；显式 true 强制启用，显式 false 关闭（兼容特殊部署）。
	// 启用时 frps 侧需支持 TLS（frps 默认接受 TLS 连接，自签证书或配置证书均可）。
	DataPlaneTLS *bool `yaml:"data-plane-tls"`
	// DataPlaneTLSUseSystemCa H：frpc 校验节点证书时使用系统 CA（frp 0.72 transport.tls.useSystemCa）。
	// 节点使用公共 CA 签发证书时可开启，免去自签 CA 分发；默认 false 沿用 frp 行为（不校验证书）。
	// R1/D5 联动约束：节点 frps 可信证书下发尚未实现（frps 自签证书），开启会在配置加载期被
	// frpwire.ValidateUseSystemCa 拒绝（fail-fast）；证书下发另立任务，见 PRD §5。
	DataPlaneTLSUseSystemCa bool `yaml:"data-plane-tls-use-system-ca"`
}
