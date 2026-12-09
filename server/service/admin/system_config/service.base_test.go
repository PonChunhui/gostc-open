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
	"server/repository/cache"
	"server/repository/query"
)

// setupConfigDB 临时 SQLite + 迁移系统配置表，设置 query 默认库与缓存（基础配置测试共用）。
func setupConfigDB(t *testing.T) *query.Query {
	t.Helper()
	dir := t.TempDir()
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "t.db")), &gorm.Config{NamingStrategy: schema.NamingStrategy{SingularTable: true}})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.SystemConfig{}); err != nil {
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

// TestBaseRegisterEmailVerifyGuard 开启注册邮箱验证必须先启用邮件服务；保存后缓存与数据库一致。
func TestBaseRegisterEmailVerifyGuard(t *testing.T) {
	db := setupConfigDB(t)
	svc := &service{}
	base := BaseReq{
		Title:               "GOSTC",
		Favicon:             "favicon.ico",
		BaseUrl:             "http://127.0.0.1:8080",
		Register:            "1",
		CheckIn:             "2",
		RegisterEmailVerify: "1",
	}

	t.Run("邮件服务未启用不能开启注册邮箱验证", func(t *testing.T) {
		cache.SetSystemConfigEmail(model.SystemConfigEmail{Enable: "2"})
		err := svc.Base(base)
		if err == nil || err.Error() != "请先在邮件配置中启用邮件服务" {
			t.Fatalf("应提示先启用邮件服务, 实得 %v", err)
		}
	})
	t.Run("邮件服务已启用可开启并持久化", func(t *testing.T) {
		cache.SetSystemConfigEmail(model.SystemConfigEmail{Enable: "1"})
		if err := svc.Base(base); err != nil {
			t.Fatal(err)
		}
		var cfg model.SystemConfigBase
		cache.GetSystemConfigBase(&cfg)
		if cfg.RegisterEmailVerify != "1" {
			t.Fatalf("缓存应为开启, 实得 %s", cfg.RegisterEmailVerify)
		}
		row, err := db.SystemConfig.Where(
			db.SystemConfig.Kind.Eq(model.SYSTEM_CONFIG_KIND_BASE),
			db.SystemConfig.Key.Eq("registerEmailVerify"),
		).First()
		if err != nil || row.Value != "1" {
			t.Fatalf("数据库应持久化 registerEmailVerify=1, 实得 %v err=%v", row, err)
		}
	})
	t.Run("空值归一为关闭", func(t *testing.T) {
		req := base
		req.RegisterEmailVerify = ""
		if err := svc.Base(req); err != nil {
			t.Fatal(err)
		}
		var cfg model.SystemConfigBase
		cache.GetSystemConfigBase(&cfg)
		if cfg.RegisterEmailVerify != "2" {
			t.Fatalf("空值应归一为关闭, 实得 %s", cfg.RegisterEmailVerify)
		}
	})
}

// TestBaseSmsVerifyGuards 开启注册短信验证/短信登录必须先启用短信服务；保存后缓存与数据库一致。
func TestBaseSmsVerifyGuards(t *testing.T) {
	db := setupConfigDB(t)
	svc := &service{}
	base := BaseReq{
		Title:    "GOSTC",
		Favicon:  "favicon.ico",
		BaseUrl:  "http://127.0.0.1:8080",
		Register: "1",
		CheckIn:  "2",
	}

	t.Run("短信服务未启用不能开启注册短信验证", func(t *testing.T) {
		cache.SetSystemConfigSms(model.SystemConfigSms{Enable: "2"})
		req := base
		req.RegisterSmsVerify = "1"
		err := svc.Base(req)
		if err == nil || err.Error() != "请先在短信配置中启用短信服务" {
			t.Fatalf("应提示先启用短信服务, 实得 %v", err)
		}
	})
	t.Run("短信服务未启用不能开启短信登录", func(t *testing.T) {
		req := base
		req.LoginSmsVerify = "1"
		err := svc.Base(req)
		if err == nil || err.Error() != "请先在短信配置中启用短信服务" {
			t.Fatalf("应提示先启用短信服务, 实得 %v", err)
		}
	})
	t.Run("短信服务已启用可开启并持久化", func(t *testing.T) {
		cache.SetSystemConfigSms(model.SystemConfigSms{Enable: "1", Token: "tk"})
		req := base
		req.RegisterSmsVerify = "1"
		req.LoginSmsVerify = "1"
		if err := svc.Base(req); err != nil {
			t.Fatal(err)
		}
		var cfg model.SystemConfigBase
		cache.GetSystemConfigBase(&cfg)
		if cfg.RegisterSmsVerify != "1" || cfg.LoginSmsVerify != "1" {
			t.Fatalf("缓存应为开启, 实得 %+v", cfg)
		}
		for _, key := range []string{"registerSmsVerify", "loginSmsVerify"} {
			row, err := db.SystemConfig.Where(
				db.SystemConfig.Kind.Eq(model.SYSTEM_CONFIG_KIND_BASE),
				db.SystemConfig.Key.Eq(key),
			).First()
			if err != nil || row.Value != "1" {
				t.Fatalf("数据库应持久化 %s=1, 实得 %v err=%v", key, row, err)
			}
		}
	})
	t.Run("空值归一为关闭", func(t *testing.T) {
		req := base
		req.RegisterSmsVerify = ""
		req.LoginSmsVerify = ""
		if err := svc.Base(req); err != nil {
			t.Fatal(err)
		}
		var cfg model.SystemConfigBase
		cache.GetSystemConfigBase(&cfg)
		if cfg.RegisterSmsVerify != "2" || cfg.LoginSmsVerify != "2" {
			t.Fatalf("空值应归一为关闭, 实得 %+v", cfg)
		}
	})
}

// TestSmsConfig 短信配置保存守卫与持久化；测试发送的失败路径（成功路径依赖真实短信网关）。
func TestSmsConfig(t *testing.T) {
	db := setupConfigDB(t)
	svc := &service{}

	t.Run("启用必须填写Token", func(t *testing.T) {
		err := svc.Sms(SmsReq{Enable: "1", Token: ""})
		if err == nil || err.Error() != "请填写短信推送Token" {
			t.Fatalf("应提示请填写短信推送Token, 实得 %v", err)
		}
	})
	t.Run("保存并持久化", func(t *testing.T) {
		if err := svc.Sms(SmsReq{Enable: "1", Token: "tk"}); err != nil {
			t.Fatal(err)
		}
		var cfg model.SystemConfigSms
		cache.GetSystemConfigSms(&cfg)
		if cfg.Enable != "1" || cfg.Token != "tk" {
			t.Fatalf("缓存应为启用+Token, 实得 %+v", cfg)
		}
		row, err := db.SystemConfig.Where(
			db.SystemConfig.Kind.Eq(model.SYSTEM_CONFIG_KIND_SMS),
			db.SystemConfig.Key.Eq("token"),
		).First()
		if err != nil || row.Value != "tk" {
			t.Fatalf("数据库应持久化 token=tk, 实得 %v err=%v", row, err)
		}
	})
	t.Run("测试发送_未启用应报错", func(t *testing.T) {
		cache.SetSystemConfigSms(model.SystemConfigSms{Enable: "2"})
		err := svc.SmsVerify(SmsVerifyReq{Phone: "13800000001"})
		if err == nil || err.Error() != "未启用服务" {
			t.Fatalf("应提示未启用服务, 实得 %v", err)
		}
	})
	t.Run("测试发送_手机号格式错误应报错", func(t *testing.T) {
		cache.SetSystemConfigSms(model.SystemConfigSms{Enable: "1", Token: "tk"})
		err := svc.SmsVerify(SmsVerifyReq{Phone: "123"})
		if err == nil || err.Error() != "手机号格式错误" {
			t.Fatalf("应提示手机号格式错误, 实得 %v", err)
		}
	})
}
