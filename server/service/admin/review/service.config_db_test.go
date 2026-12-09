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

func setupReviewDB(t *testing.T) *query.Query {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "t.db")), &gorm.Config{NamingStrategy: schema.NamingStrategy{SingularTable: true}})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.SystemReviewConfig{}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	query.SetDefault(db)
	return query.Use(db)
}

// TestUpdateConfigPersistsZeroValues 回归：enable=0 / is_default=0 / 空 description 必须落库。
// gorm-gen 的 Save 实为 upsert，会省略「零值且带 default 标签」的列，曾导致停用配置不生效。
func TestUpdateConfigPersistsZeroValues(t *testing.T) {
	db := setupReviewDB(t)
	cfg := &model.SystemReviewConfig{
		Base: model.Base{Code: "c1"}, Name: "n", Keywords: "kw",
		Action: model.REVIEW_ACTION_BAN, Enable: 1, IsDefault: 1, Description: "d",
	}
	if err := db.SystemReviewConfig.Create(cfg); err != nil {
		t.Fatal(err)
	}

	err := Service.UpdateConfig(ConfigReq{
		Code: "c1", Name: "n2", Keywords: "kw2",
		Action: model.REVIEW_ACTION_RECORD, Enable: 0, IsDefault: 0, Description: "",
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}

	got, err := db.SystemReviewConfig.Where(db.SystemReviewConfig.Code.Eq("c1")).First()
	if err != nil {
		t.Fatal(err)
	}
	if got.Enable != 0 {
		t.Fatalf("enable 应落库为 0，实际 %d", got.Enable)
	}
	if got.IsDefault != 0 {
		t.Fatalf("isDefault 应落库为 0，实际 %d", got.IsDefault)
	}
	if got.Description != "" {
		t.Fatalf("description 应清空，实际 %q", got.Description)
	}
	if got.Action != model.REVIEW_ACTION_RECORD {
		t.Fatalf("action 应为 1，实际 %d", got.Action)
	}
	if got.Name != "n2" || got.Keywords != "kw2" {
		t.Fatalf("name/keywords 未更新：%q %q", got.Name, got.Keywords)
	}
}

// TestCreateConfigDisabled 回归：创建停用配置（enable=0）不得被 default 标签覆写为启用。
func TestCreateConfigDisabled(t *testing.T) {
	db := setupReviewDB(t)
	code, err := Service.CreateConfig(ConfigReq{
		Name: "n", Keywords: "kw", Action: model.REVIEW_ACTION_RECORD, Enable: 0,
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	got, err := db.SystemReviewConfig.Where(db.SystemReviewConfig.Code.Eq(code)).First()
	if err != nil {
		t.Fatal(err)
	}
	if got.Enable != 0 {
		t.Fatalf("创建的停用配置 enable 应为 0，实际 %d", got.Enable)
	}
}
