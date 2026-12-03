package service

import (
	"testing"
)

// TestConfigSigDetectsServerChange D3：配置签名须对 serverAddr 等关键参数变化敏感，
// 对相同配置稳定——这是 visitor 周期刷新判定"是否需要重建"的依据。
func TestConfigSigDetectsServerChange(t *testing.T) {
	base := TunnelConfig{}
	base.Common.ServerAddr = "node-a.example.com"
	base.Common.ServerPort = 7000
	base.STCP.Name = "stcp-1"
	base.STCP.ServerName = "secret-tunnel"
	base.STCP.SecretKey = "key"

	if configSig(base) != configSig(base) {
		t.Fatal("相同配置签名应稳定")
	}

	// 节点 failover：serverAddr 变化必须被检测到。
	moved := base
	moved.Common.ServerAddr = "node-b.example.com"
	if configSig(base) == configSig(moved) {
		t.Fatal("serverAddr 变化应改变签名（触发 visitor 重建）")
	}

	// visitor 密钥变化也应被检测到。
	rekey := base
	rekey.STCP.SecretKey = "key2"
	if configSig(base) == configSig(rekey) {
		t.Fatal("SecretKey 变化应改变签名")
	}

	// P2P 配置同理。
	p := P2PConfig{}
	p.Common.ServerAddr = "node-a.example.com"
	p.XTCP.Name = "xtcp-1"
	p2 := p
	p2.Common.ServerAddr = "node-b.example.com"
	if configSig(p) == configSig(p2) {
		t.Fatal("P2P serverAddr 变化应改变签名")
	}
}