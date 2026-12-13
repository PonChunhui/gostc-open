package traffic

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
	"server/global"
	"server/model"
	"server/pkg/memory"
	"server/repository/query"
)

func setupCatalogDB(t *testing.T) *query.Query {
	t.Helper()
	dir := t.TempDir()
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "t.db")), &gorm.Config{NamingStrategy: schema.NamingStrategy{SingularTable: true}})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.SystemTrafficTier{}); err != nil {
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

// TestSeedAndResolve 种子幂等；DB 优先解析；下架不可购；删除后配置兜底。
func TestSeedAndResolve(t *testing.T) {
	db := setupCatalogDB(t)
	SeedDefaults(db)
	SeedDefaults(db) // 幂等
	total, _ := db.SystemTrafficTier.Count()
	if total != 3 {
		t.Fatalf("种子应3条且幂等: %d", total)
	}
	list := List(db)
	if len(list) != 3 || list[0].ID != "pack-10gb" {
		t.Fatalf("列表不符: %+v", list)
	}
	tier := Resolve(db, "pack-50gb")
	if tier == nil || tier.GB != 50 || !tier.Price.Equal(decimal.NewFromInt(20)) {
		t.Fatalf("解析不符: %+v", tier)
	}
	// 下架不可购
	if _, err := db.SystemTrafficTier.Where(db.SystemTrafficTier.Code.Eq("pack-50gb")).UpdateSimple(db.SystemTrafficTier.Status.Value(model.TRAFFIC_TIER_STATUS_OFF)); err != nil {
		t.Fatal(err)
	}
	if Resolve(db, "pack-50gb") != nil {
		t.Fatal("下架档位不应可购")
	}
	if len(List(db)) != 2 {
		t.Fatal("列表应排除下架")
	}
	// DB 自定义档位优先于配置
	if err := db.SystemTrafficTier.Create(&model.SystemTrafficTier{
		Base: model.Base{Code: "custom-200gb"}, GB: 200, Price: decimal.NewFromInt(60), Status: model.TRAFFIC_TIER_STATUS_ON,
	}); err != nil {
		t.Fatal(err)
	}
	if tier := Resolve(db, "custom-200gb"); tier == nil || tier.GB != 200 {
		t.Fatalf("自定义档位应可解析: %+v", tier)
	}
	// 全删后回落配置默认
	if _, err := db.SystemTrafficTier.Where(db.SystemTrafficTier.Id.Gt(0)).Delete(); err != nil {
		t.Fatal(err)
	}
	if tier := Resolve(db, "pack-10gb"); tier == nil || tier.GB != 10 {
		t.Fatalf("DB空应回落配置默认: %+v", tier)
	}
}
