package service

import (
	"testing"

	"server/model"
	"server/pkg/jwt"
	"server/repository/query"
)

// seedAdvanced 建节点（指定策略）+ u1 的启用转发，返回 query。
func seedAdvanced(t *testing.T, allowMux, allowRange int) *query.Query {
	t.Helper()
	db := setupSshCommandDB(t)
	node := &model.GostNode{
		Base:             model.Base{Code: "n1"},
		Address:          "127.0.0.1:7000",
		ForwardPorts:     "9000-9100",
		AllowMultiplexer: allowMux,
		AllowPortRange:   allowRange,
	}
	if err := db.GostNode.Create(node); err != nil {
		t.Fatal(err)
	}
	// 策略列带 default:1，GORM Create 省略零值；UpdateSimple 显式落库（与生产 Create 服务一致）。
	if _, err := db.GostNode.Where(db.GostNode.Code.Eq("n1")).UpdateSimple(
		db.GostNode.AllowMultiplexer.Value(allowMux),
		db.GostNode.AllowPortRange.Value(allowRange),
	); err != nil {
		t.Fatal(err)
	}
	forward := &model.GostClientForward{
		Base:       model.Base{Code: "f1"},
		UserCode:   "u1",
		NodeCode:   "n1",
		ClientCode: "c1",
		Enable:     1,
		TargetIp:   "127.0.0.1",
		TargetPort: "18090",
		Port:       "9000",
	}
	if err := db.GostClientForward.Create(forward); err != nil {
		t.Fatal(err)
	}
	return db
}

// 节点禁止复用器时，设置 multiplexer 被拒。
func TestAdvancedRejectMultiplexerWhenNodeDisallows(t *testing.T) {
	db := seedAdvanced(t, 0, 1)
	err := Service.Advanced(jwt.Claims{Code: "u1"}, AdvancedReq{Code: "f1", Multiplexer: "tcpmux"})
	if err == nil || err.Error() != "该节点未开放复用器" {
		t.Fatalf("want 该节点未开放复用器, got %v", err)
	}
	f, _ := db.GostClientForward.Where(db.GostClientForward.Code.Eq("f1")).First()
	if f.Multiplexer != "" {
		t.Fatalf("被拒后不应写入 multiplexer, got %q", f.Multiplexer)
	}
}

// 节点禁止范围端口时，设置 portRange 被拒。
func TestAdvancedRejectPortRangeWhenNodeDisallows(t *testing.T) {
	db := seedAdvanced(t, 1, 0)
	err := Service.Advanced(jwt.Claims{Code: "u1"}, AdvancedReq{Code: "f1", PortRange: "9000-9010"})
	if err == nil || err.Error() != "该节点未开放范围端口" {
		t.Fatalf("want 该节点未开放范围端口, got %v", err)
	}
	f, _ := db.GostClientForward.Where(db.GostClientForward.Code.Eq("f1")).First()
	if f.PortRange != "" {
		t.Fatalf("被拒后不应写入 portRange, got %q", f.PortRange)
	}
}

// 节点允许时，multiplexer/portRange 正常写入（带宽字段已移除，不再影响）。
func TestAdvancedAllowsWhenNodePermits(t *testing.T) {
	db := seedAdvanced(t, 1, 1)
	err := Service.Advanced(jwt.Claims{Code: "u1"}, AdvancedReq{Code: "f1", Multiplexer: "tcpmux", PortRange: "9000-9010"})
	if err != nil {
		t.Fatalf("节点允许时应成功, got %v", err)
	}
	f, _ := db.GostClientForward.Where(db.GostClientForward.Code.Eq("f1")).First()
	if f.Multiplexer != "tcpmux" || f.PortRange != "9000-9010" {
		t.Fatalf("写入失败 mux=%q range=%q", f.Multiplexer, f.PortRange)
	}
}
