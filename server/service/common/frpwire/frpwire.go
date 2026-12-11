// Package frpwire R1：托管 frpc 与 visitor（私有隧道/P2P 访问端）共享的
// wire protocol 与数据面 TLS 注入，消除两处配置生成的语义漂移。
//
// 副作用说明（横切约定：引用 frp/fork API 必须附副作用说明）：
//   - ApplyWireTLS 只读 global.Config，写入调用方传入的 transport 结构，无其他副作用。
//   - 不注入 ClientID：frps 对显式 ClientID 强制唯一（fork server/registry/registry.go
//     enforceUnique，冲突时 server/control.go 拒绝新登录）。visitor 是多对一场景
//     （多访客共用同一隧道凭据、各自独立 runID），静态 ClientID 会导致第二个访客
//     被永久拒绝（PRD v0.1 评审 B1）。ClientID 留空时 frps 以 runID 兜底且不强制
//     唯一，隧道归因继续依赖 metas user/password。
//   - WireProtocol 空值由 frp Complete 默认为 v1；frps 0.69+ 按连接自动识别 v1/v2。
package frpwire

import (
	"errors"

	v1 "github.com/fatedier/frp/pkg/config/v1"
	"server/global"
)

// ApplyWireTLS 注入节点级 wire protocol 开关与数据面 TLS 配置。
// wireProtocol 传节点配置值（node.WireProtocol），空值沿用 frp 默认 v1。
func ApplyWireTLS(t *v1.ClientTransportConfig, wireProtocol string) {
	// C：节点级 wire protocol 开关（v2=AEAD 控制通道加密+UDP 二进制编码）。
	t.WireProtocol = wireProtocol
	// E2：数据面 TLS 开关，nil 沿用 frp 默认（启用），可经配置 data-plane-tls 显式控制。
	// H：useSystemCa 开启时用系统 CA 校验节点证书（0.72+），可用性受 ValidateUseSystemCa 联动约束。
	t.TLS = v1.TLSClientConfig{
		Enable:    global.Config.DataPlaneTLS,
		TLSConfig: v1.TLSConfig{UseSystemCa: global.Config.DataPlaneTLSUseSystemCa},
	}
}

// ValidateUseSystemCa D5/M1 联动校验：节点 frps 当前未注入可信 TLS 证书
// （arpc.node.engine.go 的 ServerTransportConfig 仅 MaxPoolCount，frps 使用自签证书），
// useSystemCa=true 时系统 CA 必然校验失败。节点证书下发能力另立任务（PRD §5），
// 落地前拒绝开启该开关，配置加载期 fail-fast 给出明确错误。
func ValidateUseSystemCa() error {
	if global.Config.DataPlaneTLSUseSystemCa {
		return errors.New("data-plane-tls-use-system-ca=true 当前不可用：节点 frps 可信证书下发尚未实现" +
			"（frps 为自签证书，系统 CA 校验必然失败；见 PRD R1/D5，证书下发另立任务），请改为 false")
	}
	return nil
}