package node_rule

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
	"server/global"
	"server/model"
	"server/repository/query"
)

func setupRuleDB(t *testing.T) *query.Query {
	t.Helper()
	dir := t.TempDir()
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "t.db")), &gorm.Config{NamingStrategy: schema.NamingStrategy{SingularTable: true}})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(
		&model.GostNodeRule{}, &model.SystemUser{}, &model.SystemUserEmail{},
	); err != nil {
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

func mkRule(t *testing.T, db *query.Query, code, name, userCode string) *model.GostNodeRule {
	t.Helper()
	row := &model.GostNodeRule{
		Base:     model.Base{Code: code},
		Name:     name,
		Kind:     KindExclusiveUser,
		UserCode: userCode,
	}
	if err := db.GostNodeRule.Create(row); err != nil {
		t.Fatal(err)
	}
	Registry.SetRule(Build(row, "account-"+userCode))
	t.Cleanup(func() { Registry.DelRule(code) })
	return row
}

func TestExclusiveAllow(t *testing.T) {
	db := setupRuleDB(t)
	mkRule(t, db, "rule-ex-allow", "张三独享", "user-a")
	rule := Registry.GetRule("rule-ex-allow")
	if !rule.Allow(db, "user-a") {
		t.Fatal("目标用户应当通过独享规则")
	}
	if rule.Allow(db, "user-b") {
		t.Fatal("非目标用户不应通过独享规则")
	}
	if rule.Group() != KindExclusiveUser {
		t.Fatal("独享规则分组应为 exclusive_user")
	}
	if !strings.Contains(rule.Description(), "仅限用户") {
		t.Fatalf("描述应说明独享限制, got: %s", rule.Description())
	}
}

func TestExclusiveEmptyUserDenied(t *testing.T) {
	db := setupRuleDB(t)
	mkRule(t, db, "rule-ex-empty", "空用户独享", "")
	rule := Registry.GetRule("rule-ex-empty")
	if rule.Allow(db, "user-a") || rule.Allow(db, "") {
		t.Fatal("未指定独享用户时应对所有人拒绝")
	}
}

func TestVerifyAllExclusive(t *testing.T) {
	db := setupRuleDB(t)
	mkRule(t, db, "rule-ex-verify", "张三独享", "user-a")
	if err := VerifyAll(db, "user-a", []string{"rule-ex-verify"}); err != nil {
		t.Fatalf("目标用户创建应通过: %v", err)
	}
	err := VerifyAll(db, "user-b", []string{"rule-ex-verify"})
	if err == nil {
		t.Fatal("非目标用户创建应被拒绝")
	}
	if !strings.Contains(err.Error(), "规则不符合") || !strings.Contains(err.Error(), "仅限用户") {
		t.Fatalf("错误提示应说明规则不符合与独享限制, got: %v", err)
	}
}

func TestMultipleExclusiveOr(t *testing.T) {
	db := setupRuleDB(t)
	mkRule(t, db, "rule-ex-or-a", "用户A独享", "user-a")
	mkRule(t, db, "rule-ex-or-b", "用户B独享", "user-b")
	codes := []string{"rule-ex-or-a", "rule-ex-or-b"}
	if err := VerifyAll(db, "user-a", codes); err != nil {
		t.Fatalf("名单内用户A应通过(组内OR): %v", err)
	}
	if err := VerifyAll(db, "user-b", codes); err != nil {
		t.Fatalf("名单内用户B应通过(组内OR): %v", err)
	}
	if err := VerifyAll(db, "user-c", codes); err == nil {
		t.Fatal("名单外用户C应被拒绝")
	}
}

func TestExclusiveAndEmailGroups(t *testing.T) {
	db := setupRuleDB(t)
	mkRule(t, db, "rule-ex-and", "张三独享", "user-a")
	codes := []string{"rule-ex-and", "bind_email"}

	// 目标用户未绑定邮箱：跨组AND，邮箱组不通过
	if err := VerifyAll(db, "user-a", codes); err == nil {
		t.Fatal("目标用户未绑定邮箱时应被拒绝")
	}

	// 目标用户绑定邮箱后通过
	if err := db.SystemUserEmail.Create(&model.SystemUserEmail{
		Base: model.Base{Code: "email-a"}, UserCode: "user-a", Email: "a@example.com",
	}); err != nil {
		t.Fatal(err)
	}
	if err := VerifyAll(db, "user-a", codes); err != nil {
		t.Fatalf("目标用户绑定邮箱后应通过: %v", err)
	}

	// 其他用户即使绑定邮箱，独享组仍不通过
	if err := db.SystemUserEmail.Create(&model.SystemUserEmail{
		Base: model.Base{Code: "email-b"}, UserCode: "user-b", Email: "b@example.com",
	}); err != nil {
		t.Fatal(err)
	}
	if err := VerifyAll(db, "user-b", codes); err == nil {
		t.Fatal("非目标用户即使绑定邮箱也应被拒绝")
	}
}

func TestUnknownCodeFallback(t *testing.T) {
	db := setupRuleDB(t)
	if err := VerifyAll(db, "user-a", []string{"not-exist-rule-code"}); err != nil {
		t.Fatalf("未知规则code应回落为默认规则(恒通过): %v", err)
	}
}

func TestLoadAll(t *testing.T) {
	db := setupRuleDB(t)
	if err := db.SystemUser.Create(&model.SystemUser{
		Base: model.Base{Code: "user-load"}, Account: "zhangsan",
	}); err != nil {
		t.Fatal(err)
	}
	row := &model.GostNodeRule{
		Base: model.Base{Code: "rule-load"}, Name: "加载规则", Kind: KindExclusiveUser, UserCode: "user-load",
	}
	if err := db.GostNodeRule.Create(row); err != nil {
		t.Fatal(err)
	}
	// 目标用户不存在的规则：描述回落显示用户code
	orphan := &model.GostNodeRule{
		Base: model.Base{Code: "rule-load-orphan"}, Name: "孤儿规则", Kind: KindExclusiveUser, UserCode: "user-gone",
	}
	if err := db.GostNodeRule.Create(orphan); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		Registry.DelRule("rule-load")
		Registry.DelRule("rule-load-orphan")
	})

	LoadAll(db)

	rule := Registry.GetRule("rule-load")
	if rule.Name() != "加载规则" {
		t.Fatalf("加载后名称不符, got: %s", rule.Name())
	}
	if !strings.Contains(rule.Description(), "zhangsan") {
		t.Fatalf("描述应包含目标用户账号, got: %s", rule.Description())
	}
	if !rule.Allow(db, "user-load") || rule.Allow(db, "user-other") {
		t.Fatal("加载后的独享判定不正确")
	}

	orphanRule := Registry.GetRule("rule-load-orphan")
	if !strings.Contains(orphanRule.Description(), "user-gone") {
		t.Fatalf("目标用户不存在时描述应显示用户code, got: %s", orphanRule.Description())
	}
	if orphanRule.Allow(db, "user-load") {
		t.Fatal("孤儿规则不应对其他用户放行")
	}
}