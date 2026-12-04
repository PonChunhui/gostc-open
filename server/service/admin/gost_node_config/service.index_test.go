package service

import (
	"path/filepath"
	"testing"

	"github.com/glebarez/sqlite"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
	"server/global"
	"server/model"
	"server/repository/query"
)

func setupConfigDB(t *testing.T) *query.Query {
	t.Helper()
	dir := t.TempDir()
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "t.db")), &gorm.Config{NamingStrategy: schema.NamingStrategy{SingularTable: true}})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.GostNodeConfig{}); err != nil {
		t.Fatal(err)
	}
	q := query.Use(db)
	query.SetDefault(db)
	global.Logger = zap.NewNop()
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return q
}

// 回归：IndexValue(default:1000) 零值须落库（0=排序置顶）。
func TestConfigIndexZeroPersists(t *testing.T) {
	db := setupConfigDB(t)
	if err := Service.Create(CreateReq{Name: "c", ChargingType: model.GOST_CONFIG_CHARGING_FREE, NodeCode: "n1", IndexValue: 0}); err != nil {
		t.Fatal(err)
	}
	cfg, err := db.GostNodeConfig.Where(db.GostNodeConfig.Name.Eq("c")).First()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.IndexValue != 0 {
		t.Fatalf("create index 0: want 0, got %d", cfg.IndexValue)
	}
	if err := Service.Update(UpdateReq{Code: cfg.Code, Name: "c", ChargingType: model.GOST_CONFIG_CHARGING_FREE, IndexValue: 0}); err != nil {
		t.Fatal(err)
	}
	cfg, _ = db.GostNodeConfig.Where(db.GostNodeConfig.Code.Eq(cfg.Code)).First()
	if cfg.IndexValue != 0 {
		t.Fatalf("update index 0: want 0, got %d", cfg.IndexValue)
	}
}
