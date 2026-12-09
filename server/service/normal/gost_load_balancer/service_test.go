package service

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
	"server/global"
	"server/model"
	"server/pkg/jwt"
	"server/pkg/memory"
	"server/repository/query"
	"server/service/common/node_port"
)

func setupGroupDB(t *testing.T) *query.Query {
	t.Helper()
	dir := t.TempDir()
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "t.db")), &gorm.Config{NamingStrategy: schema.NamingStrategy{SingularTable: true}})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.GostNode{}, &model.SystemUser{}, &model.GostLoadBalancerGroup{}, &model.GostClientForward{}, &model.GostClientHost{}, &model.GostNodePort{}); err != nil {
		t.Fatal(err)
	}
	q := query.Use(db)
	query.SetDefault(db)
	global.Cache = memory.NewMemory(filepath.Join(dir, "cache.db"), time.Hour)
	global.Logger = zap.NewNop()
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return q
}

func seedGroupNode(t *testing.T, db *query.Query) {
	t.Helper()
	if err := db.SystemUser.Create(&model.SystemUser{Base: model.Base{Code: "u1"}, Account: "alice"}); err != nil {
		t.Fatal(err)
	}
	node := &model.GostNode{
		Base:         model.Base{Code: "n1"},
		Address:      "127.0.0.1:7000",
		ForwardPorts: "9000-9100",
		Forward:      1,
		Web:          1,
	}
	if err := db.GostNode.Create(node); err != nil {
		t.Fatal(err)
	}
	node_port.Arrange(db, "n1")
}

func TestCreateTcpGroupExplicitPort(t *testing.T) {
	db := setupGroupDB(t)
	seedGroupNode(t, db)
	err := Service.Create(jwt.Claims{Code: "u1"}, CreateReq{Name: "web-lb", NodeCode: "n1", Type: model.GOST_LB_TYPE_TCP, Port: "9005"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	group, _ := db.GostLoadBalancerGroup.Where(db.GostLoadBalancerGroup.UserCode.Eq("u1")).First()
	if group == nil {
		t.Fatal("group not created")
	}
	if group.Port != "9005" {
		t.Fatalf("port = %s, want 9005", group.Port)
	}
	if len(group.GroupKey) != 32 {
		t.Fatalf("groupKey len = %d, want 32", len(group.GroupKey))
	}
	if group.Code == "" {
		t.Fatal("group code empty")
	}
	np, _ := db.GostNodePort.Where(db.GostNodePort.NodeCode.Eq("n1"), db.GostNodePort.Port.Eq("9005")).First()
	if np == nil {
		t.Fatal("group port not reserved in GostNodePort")
	}
}

func TestCreateTcpGroupAutoPort(t *testing.T) {
	db := setupGroupDB(t)
	seedGroupNode(t, db)
	if err := Service.Create(jwt.Claims{Code: "u1"}, CreateReq{Name: "auto", NodeCode: "n1", Type: model.GOST_LB_TYPE_TCP}); err != nil {
		t.Fatalf("create: %v", err)
	}
	group, _ := db.GostLoadBalancerGroup.Where(db.GostLoadBalancerGroup.UserCode.Eq("u1")).First()
	if group == nil || group.Port == "" {
		t.Fatal("auto port not assigned")
	}
}

func TestCreateGroupBadType(t *testing.T) {
	db := setupGroupDB(t)
	seedGroupNode(t, db)
	if err := Service.Create(jwt.Claims{Code: "u1"}, CreateReq{Name: "x", NodeCode: "n1", Type: "udp"}); err == nil {
		t.Fatal("expected error for bad type")
	}
}

func TestCreateGroupPortOccupied(t *testing.T) {
	db := setupGroupDB(t)
	seedGroupNode(t, db)
	if err := db.GostNodePort.Create(&model.GostNodePort{NodeCode: "n1", Port: "9005"}); err != nil {
		t.Fatal(err)
	}
	node_port.Arrange(db, "n1")
	if err := Service.Create(jwt.Claims{Code: "u1"}, CreateReq{Name: "x", NodeCode: "n1", Type: model.GOST_LB_TYPE_TCP, Port: "9005"}); err == nil {
		t.Fatal("expected error for occupied port")
	}
}

func TestDeleteGroupWithMembers(t *testing.T) {
	db := setupGroupDB(t)
	seedGroupNode(t, db)
	if err := Service.Create(jwt.Claims{Code: "u1"}, CreateReq{Name: "g", NodeCode: "n1", Type: model.GOST_LB_TYPE_TCP, Port: "9005"}); err != nil {
		t.Fatal(err)
	}
	group, _ := db.GostLoadBalancerGroup.Where(db.GostLoadBalancerGroup.UserCode.Eq("u1")).First()
	if err := db.GostClientForward.Create(&model.GostClientForward{
		Base: model.Base{Code: "f1"}, UserCode: "u1", NodeCode: "n1", Port: "9005", LoadBalancerGroupCode: group.Code,
	}); err != nil {
		t.Fatal(err)
	}
	if err := Service.Delete(jwt.Claims{Code: "u1"}, DeleteReq{Code: group.Code}); err == nil {
		t.Fatal("expected error deleting group with members")
	}
}

func TestDeleteEmptyGroupReleasesPort(t *testing.T) {
	db := setupGroupDB(t)
	seedGroupNode(t, db)
	if err := Service.Create(jwt.Claims{Code: "u1"}, CreateReq{Name: "g", NodeCode: "n1", Type: model.GOST_LB_TYPE_TCP, Port: "9005"}); err != nil {
		t.Fatal(err)
	}
	group, _ := db.GostLoadBalancerGroup.Where(db.GostLoadBalancerGroup.UserCode.Eq("u1")).First()
	if err := Service.Delete(jwt.Claims{Code: "u1"}, DeleteReq{Code: group.Code}); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if g, _ := db.GostLoadBalancerGroup.Where(db.GostLoadBalancerGroup.Code.Eq(group.Code)).First(); g != nil {
		t.Fatal("group still exists")
	}
	if np, _ := db.GostNodePort.Where(db.GostNodePort.NodeCode.Eq("n1"), db.GostNodePort.Port.Eq("9005")).First(); np != nil {
		t.Fatal("group port not released")
	}
}
