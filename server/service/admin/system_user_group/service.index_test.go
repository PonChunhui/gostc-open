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

func setupGroupDB(t *testing.T) *query.Query {
	t.Helper()
	dir := t.TempDir()
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "t.db")), &gorm.Config{NamingStrategy: schema.NamingStrategy{SingularTable: true}})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.SystemUserGroup{}, &model.SystemUser{}); err != nil {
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

// 回归：IndexValue(default:1000) 零值须落库。
func TestGroupIndexZeroPersists(t *testing.T) {
	db := setupGroupDB(t)
	if err := Service.Create(CreateReq{Name: "g", IndexValue: 0}); err != nil {
		t.Fatal(err)
	}
	g, err := db.SystemUserGroup.Where(db.SystemUserGroup.Name.Eq("g")).First()
	if err != nil {
		t.Fatal(err)
	}
	if g.IndexValue != 0 {
		t.Fatalf("create index 0: want 0, got %d", g.IndexValue)
	}
	if err := Service.Update(UpdateReq{Code: g.Code, Name: "g", IndexValue: 0}); err != nil {
		t.Fatal(err)
	}
	g, _ = db.SystemUserGroup.Where(db.SystemUserGroup.Code.Eq(g.Code)).First()
	if g.IndexValue != 0 {
		t.Fatalf("update index 0: want 0, got %d", g.IndexValue)
	}
}
