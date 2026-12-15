package service

import (
	"strings"
	"testing"
	"time"

	"server/model"
	"server/repository/cache"
)

// TestRegisterWithSmsVerify 仅开启注册短信验证：邮箱仍必填并绑定，必须短信验证码。
func TestRegisterWithSmsVerify(t *testing.T) {
	db := setupRegisterDB(t)
	svc := &service{}
	cache.SetSystemConfigBase(model.SystemConfigBase{Register: "1", RegisterEmailVerify: "2", RegisterSmsVerify: "1"})

	t.Run("缺少邮箱应报错", func(t *testing.T) {
		err := svc.Register("127.0.0.1", RegisterReq{Account: "u1", Password: "p1", Phone: "13800000001", PhoneKey: "sk", PhoneCode: "123456"})
		if err == nil || err.Error() != "请输入邮箱" {
			t.Fatalf("应提示请输入邮箱, 实得 %v", err)
		}
	})
	t.Run("未提供任何短信凭证应报错", func(t *testing.T) {
		err := svc.Register("127.0.0.1", RegisterReq{Account: "u1", Password: "p1", Email: "s1@example.com"})
		if err == nil || err.Error() != "请先发送短信验证码" {
			t.Fatalf("应提示请先发送短信验证码, 实得 %v", err)
		}
	})
	t.Run("缺少手机号应报错", func(t *testing.T) {
		err := svc.Register("127.0.0.1", RegisterReq{Account: "u1", Password: "p1", Email: "s1@example.com", PhoneKey: "sk"})
		if err == nil || err.Error() != "请输入手机号" {
			t.Fatalf("应提示请输入手机号, 实得 %v", err)
		}
	})
	t.Run("缺少短信验证码Key应报错", func(t *testing.T) {
		err := svc.Register("127.0.0.1", RegisterReq{Account: "u1", Password: "p1", Email: "s1@example.com", Phone: "13800000001"})
		if err == nil || err.Error() != "请先发送短信验证码" {
			t.Fatalf("应提示请先发送短信验证码, 实得 %v", err)
		}
	})
	t.Run("缺少短信验证码应报错", func(t *testing.T) {
		err := svc.Register("127.0.0.1", RegisterReq{Account: "u1", Password: "p1", Email: "s1@example.com", Phone: "13800000001", PhoneKey: "sk"})
		if err == nil || err.Error() != "请输入短信验证码" {
			t.Fatalf("应提示请输入短信验证码, 实得 %v", err)
		}
	})
	t.Run("手机号格式错误应报错", func(t *testing.T) {
		err := svc.Register("127.0.0.1", RegisterReq{Account: "u1", Password: "p1", Email: "s1@example.com", Phone: "123", PhoneKey: "sk", PhoneCode: "123456"})
		if err == nil || err.Error() != "手机号格式错误" {
			t.Fatalf("应提示手机号格式错误, 实得 %v", err)
		}
	})
	t.Run("短信验证码错误应报错", func(t *testing.T) {
		cache.SetRegisterSmsCode("sk"+"13800000001", "123456", time.Minute*5)
		err := svc.Register("127.0.0.1", RegisterReq{Account: "u1", Password: "p1", Email: "s1@example.com", Phone: "13800000001", PhoneKey: "sk", PhoneCode: "000000"})
		if err == nil || err.Error() != "验证码错误" {
			t.Fatalf("应提示验证码错误, 实得 %v", err)
		}
	})
	t.Run("正确验证码注册成功且绑定手机号与邮箱_无需图形码", func(t *testing.T) {
		cache.SetRegisterSmsCode("sk"+"13800000001", "123456", time.Minute*5)
		if err := svc.Register("127.0.0.1", RegisterReq{Account: "u1", Password: "p1", Email: "s1@example.com", Phone: "13800000001", PhoneKey: "sk", PhoneCode: "123456"}); err != nil {
			t.Fatal(err)
		}
		user, err := db.SystemUser.Where(db.SystemUser.Account.Eq("u1")).First()
		if err != nil {
			t.Fatal("应创建用户")
		}
		bind, err := db.SystemUserPhone.Where(db.SystemUserPhone.Phone.Eq("13800000001")).First()
		if err != nil {
			t.Fatal("应生成手机号绑定")
		}
		if bind.UserCode != user.Code {
			t.Fatalf("绑定应指向新用户: %s != %s", bind.UserCode, user.Code)
		}
		emailBind, err := db.SystemUserEmail.Where(db.SystemUserEmail.Email.Eq("s1@example.com")).First()
		if err != nil {
			t.Fatal("应生成邮箱绑定")
		}
		if emailBind.UserCode != user.Code {
			t.Fatalf("邮箱绑定应指向新用户: %s != %s", emailBind.UserCode, user.Code)
		}
	})
	t.Run("验证码已消费不能再次注册", func(t *testing.T) {
		if err := svc.Register("127.0.0.1", RegisterReq{Account: "u2", Password: "p1", Email: "s2@example.com", Phone: "13800000001", PhoneKey: "sk", PhoneCode: "123456"}); err == nil {
			t.Fatal("已消费验证码不应能再次注册")
		}
	})
	t.Run("手机号已被绑定应报错", func(t *testing.T) {
		cache.SetRegisterSmsCode("sk2"+"13800000001", "123456", time.Minute*5)
		err := svc.Register("127.0.0.1", RegisterReq{Account: "u3", Password: "p1", Email: "s3@example.com", Phone: "13800000001", PhoneKey: "sk2", PhoneCode: "123456"})
		if err == nil || err.Error() != "该手机号已被其他账号绑定" {
			t.Fatalf("应提示手机号已被绑定, 实得 %v", err)
		}
	})
}

// TestRegisterWithEmailOrSmsVerify 邮箱+短信验证都开启时任选其一通过即可。
func TestRegisterWithEmailOrSmsVerify(t *testing.T) {
	db := setupRegisterDB(t)
	svc := &service{}
	cache.SetSystemConfigBase(model.SystemConfigBase{Register: "1", RegisterEmailVerify: "1", RegisterSmsVerify: "1"})

	t.Run("缺少邮箱应报错", func(t *testing.T) {
		err := svc.Register("127.0.0.1", RegisterReq{Account: "u1", Password: "p1"})
		if err == nil || err.Error() != "请输入邮箱" {
			t.Fatalf("应提示请输入邮箱, 实得 %v", err)
		}
	})
	t.Run("两种凭证都未提供应报错", func(t *testing.T) {
		err := svc.Register("127.0.0.1", RegisterReq{Account: "u1", Password: "p1", Email: "u1@example.com"})
		if err == nil || err.Error() != "请完成邮箱或短信验证" {
			t.Fatalf("应提示请完成邮箱或短信验证, 实得 %v", err)
		}
	})
	t.Run("仅邮箱验证通过即可注册", func(t *testing.T) {
		cache.SetRegisterEmailCode("ek"+"a@b.com", "123456", time.Minute*5)
		if err := svc.Register("127.0.0.1", RegisterReq{Account: "u1", Password: "p1", Email: "a@b.com", EmailKey: "ek", EmailCode: "123456"}); err != nil {
			t.Fatal(err)
		}
		binds, _ := db.SystemUserPhone.Find()
		if len(binds) != 0 {
			t.Fatalf("未走短信通道不应生成手机号绑定, 实得 %d", len(binds))
		}
	})
	t.Run("仅短信验证通过即可注册", func(t *testing.T) {
		cache.SetRegisterSmsCode("sk"+"13800000002", "123456", time.Minute*5)
		if err := svc.Register("127.0.0.1", RegisterReq{Account: "u2", Password: "p1", Email: "u2@example.com", Phone: "13800000002", PhoneKey: "sk", PhoneCode: "123456"}); err != nil {
			t.Fatal(err)
		}
		user, err := db.SystemUser.Where(db.SystemUser.Account.Eq("u2")).First()
		if err != nil {
			t.Fatal("应创建用户")
		}
		bind, err := db.SystemUserPhone.Where(db.SystemUserPhone.Phone.Eq("13800000002")).First()
		if err != nil || bind.UserCode != user.Code {
			t.Fatal("应生成指向新用户的手机号绑定")
		}
		emailBind, err := db.SystemUserEmail.Where(db.SystemUserEmail.Email.Eq("u2@example.com")).First()
		if err != nil || emailBind.UserCode != user.Code {
			t.Fatal("短信验证通道也应登记邮箱绑定")
		}
	})
	t.Run("提供的短信验证码错误应报错", func(t *testing.T) {
		cache.SetRegisterSmsCode("sk3"+"13800000003", "123456", time.Minute*5)
		err := svc.Register("127.0.0.1", RegisterReq{Account: "u3", Password: "p1", Email: "u3@example.com", Phone: "13800000003", PhoneKey: "sk3", PhoneCode: "000000"})
		if err == nil || err.Error() != "验证码错误" {
			t.Fatalf("应提示验证码错误, 实得 %v", err)
		}
	})
	t.Run("两种凭证都正确则同时绑定", func(t *testing.T) {
		cache.SetRegisterEmailCode("ek4"+"c@d.com", "123456", time.Minute*5)
		cache.SetRegisterSmsCode("sk4"+"13800000004", "123456", time.Minute*5)
		if err := svc.Register("127.0.0.1", RegisterReq{Account: "u4", Password: "p1", Email: "c@d.com", EmailKey: "ek4", EmailCode: "123456", Phone: "13800000004", PhoneKey: "sk4", PhoneCode: "123456"}); err != nil {
			t.Fatal(err)
		}
		user, err := db.SystemUser.Where(db.SystemUser.Account.Eq("u4")).First()
		if err != nil {
			t.Fatal("应创建用户")
		}
		emailBind, err1 := db.SystemUserEmail.Where(db.SystemUserEmail.Email.Eq("c@d.com")).First()
		phoneBind, err2 := db.SystemUserPhone.Where(db.SystemUserPhone.Phone.Eq("13800000004")).First()
		if err1 != nil || err2 != nil || emailBind.UserCode != user.Code || phoneBind.UserCode != user.Code {
			t.Fatal("应同时生成邮箱与手机号绑定")
		}
	})
}

// TestGenRegisterSmsCodeGuards 发码端点失败路径（成功路径依赖真实短信网关，不做单测）。
func TestGenRegisterSmsCodeGuards(t *testing.T) {
	db := setupRegisterDB(t)
	svc := &service{}

	t.Run("未开放注册应报错", func(t *testing.T) {
		cache.SetSystemConfigBase(model.SystemConfigBase{Register: "2"})
		cache.SetSystemConfigSms(model.SystemConfigSms{Enable: "1", Token: "tk"})
		if _, err := svc.GenRegisterSmsCode(GenRegisterSmsCodeReq{Target: "13800000001", CaptchaKey: "ck", CaptchaValue: "1234"}); err == nil {
			t.Fatal("未开放注册应报错")
		}
	})
	t.Run("短信服务未启用应报错", func(t *testing.T) {
		cache.SetSystemConfigBase(model.SystemConfigBase{Register: "1"})
		cache.SetSystemConfigSms(model.SystemConfigSms{Enable: "2"})
		_, err := svc.GenRegisterSmsCode(GenRegisterSmsCodeReq{Target: "13800000001", CaptchaKey: "ck", CaptchaValue: "1234"})
		if err == nil || err.Error() != "管理员未启用短信服务" {
			t.Fatalf("应提示管理员未启用短信服务, 实得 %v", err)
		}
	})
	t.Run("手机号格式错误应报错", func(t *testing.T) {
		cache.SetSystemConfigSms(model.SystemConfigSms{Enable: "1", Token: "tk"})
		_, err := svc.GenRegisterSmsCode(GenRegisterSmsCodeReq{Target: "123", CaptchaKey: "ck", CaptchaValue: "1234"})
		if err == nil || err.Error() != "手机号格式错误" {
			t.Fatalf("应提示手机号格式错误, 实得 %v", err)
		}
	})
	t.Run("图形验证码错误应报错", func(t *testing.T) {
		_, err := svc.GenRegisterSmsCode(GenRegisterSmsCodeReq{Target: "13800000001", CaptchaKey: "none", CaptchaValue: "1234"})
		if err == nil || err.Error() != "验证码错误" {
			t.Fatalf("应提示验证码错误, 实得 %v", err)
		}
	})
	t.Run("六十秒冷却内应报错", func(t *testing.T) {
		cache.SetCaptcha("ck", "1234", time.Minute*5)
		cache.SetRegisterSmsLastTime("13800000001")
		_, err := svc.GenRegisterSmsCode(GenRegisterSmsCodeReq{Target: "13800000001", CaptchaKey: "ck", CaptchaValue: "1234"})
		if err == nil || !strings.Contains(err.Error(), "请等待") {
			t.Fatalf("冷却期内应提示请等待, 实得 %v", err)
		}
	})
	t.Run("手机号已被绑定应报错", func(t *testing.T) {
		if err := db.SystemUser.Create(&model.SystemUser{Base: model.Base{Code: "u1"}, Account: "u1"}); err != nil {
			t.Fatal(err)
		}
		if err := db.SystemUserPhone.Create(&model.SystemUserPhone{Phone: "13800000009", UserCode: "u1"}); err != nil {
			t.Fatal(err)
		}
		cache.SetCaptcha("ck2", "1234", time.Minute*5)
		_, err := svc.GenRegisterSmsCode(GenRegisterSmsCodeReq{Target: "13800000009", CaptchaKey: "ck2", CaptchaValue: "1234"})
		if err == nil || err.Error() != "该手机号已被其他账号绑定" {
			t.Fatalf("应提示手机号已被绑定, 实得 %v", err)
		}
	})
}
