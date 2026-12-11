package frpwire

import (
	"testing"

	v1 "github.com/fatedier/frp/pkg/config/v1"
	"server/global"
)

// TestApplyWireTLS R1：节点级 wire protocol 与数据面 TLS 注入断言。
func TestApplyWireTLS(t *testing.T) {
	oldTLS, oldCa := global.Config.DataPlaneTLS, global.Config.DataPlaneTLSUseSystemCa
	defer func() { global.Config.DataPlaneTLS, global.Config.DataPlaneTLSUseSystemCa = oldTLS, oldCa }()

	enable := true
	global.Config.DataPlaneTLS = &enable
	global.Config.DataPlaneTLSUseSystemCa = false

	var tr v1.ClientTransportConfig
	ApplyWireTLS(&tr, "v2")
	if tr.WireProtocol != "v2" {
		t.Fatalf("WireProtocol = %q, want v2", tr.WireProtocol)
	}
	if tr.TLS.Enable == nil || !*tr.TLS.Enable {
		t.Fatal("DataPlaneTLS=true must propagate")
	}
	if tr.TLS.UseSystemCa {
		t.Fatal("UseSystemCa should follow global config (false)")
	}

	// 空 wireProtocol 保留空值，由 frp Complete 默认 v1（与节点侧既有语义一致）。
	var tr2 v1.ClientTransportConfig
	ApplyWireTLS(&tr2, "")
	if tr2.WireProtocol != "" {
		t.Fatalf("empty WireProtocol should stay empty, got %q", tr2.WireProtocol)
	}

	global.Config.DataPlaneTLSUseSystemCa = true
	var tr3 v1.ClientTransportConfig
	ApplyWireTLS(&tr3, "v1")
	if !tr3.TLS.UseSystemCa {
		t.Fatal("DataPlaneTLSUseSystemCa=true must propagate")
	}
}

// TestValidateUseSystemCa D5/M1 联动校验：证书下发未实现前拒绝开启 useSystemCa。
func TestValidateUseSystemCa(t *testing.T) {
	old := global.Config.DataPlaneTLSUseSystemCa
	defer func() { global.Config.DataPlaneTLSUseSystemCa = old }()

	global.Config.DataPlaneTLSUseSystemCa = false
	if err := ValidateUseSystemCa(); err != nil {
		t.Fatalf("default false should pass, got %v", err)
	}
	global.Config.DataPlaneTLSUseSystemCa = true
	if err := ValidateUseSystemCa(); err == nil {
		t.Fatal("useSystemCa=true must be rejected before node cert provisioning lands")
	}
}