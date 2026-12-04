package engine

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

func setupLBDB(t *testing.T) *query.Query {
	t.Helper()
	dir := t.TempDir()
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "t.db")), &gorm.Config{NamingStrategy: schema.NamingStrategy{SingularTable: true}})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.GostLoadBalancerGroup{}); err != nil {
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

func TestResolveLoadBalancerLegacyFallback(t *testing.T) {
	db := setupLBDB(t)
	lb := resolveLoadBalancer(db, "", "legacy-group", "legacy-key")
	if lb.Group != "legacy-group" || lb.GroupKey != "legacy-key" {
		t.Fatalf("legacy fallback = %+v", lb)
	}
}

func TestResolveLoadBalancerManagedGroup(t *testing.T) {
	db := setupLBDB(t)
	if err := db.GostLoadBalancerGroup.Create(&model.GostLoadBalancerGroup{
		Base: model.Base{Code: "g1"}, GroupKey: "secret", Enable: 1, Type: model.GOST_LB_TYPE_TCP,
	}); err != nil {
		t.Fatal(err)
	}
	lb := resolveLoadBalancer(db, "g1", "ignored", "ignored")
	if lb.Group != "g1" || lb.GroupKey != "secret" {
		t.Fatalf("managed group = %+v, want g1/secret", lb)
	}
}

func TestResolveLoadBalancerDisabledGroup(t *testing.T) {
	db := setupLBDB(t)
	if err := db.GostLoadBalancerGroup.Create(&model.GostLoadBalancerGroup{
		Base: model.Base{Code: "g1"}, GroupKey: "secret", Enable: 2,
	}); err != nil {
		t.Fatal(err)
	}
	lb := resolveLoadBalancer(db, "g1", "ignored", "ignored")
	if lb.Group != "" || lb.GroupKey != "" {
		t.Fatalf("disabled group should inject empty LB, got %+v", lb)
	}
}

func TestResolveLoadBalancerMissingGroup(t *testing.T) {
	db := setupLBDB(t)
	lb := resolveLoadBalancer(db, "nope", "ignored", "ignored")
	if lb.Group != "" || lb.GroupKey != "" {
		t.Fatalf("missing group should inject empty LB, got %+v", lb)
	}
}
