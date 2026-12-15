package service

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
	"server/global"
	"server/model"
	"server/pkg/memory"
	"server/repository/cache"
	"server/repository/query"
)

// setupRegisterDB 临时 SQLite + 迁移用户/邮箱绑定/组/配置，设置 query 默认库与缓存（注册邮箱验证测试共用）。
func setupRegisterDB(t *testing.T) *query.Query {
	t.Helper()
	dir := t.TempDir()
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "t.db")), &gorm.Config{NamingStrategy: schema.NamingStrategy{SingularTable: true}})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.SystemUser{}, &model.SystemUserEmail{}, &model.SystemUserPhone{}, &model.SystemUserGroup{}, &model.SystemConfig{}); err != nil {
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

// TestRegisterWithoutEmailVerify 关闭注册邮箱验证时：邮箱仍必填并登记绑定，图形验证码必填。
func TestRegisterWithoutEmailVerify(t *testing.T) {
	db := setupRegisterDB(t)
	svc := &service{}
	cache.SetSystemConfigBase(model.SystemConfigBase{Register: "1", RegisterEmailVerify: "2"})

	t.Run("缺少邮箱应报错", func(t *testing.T) {
		cache.SetCaptcha("ck0", "1234", time.Minute*5)
		err := svc.Register("127.0.0.1", RegisterReq{Account: "u1", Password: "p1", CaptchaKey: "ck0", CaptchaValue: "1234"})
		if err == nil || err.Error() != "请输入邮箱" {
			t.Fatalf("应提示请输入邮箱, 实得 %v", err)
		}
	})
	t.Run("邮箱格式错误应报错", func(t *testing.T) {
		cache.SetCaptcha("ck1", "1234", time.Minute*5)
		err := svc.Register("127.0.0.1", RegisterReq{Account: "u1", Password: "p1", Email: "not-an-email", CaptchaKey: "ck1", CaptchaValue: "1234"})
		if err == nil || err.Error() != "邮箱格式错误" {
			t.Fatalf("应提示邮箱格式错误, 实得 %v", err)
		}
	})
	t.Run("缺少图形验证码应报错", func(t *testing.T) {
		if err := svc.Register("127.0.0.1", RegisterReq{Account: "u1", Password: "p1", Email: "u1@example.com"}); err == nil {
			t.Fatal("缺少图形验证码应报错")
		}
	})
	t.Run("图形验证码错误应报错", func(t *testing.T) {
		cache.SetCaptcha("ck", "1234", time.Minute*5)
		if err := svc.Register("127.0.0.1", RegisterReq{Account: "u1", Password: "p1", Email: "u1@example.com", CaptchaKey: "ck", CaptchaValue: "9999"}); err == nil {
			t.Fatal("图形验证码错误应报错")
		}
	})
	t.Run("图形验证码正确注册成功且绑定邮箱", func(t *testing.T) {
		cache.SetCaptcha("ck2", "1234", time.Minute*5)
		if err := svc.Register("127.0.0.1", RegisterReq{Account: "u1", Password: "p1", Email: "u1@example.com", CaptchaKey: "ck2", CaptchaValue: "1234"}); err != nil {
			t.Fatal(err)
		}
		user, err := db.SystemUser.Where(db.SystemUser.Account.Eq("u1")).First()
		if err != nil {
			t.Fatal("应创建用户")
		}
		bind, err := db.SystemUserEmail.Where(db.SystemUserEmail.Email.Eq("u1@example.com")).First()
		if err != nil {
			t.Fatal("应生成邮箱绑定")
		}
		if bind.UserCode != user.Code {
			t.Fatalf("绑定应指向新用户: %s != %s", bind.UserCode, user.Code)
		}
	})
}

// TestRegisterWithEmailVerify 开启注册邮箱验证时：必须邮箱验证码，注册成功同事务绑定邮箱。
func TestRegisterWithEmailVerify(t *testing.T) {
	db := setupRegisterDB(t)
	svc := &service{}
	cache.SetSystemConfigBase(model.SystemConfigBase{Register: "1", RegisterEmailVerify: "1"})

	t.Run("未提供邮箱应报错", func(t *testing.T) {
		err := svc.Register("127.0.0.1", RegisterReq{Account: "u1", Password: "p1"})
		if err == nil || err.Error() != "请输入邮箱" {
			t.Fatalf("应提示请输入邮箱, 实得 %v", err)
		}
	})
	t.Run("缺少邮箱应报错", func(t *testing.T) {
		err := svc.Register("127.0.0.1", RegisterReq{Account: "u1", Password: "p1", EmailKey: "ek"})
		if err == nil || err.Error() != "请输入邮箱" {
			t.Fatalf("应提示请输入邮箱, 实得 %v", err)
		}
	})
	t.Run("邮箱格式错误应报错", func(t *testing.T) {
		err := svc.Register("127.0.0.1", RegisterReq{Account: "u1", Password: "p1", Email: "not-an-email", EmailKey: "ek", EmailCode: "123456"})
		if err == nil || err.Error() != "邮箱格式错误" {
			t.Fatalf("应提示邮箱格式错误, 实得 %v", err)
		}
	})
	t.Run("缺少邮箱验证码Key应报错", func(t *testing.T) {
		err := svc.Register("127.0.0.1", RegisterReq{Account: "u1", Password: "p1", Email: "a@b.com"})
		if err == nil || err.Error() != "请先发送邮箱验证码" {
			t.Fatalf("应提示请先发送邮箱验证码, 实得 %v", err)
		}
	})
	t.Run("缺少邮箱验证码应报错", func(t *testing.T) {
		err := svc.Register("127.0.0.1", RegisterReq{Account: "u1", Password: "p1", Email: "a@b.com", EmailKey: "ek"})
		if err == nil || err.Error() != "请输入邮箱验证码" {
			t.Fatalf("应提示请输入邮箱验证码, 实得 %v", err)
		}
	})
	t.Run("邮箱验证码错误应报错", func(t *testing.T) {
		cache.SetRegisterEmailCode("ek"+"a@b.com", "123456", time.Minute*5)
		err := svc.Register("127.0.0.1", RegisterReq{Account: "u1", Password: "p1", Email: "a@b.com", EmailKey: "ek", EmailCode: "000000"})
		if err == nil || err.Error() != "验证码错误" {
			t.Fatalf("应提示验证码错误, 实得 %v", err)
		}
	})
	t.Run("正确验证码注册成功且绑定邮箱_无需图形码", func(t *testing.T) {
		cache.SetRegisterEmailCode("ek"+"a@b.com", "123456", time.Minute*5)
		if err := svc.Register("127.0.0.1", RegisterReq{Account: "u1", Password: "p1", Email: "a@b.com", EmailKey: "ek", EmailCode: "123456"}); err != nil {
			t.Fatal(err)
		}
		user, err := db.SystemUser.Where(db.SystemUser.Account.Eq("u1")).First()
		if err != nil {
			t.Fatal("应创建用户")
		}
		bind, err := db.SystemUserEmail.Where(db.SystemUserEmail.Email.Eq("a@b.com")).First()
		if err != nil {
			t.Fatal("应生成邮箱绑定")
		}
		if bind.UserCode != user.Code {
			t.Fatalf("绑定应指向新用户: %s != %s", bind.UserCode, user.Code)
		}
	})
	t.Run("验证码已消费不能再次注册", func(t *testing.T) {
		if err := svc.Register("127.0.0.1", RegisterReq{Account: "u2", Password: "p1", Email: "a@b.com", EmailKey: "ek", EmailCode: "123456"}); err == nil {
			t.Fatal("已消费验证码不应能再次注册")
		}
	})
	t.Run("邮箱已被绑定应报错", func(t *testing.T) {
		cache.SetRegisterEmailCode("ek2"+"a@b.com", "123456", time.Minute*5)
		err := svc.Register("127.0.0.1", RegisterReq{Account: "u3", Password: "p1", Email: "a@b.com", EmailKey: "ek2", EmailCode: "123456"})
		if err == nil || err.Error() != "该邮箱已被其他账号绑定" {
			t.Fatalf("应提示邮箱已被绑定, 实得 %v", err)
		}
	})
	t.Run("账号重复应报错", func(t *testing.T) {
		cache.SetRegisterEmailCode("ek3"+"c@d.com", "123456", time.Minute*5)
		err := svc.Register("127.0.0.1", RegisterReq{Account: "u1", Password: "p1", Email: "c@d.com", EmailKey: "ek3", EmailCode: "123456"})
		if err == nil || err.Error() != "该账号已被注册" {
			t.Fatalf("应提示账号已被注册, 实得 %v", err)
		}
	})
}

// TestGenRegisterEmailCodeGuards 发码端点失败路径（成功路径依赖真实 SMTP，不做单测）。
func TestGenRegisterEmailCodeGuards(t *testing.T) {
	db := setupRegisterDB(t)
	svc := &service{}

	t.Run("未开放注册应报错", func(t *testing.T) {
		cache.SetSystemConfigBase(model.SystemConfigBase{Register: "2"})
		cache.SetSystemConfigEmail(model.SystemConfigEmail{Enable: "1"})
		if _, err := svc.GenRegisterEmailCode(GenRegisterEmailCodeReq{Target: "a@b.com", CaptchaKey: "ck", CaptchaValue: "1234"}); err == nil {
			t.Fatal("未开放注册应报错")
		}
	})
	t.Run("邮件服务未启用应报错", func(t *testing.T) {
		cache.SetSystemConfigBase(model.SystemConfigBase{Register: "1"})
		cache.SetSystemConfigEmail(model.SystemConfigEmail{Enable: "2"})
		err := GenRegisterEmailCodeReq{Target: "a@b.com", CaptchaKey: "ck", CaptchaValue: "1234"}
		if _, e := svc.GenRegisterEmailCode(err); e == nil || e.Error() != "管理员未启用邮件服务" {
			t.Fatalf("应提示管理员未启用邮件服务, 实得 %v", e)
		}
	})
	t.Run("图形验证码错误应报错", func(t *testing.T) {
		cache.SetSystemConfigEmail(model.SystemConfigEmail{Enable: "1"})
		_, err := svc.GenRegisterEmailCode(GenRegisterEmailCodeReq{Target: "a@b.com", CaptchaKey: "none", CaptchaValue: "1234"})
		if err == nil || err.Error() != "验证码错误" {
			t.Fatalf("应提示验证码错误, 实得 %v", err)
		}
	})
	t.Run("六十秒冷却内应报错", func(t *testing.T) {
		cache.SetCaptcha("ck", "1234", time.Minute*5)
		cache.SetRegisterEmailLastTime("a@b.com")
		_, err := svc.GenRegisterEmailCode(GenRegisterEmailCodeReq{Target: "a@b.com", CaptchaKey: "ck", CaptchaValue: "1234"})
		if err == nil || !strings.Contains(err.Error(), "请等待") {
			t.Fatalf("冷却期内应提示请等待, 实得 %v", err)
		}
	})
	t.Run("邮箱已被绑定应报错", func(t *testing.T) {
		if err := db.SystemUser.Create(&model.SystemUser{Base: model.Base{Code: "u1"}, Account: "u1"}); err != nil {
			t.Fatal(err)
		}
		if err := db.SystemUserEmail.Create(&model.SystemUserEmail{Email: "bound@x.com", UserCode: "u1"}); err != nil {
			t.Fatal(err)
		}
		cache.SetCaptcha("ck2", "1234", time.Minute*5)
		_, err := svc.GenRegisterEmailCode(GenRegisterEmailCodeReq{Target: "bound@x.com", CaptchaKey: "ck2", CaptchaValue: "1234"})
		if err == nil || err.Error() != "该邮箱已被其他账号绑定" {
			t.Fatalf("应提示邮箱已被绑定, 实得 %v", err)
		}
	})
}
