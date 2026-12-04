package service

import (
	"path/filepath"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
	"server/model"
	"server/repository/query"
)

func setupNoticeDB(t *testing.T) *query.Query {
	t.Helper()
	dir := t.TempDir()
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "t.db")), &gorm.Config{NamingStrategy: schema.NamingStrategy{SingularTable: true}})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.SystemNotice{}); err != nil {
		t.Fatal(err)
	}
	q := query.Use(db)
	query.SetDefault(db)
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return q
}

// 回归：IndexValue(default:1000) 零值须落库。
func TestNoticeIndexZeroPersists(t *testing.T) {
	db := setupNoticeDB(t)
	if err := Service.Create(CreateReq{Title: "t", Content: "c", Hidden: 2, IndexValue: 0}); err != nil {
		t.Fatal(err)
	}
	n, err := db.SystemNotice.Where(db.SystemNotice.Title.Eq("t")).First()
	if err != nil {
		t.Fatal(err)
	}
	if n.IndexValue != 0 {
		t.Fatalf("create index 0: want 0, got %d", n.IndexValue)
	}
	if err := Service.Update(UpdateReq{Code: n.Code, Title: "t", Content: "c", Hidden: 2, IndexValue: 0}); err != nil {
		t.Fatal(err)
	}
	n, _ = db.SystemNotice.Where(db.SystemNotice.Code.Eq(n.Code)).First()
	if n.IndexValue != 0 {
		t.Fatalf("update index 0: want 0, got %d", n.IndexValue)
	}
}
