package service

import (
	"reflect"
	"testing"

	"server/global"
	"server/model"
)

// TestVisitorCommonNoClientID B1 防回归：visitor 公共配置禁止注入静态 ClientID。
// frps 对显式 ClientID 强制唯一（fork server/registry），多访客共用同一隧道凭据、
// 各自独立 runID，静态 ClientID 会导致第二个访客被拒绝登录。
// ClientID 留空时 frps 以 runID 兜底且不强制唯一，多访客可并发接入。
func TestVisitorCommonNoClientID(t *testing.T) {
	node := model.GostNode{Base: model.Base{Code: "node1"}, Address: "1.2.3.4:7000", Protocol: "tcp", WireProtocol: "v2"}
	auth := model.GostAuth{User: "u1", Password: "p1"}

	// 模拟两个访客端拉取同一隧道配置：配置层必须完全一致且 ClientID 为空，
	// 运行时由各自 frpc 进程生成不同 runID，frps 不做唯一性互斥。
	v1cfg := visitorCommon(node, auth)
	v2cfg := visitorCommon(node, auth)
	if v1cfg.ClientID != "" || v2cfg.ClientID != "" {
		t.Fatalf("visitor ClientID must stay empty (B1), got %q / %q", v1cfg.ClientID, v2cfg.ClientID)
	}
	if !reflect.DeepEqual(v1cfg, v2cfg) {
		t.Fatal("dual visitors must receive identical common config")
	}
	if v1cfg.Metadatas["user"] != "u1" || v1cfg.Metadatas["password"] != "p1" {
		t.Fatal("tunnel attribution must rely on metas user/password")
	}
}

// TestVisitorCommonWireTLS R1：visitor 与托管侧共享 WireProtocol/TLS 注入。
func TestVisitorCommonWireTLS(t *testing.T) {
	oldTLS, oldCa := global.Config.DataPlaneTLS, global.Config.DataPlaneTLSUseSystemCa
	defer func() { global.Config.DataPlaneTLS, global.Config.DataPlaneTLSUseSystemCa = oldTLS, oldCa }()
	enable := true
	global.Config.DataPlaneTLS = &enable
	global.Config.DataPlaneTLSUseSystemCa = false

	node := model.GostNode{Base: model.Base{Code: "node1"}, Address: "1.2.3.4:7000", Protocol: "tcp", WireProtocol: "v2"}
	cfg := visitorCommon(node, model.GostAuth{User: "u", Password: "p"})
	if cfg.Transport.WireProtocol != "v2" {
		t.Fatalf("visitor WireProtocol = %q, want v2 (node switch)", cfg.Transport.WireProtocol)
	}
	if cfg.Transport.TLS.Enable == nil || !*cfg.Transport.TLS.Enable {
		t.Fatal("visitor TLS must follow global DataPlaneTLS")
	}
	if cfg.Transport.Protocol != "tcp" {
		t.Fatalf("visitor Protocol = %q, want tcp", cfg.Transport.Protocol)
	}
	if cfg.Auth.Token != "node1" {
		t.Fatalf("visitor token = %q, want node code", cfg.Auth.Token)
	}

	// v1 节点回归：空 WireProtocol 保留空值（frp Complete 默认 v1）。
	nodeV1 := model.GostNode{Base: model.Base{Code: "node2"}, Address: "5.6.7.8:7000", Protocol: "tcp"}
	cfgV1 := visitorCommon(nodeV1, model.GostAuth{User: "u", Password: "p"})
	if cfgV1.Transport.WireProtocol != "" {
		t.Fatalf("v1 node WireProtocol should stay empty, got %q", cfgV1.Transport.WireProtocol)
	}
}