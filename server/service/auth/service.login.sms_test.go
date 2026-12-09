package service

import (
	"strings"
	"testing"
	"time"

	"server/global"
	"server/model"
	"server/pkg/jwt"
	"server/repository/cache"
)

// setupSmsLogin 初始化JWT与有效期（短信登录成功路径需要签发Token）。
func setupSmsLogin(t *testing.T) {
	t.Helper()
	global.Jwt = jwt.NewTool("test-key")
	global.Config.AuthExp = time.Hour
}

// TestLoginSms 手机号+短信验证码免密登录各分支。
func TestLoginSms(t *testing.T) {
	db := setupRegisterDB(t)
	setupSmsLogin(t)
	svc := &service{}
	cache.SetSystemConfigBase(model.SystemConfigBase{LoginSmsVerify: "1"})
	cache.SetSystemConfigSms(model.SystemConfigSms{Enable: "1", Token: "tk"})

	if err := db.SystemUser.Create(&model.SystemUser{Base: model.Base{Code: "u1"}, Account: "u1"}); err != nil {
		t.Fatal(err)
	}
	if err := db.SystemUserPhone.Create(&model.SystemUserPhone{Phone: "13800000001", UserCode: "u1"}); err != nil {
		t.Fatal(err)
	}

	t.Run("未启用短信登录应报错", func(t *testing.T) {
		cache.SetSystemConfigBase(model.SystemConfigBase{LoginSmsVerify: "2"})
		_, err := svc.LoginSms("127.0.0.1", LoginSmsReq{Phone: "13800000001", Key: "lk", Code: "123456"})
		if err == nil || err.Error() != "管理员未启用短信登录" {
			t.Fatalf("应提示管理员未启用短信登录, 实得 %v", err)
		}
		cache.SetSystemConfigBase(model.SystemConfigBase{LoginSmsVerify: "1"})
	})
	t.Run("未启用短信服务应报错", func(t *testing.T) {
		cache.SetSystemConfigSms(model.SystemConfigSms{Enable: "2"})
		_, err := svc.LoginSms("127.0.0.1", LoginSmsReq{Phone: "13800000001", Key: "lk", Code: "123456"})
		if err == nil || err.Error() != "管理员未启用短信服务" {
			t.Fatalf("应提示管理员未启用短信服务, 实得 %v", err)
		}
		cache.SetSystemConfigSms(model.SystemConfigSms{Enable: "1", Token: "tk"})
	})
	t.Run("手机号未绑定应报错", func(t *testing.T) {
		_, err := svc.LoginSms("127.0.0.1", LoginSmsReq{Phone: "13800000099", Key: "lk", Code: "123456"})
		if err == nil || err.Error() != "该手机号未绑定账号" {
			t.Fatalf("应提示该手机号未绑定账号, 实得 %v", err)
		}
	})
	t.Run("验证码错误应报错并计入失败次数", func(t *testing.T) {
		cache.SetLoginSmsCode("lk"+"13800000001", "123456", time.Minute*5)
		_, err := svc.LoginSms("127.0.0.1", LoginSmsReq{Phone: "13800000001", Key: "lk", Code: "000000"})
		if err == nil || err.Error() != "验证码错误" {
			t.Fatalf("应提示验证码错误, 实得 %v", err)
		}
	})
	t.Run("正确验证码登录成功_Otp2_码被消费", func(t *testing.T) {
		cache.SetLoginSmsCode("lk"+"13800000001", "123456", time.Minute*5)
		result, err := svc.LoginSms("127.0.0.1", LoginSmsReq{Phone: "13800000001", Key: "lk", Code: "123456"})
		if err != nil {
			t.Fatal(err)
		}
		if result.Otp != 2 || result.Token == "" {
			t.Fatalf("应返回Otp=2与Token, 实得 %+v", result)
		}
		if _, err := global.Jwt.ValidToken(result.Token); err != nil {
			t.Fatalf("Token应有效: %v", err)
		}
		// 码已消费，重复使用应失败
		if _, err := svc.LoginSms("127.0.0.1", LoginSmsReq{Phone: "13800000001", Key: "lk", Code: "123456"}); err == nil {
			t.Fatal("已消费验证码不应能再次登录")
		}
	})
	t.Run("开启TOTP的账号返回Otp1_可续验", func(t *testing.T) {
		if err := db.SystemUser.Create(&model.SystemUser{Base: model.Base{Code: "u2"}, Account: "u2", OtpKey: "JBSWY3DPEHPK3PXP"}); err != nil {
			t.Fatal(err)
		}
		if err := db.SystemUserPhone.Create(&model.SystemUserPhone{Phone: "13800000002", UserCode: "u2"}); err != nil {
			t.Fatal(err)
		}
		cache.SetLoginSmsCode("lk2"+"13800000002", "123456", time.Minute*5)
		result, err := svc.LoginSms("127.0.0.1", LoginSmsReq{Phone: "13800000002", Key: "lk2", Code: "123456"})
		if err != nil {
			t.Fatal(err)
		}
		if result.Otp != 1 || result.Token == "" {
			t.Fatalf("TOTP账号应返回Otp=1与续验Key, 实得 %+v", result)
		}
		if cache.GetLoginOtp(result.Token, false) != "u2" {
			t.Fatal("续验Key应指向该用户")
		}
	})
	t.Run("封禁账号应报错", func(t *testing.T) {
		if err := db.SystemUser.Create(&model.SystemUser{Base: model.Base{Code: "u3"}, Account: "u3", Status: model.STATUS_BANNED, BanReason: "违规"}); err != nil {
			t.Fatal(err)
		}
		if err := db.SystemUserPhone.Create(&model.SystemUserPhone{Phone: "13800000003", UserCode: "u3"}); err != nil {
			t.Fatal(err)
		}
		cache.SetLoginSmsCode("lk3"+"13800000003", "123456", time.Minute*5)
		_, err := svc.LoginSms("127.0.0.1", LoginSmsReq{Phone: "13800000003", Key: "lk3", Code: "123456"})
		if err == nil || err.Error() != "账号已被封禁：违规" {
			t.Fatalf("应提示账号已被封禁, 实得 %v", err)
		}
	})
	t.Run("连续错码锁定后应报错", func(t *testing.T) {
		if err := db.SystemUser.Create(&model.SystemUser{Base: model.Base{Code: "u4"}, Account: "u4"}); err != nil {
			t.Fatal(err)
		}
		if err := db.SystemUserPhone.Create(&model.SystemUserPhone{Phone: "13800000004", UserCode: "u4"}); err != nil {
			t.Fatal(err)
		}
		cache.SetLoginSmsCode("lk4"+"13800000004", "123456", time.Minute*5)
		for i := 0; i < cache.MaxLoginFails; i++ {
			if _, err := svc.LoginSms("127.0.0.1", LoginSmsReq{Phone: "13800000004", Key: "lk4", Code: "000000"}); err == nil {
				t.Fatal("错码应报错")
			}
		}
		cache.SetLoginSmsCode("lk4"+"13800000004", "123456", time.Minute*5)
		_, err := svc.LoginSms("127.0.0.1", LoginSmsReq{Phone: "13800000004", Key: "lk4", Code: "123456"})
		if err == nil || err.Error() != "账号已锁定，请15分钟后再试" {
			t.Fatalf("应提示账号已锁定, 实得 %v", err)
		}
	})
}

// TestGenLoginSmsCodeGuards 短信登录发码端点失败路径（成功路径依赖真实短信网关，不做单测）。
func TestGenLoginSmsCodeGuards(t *testing.T) {
	db := setupRegisterDB(t)
	svc := &service{}
	cache.SetSystemConfigBase(model.SystemConfigBase{LoginSmsVerify: "1"})
	cache.SetSystemConfigSms(model.SystemConfigSms{Enable: "1", Token: "tk"})

	t.Run("未启用短信登录应报错", func(t *testing.T) {
		cache.SetSystemConfigBase(model.SystemConfigBase{LoginSmsVerify: "2"})
		_, err := svc.GenLoginSmsCode(GenLoginSmsCodeReq{Target: "13800000001", CaptchaKey: "ck", CaptchaValue: "1234"})
		if err == nil || err.Error() != "管理员未启用短信登录" {
			t.Fatalf("应提示管理员未启用短信登录, 实得 %v", err)
		}
		cache.SetSystemConfigBase(model.SystemConfigBase{LoginSmsVerify: "1"})
	})
	t.Run("短信服务未启用应报错", func(t *testing.T) {
		cache.SetSystemConfigSms(model.SystemConfigSms{Enable: "2"})
		_, err := svc.GenLoginSmsCode(GenLoginSmsCodeReq{Target: "13800000001", CaptchaKey: "ck", CaptchaValue: "1234"})
		if err == nil || err.Error() != "管理员未启用短信服务" {
			t.Fatalf("应提示管理员未启用短信服务, 实得 %v", err)
		}
		cache.SetSystemConfigSms(model.SystemConfigSms{Enable: "1", Token: "tk"})
	})
	t.Run("手机号格式错误应报错", func(t *testing.T) {
		_, err := svc.GenLoginSmsCode(GenLoginSmsCodeReq{Target: "123", CaptchaKey: "ck", CaptchaValue: "1234"})
		if err == nil || err.Error() != "手机号格式错误" {
			t.Fatalf("应提示手机号格式错误, 实得 %v", err)
		}
	})
	t.Run("图形验证码错误应报错", func(t *testing.T) {
		_, err := svc.GenLoginSmsCode(GenLoginSmsCodeReq{Target: "13800000001", CaptchaKey: "none", CaptchaValue: "1234"})
		if err == nil || err.Error() != "验证码错误" {
			t.Fatalf("应提示验证码错误, 实得 %v", err)
		}
	})
	t.Run("手机号未绑定应报错", func(t *testing.T) {
		cache.SetCaptcha("ck", "1234", time.Minute*5)
		_, err := svc.GenLoginSmsCode(GenLoginSmsCodeReq{Target: "13800000001", CaptchaKey: "ck", CaptchaValue: "1234"})
		if err == nil || err.Error() != "该手机号未绑定账号" {
			t.Fatalf("应提示该手机号未绑定账号, 实得 %v", err)
		}
	})
	t.Run("六十秒冷却内应报错", func(t *testing.T) {
		if err := db.SystemUser.Create(&model.SystemUser{Base: model.Base{Code: "u1"}, Account: "u1"}); err != nil {
			t.Fatal(err)
		}
		if err := db.SystemUserPhone.Create(&model.SystemUserPhone{Phone: "13800000001", UserCode: "u1"}); err != nil {
			t.Fatal(err)
		}
		cache.SetCaptcha("ck2", "1234", time.Minute*5)
		cache.SetLoginSmsLastTime("13800000001")
		_, err := svc.GenLoginSmsCode(GenLoginSmsCodeReq{Target: "13800000001", CaptchaKey: "ck2", CaptchaValue: "1234"})
		if err == nil || !strings.Contains(err.Error(), "请等待") {
			t.Fatalf("冷却期内应提示请等待, 实得 %v", err)
		}
	})
}
