package task

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
	"server/global"
	"server/pkg/memory"
	"server/repository/query"
)

// openPhase1DB 打开临时 SQLite 并迁移给定模型，返回 gen query（task 包测试共用）。
func openPhase1DB(t *testing.T, models ...interface{}) *query.Query {
	t.Helper()
	dir := t.TempDir()
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "t.db")), &gorm.Config{NamingStrategy: schema.NamingStrategy{SingularTable: true}})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(models...); err != nil {
		t.Fatal(err)
	}
	q := query.Use(db)
	query.SetDefault(db)
	global.DB = testORM{db: db}
	global.Cache = memory.NewMemory(filepath.Join(dir, "cache.db"), time.Hour)
	global.Logger = zap.NewNop()
	t.Cleanup(func() {
		global.DB = nil
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return q
}

// testORM 以已打开的 gorm DB 实现 orm.Interface（供依赖 global.DB 的被测代码使用）。
type testORM struct{ db *gorm.DB }

func (t testORM) GetDB() *gorm.DB              { return t.db }
func (t testORM) AutoMigrate(tables ...any) error { return t.db.AutoMigrate(tables...) }
func (t testORM) Close()                       {}
