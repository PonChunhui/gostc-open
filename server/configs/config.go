package configs

import (
	"time"
)

type Config struct {
	Address   string        `yaml:"address"`
	AuthKey   string        `yaml:"auth-key"`
	AuthExp   time.Duration `yaml:"auth-exp"`
	AuthRenew time.Duration `yaml:"auth-renew"`
	DbType    string        `yaml:"db-type"`
	Sqlite    Sqlite        `yaml:"sqlite"`
	Mysql     Mysql         `yaml:"mysql"`
	Cache     Cache         `yaml:"cache"`
	Encrypt   Encrypt       `yaml:"encrypt"`
	Health    Health        `yaml:"health"`
	Metric    Metric        `yaml:"metric"`
	ACME      ACME          `yaml:"acme"`
	DBResolver DBResolver   `yaml:"db-resolver"`
	Pay       Pay           `yaml:"pay"`
	DNS       DNS           `yaml:"dns"`
	Failover  Failover      `yaml:"failover"`
	// P2PStunServer 下发给P2P两端frpc的NatHoleSTUNServer地址。
	// 留空时frp使用内置默认stun.easyvoip.com:3478（国内大多不可达）。
	// 应指向自建双IP STUN的主应答器，例如 "124.222.160.204:3478"。
	P2PStunServer string `yaml:"p2p-stun-server"`
}
