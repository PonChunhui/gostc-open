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

func setupVersionDB(t *testing.T) *query.Query {
	t.Helper()
	dir := t.TempDir()
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "t.db")), &gorm.Config{NamingStrategy: schema.NamingStrategy{SingularTable: true}})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.SystemClientVersion{}); err != nil {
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

// 回归：GrayPercent 带 default:100，GORM Create 省略零值；0% 灰度须真正落库为 0。
func TestCreateGrayPercentZeroPersists(t *testing.T) {
	db := setupVersionDB(t)
	err := Service.Create(VersionReq{Version: "1.0", Platform: "windows", DownloadURL: "http://x", GrayPercent: 0})
	if err != nil {
		t.Fatal(err)
	}
	v, err := db.SystemClientVersion.Where(db.SystemClientVersion.Version.Eq("1.0")).First()
	if err != nil {
		t.Fatal(err)
	}
	if v.GrayPercent != 0 {
		t.Fatalf("create gray 0: want 0, got %d", v.GrayPercent)
	}
}

// 回归：Update 设 0% 须落库（Save 同样吞零值）；设非零值正常。
func TestUpdateGrayPercentZeroPersists(t *testing.T) {
	db := setupVersionDB(t)
	if err := Service.Create(VersionReq{Version: "1.0", Platform: "windows", DownloadURL: "http://x", GrayPercent: 100}); err != nil {
		t.Fatal(err)
	}
	v, _ := db.SystemClientVersion.Where(db.SystemClientVersion.Version.Eq("1.0")).First()

	// 100 -> 0
	if err := Service.Update(VersionReq{Code: v.Code, Version: "1.0", Platform: "windows", DownloadURL: "http://x", GrayPercent: 0}); err != nil {
		t.Fatal(err)
	}
	v, _ = db.SystemClientVersion.Where(db.SystemClientVersion.Code.Eq(v.Code)).First()
	if v.GrayPercent != 0 {
		t.Fatalf("update gray 0: want 0, got %d", v.GrayPercent)
	}

	// 0 -> 50
	if err := Service.Update(VersionReq{Code: v.Code, Version: "1.0", Platform: "windows", DownloadURL: "http://x", GrayPercent: 50}); err != nil {
		t.Fatal(err)
	}
	v, _ = db.SystemClientVersion.Where(db.SystemClientVersion.Code.Eq(v.Code)).First()
	if v.GrayPercent != 50 {
		t.Fatalf("update gray 50: want 50, got %d", v.GrayPercent)
	}
}
