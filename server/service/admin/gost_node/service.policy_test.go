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
	"server/pkg/memory"
	"server/repository/query"
)

func setupPolicyDB(t *testing.T) *query.Query {
	t.Helper()
	dir := t.TempDir()
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "t.db")), &gorm.Config{NamingStrategy: schema.NamingStrategy{SingularTable: true}})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.GostNode{}, &model.GostNodePort{}, &model.GostClientForward{}, &model.GostClientHost{}, &model.GostClient{}); err != nil {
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

func policyOf(t *testing.T, db *query.Query, code string) (int, int) {
	t.Helper()
	n, err := db.GostNode.Where(db.GostNode.Code.Eq(code)).First()
	if err != nil {
		t.Fatal(err)
	}
	return n.AllowMultiplexer, n.AllowPortRange
}

// 回归：策略列带 default:1，GORM Create 省略零值并把结构体字段重置回默认值；
// Create 服务须用归一后的 req 值 UpdateSimple 落库，禁止态(0)才能生效。
func TestCreatePolicyZeroPersists(t *testing.T) {
	db := setupPolicyDB(t)
	err := Service.Create(CreateReq{
		Name: "n", Address: "127.0.0.1:7000", Protocol: "tcp",
		Web: 1, Tunnel: 1, Forward: 1, Proxy: 1, P2P: 1,
		ForwardPorts: "9000-9100", AllowMultiplexer: 0, AllowPortRange: 0,
	})
	if err != nil {
		t.Fatal(err)
	}
	n, err := db.GostNode.Where(db.GostNode.Name.Eq("n")).First()
	if err != nil {
		t.Fatal(err)
	}
	mux, pr := policyOf(t, db, n.Code)
	if mux != 0 || pr != 0 {
		t.Fatalf("create disallow: want 0/0, got %d/%d", mux, pr)
	}
}

// 回归：Update 设禁止(0)须真正落库。GORM Save 同样省略零值并重置结构体字段，
// 故 Update 服务用归一后的 req 值 UpdateSimple 显式写值（曾因此 bug 导致停用不生效）。
func TestUpdatePolicyZeroPersists(t *testing.T) {
	db := setupPolicyDB(t)
	node := &model.GostNode{Base: model.Base{Code: "n1"}, Name: "n", Address: "127.0.0.1:7000", Protocol: "tcp", ForwardPorts: "9000-9100", AllowMultiplexer: 1, AllowPortRange: 1}
	if err := db.GostNode.Create(node); err != nil {
		t.Fatal(err)
	}
	if _, err := db.GostNode.Where(db.GostNode.Code.Eq("n1")).UpdateSimple(
		db.GostNode.AllowMultiplexer.Value(1), db.GostNode.AllowPortRange.Value(1),
	); err != nil {
		t.Fatal(err)
	}

	base := UpdateReq{Code: "n1", Name: "n", Address: "127.0.0.1:7000", Protocol: "tcp", Web: 1, Tunnel: 1, Forward: 1, Proxy: 1, P2P: 1, ForwardPorts: "9000-9100"}

	// 禁止
	req := base
	req.AllowMultiplexer, req.AllowPortRange = 0, 0
	if err := Service.Update(req); err != nil {
		t.Fatal(err)
	}
	if mux, pr := policyOf(t, db, "n1"); mux != 0 || pr != 0 {
		t.Fatalf("update disallow: want 0/0, got %d/%d", mux, pr)
	}

	// 重新允许
	req = base
	req.AllowMultiplexer, req.AllowPortRange = 1, 1
	if err := Service.Update(req); err != nil {
		t.Fatal(err)
	}
	if mux, pr := policyOf(t, db, "n1"); mux != 1 || pr != 1 {
		t.Fatalf("update allow: want 1/1, got %d/%d", mux, pr)
	}
}
