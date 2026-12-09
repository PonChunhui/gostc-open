package service

import (
	"strings"
	"testing"
	"time"

	"server/model"
	"server/pkg/jwt"
	"server/repository/cache"
)

// TestBindPhone 绑定/更换手机号（不支持解绑）。
func TestBindPhone(t *testing.T) {
	db := setupRegisterDB(t)
	svc := &service{}
	cache.SetSystemConfigSms(model.SystemConfigSms{Enable: "1", Token: "tk"})
	claims := jwt.Claims{Code: "u1"}

	t.Run("短信服务未启用应报错", func(t *testing.T) {
		cache.SetSystemConfigSms(model.SystemConfigSms{Enable: "2"})
		err := svc.BindPhone(claims, BindPhoneReq{Target: "13800000001", Code: "123456", Key: "bk"})
		if err == nil || err.Error() != "管理员未启用短信服务" {
			t.Fatalf("应提示管理员未启用短信服务, 实得 %v", err)
		}
		cache.SetSystemConfigSms(model.SystemConfigSms{Enable: "1", Token: "tk"})
	})
	t.Run("手机号格式错误应报错", func(t *testing.T) {
		err := svc.BindPhone(claims, BindPhoneReq{Target: "123", Code: "123456", Key: "bk"})
		if err == nil || err.Error() != "手机号格式错误" {
			t.Fatalf("应提示手机号格式错误, 实得 %v", err)
		}
	})
	t.Run("验证码错误应报错", func(t *testing.T) {
		cache.SetBindPhoneCode("bk"+"13800000001", "123456", time.Minute*5)
		err := svc.BindPhone(claims, BindPhoneReq{Target: "13800000001", Code: "000000", Key: "bk"})
		if err == nil || err.Error() != "验证码错误" {
			t.Fatalf("应提示验证码错误, 实得 %v", err)
		}
	})
	t.Run("首次绑定成功", func(t *testing.T) {
		cache.SetBindPhoneCode("bk"+"13800000001", "123456", time.Minute*5)
		if err := svc.BindPhone(claims, BindPhoneReq{Target: "13800000001", Code: "123456", Key: "bk"}); err != nil {
			t.Fatal(err)
		}
		bind, err := db.SystemUserPhone.Where(db.SystemUserPhone.UserCode.Eq("u1")).First()
		if err != nil || bind.Phone != "13800000001" {
			t.Fatal("应生成手机号绑定")
		}
	})
	t.Run("更换手机号成功_旧号释放", func(t *testing.T) {
		cache.SetBindPhoneCode("bk2"+"13800000002", "123456", time.Minute*5)
		if err := svc.BindPhone(claims, BindPhoneReq{Target: "13800000002", Code: "123456", Key: "bk2"}); err != nil {
			t.Fatal(err)
		}
		bind, err := db.SystemUserPhone.Where(db.SystemUserPhone.UserCode.Eq("u1")).First()
		if err != nil || bind.Phone != "13800000002" {
			t.Fatal("绑定应更新为新手机号")
		}
		old, _ := db.SystemUserPhone.Where(db.SystemUserPhone.Phone.Eq("13800000001")).First()
		if old != nil {
			t.Fatal("旧手机号应释放")
		}
		binds, _ := db.SystemUserPhone.Where(db.SystemUserPhone.UserCode.Eq("u1")).Find()
		if len(binds) != 1 {
			t.Fatalf("每账号仅一条手机号绑定, 实得 %d", len(binds))
		}
	})
	t.Run("新手机号与当前相同应报错", func(t *testing.T) {
		cache.SetBindPhoneCode("bk3"+"13800000002", "123456", time.Minute*5)
		err := svc.BindPhone(claims, BindPhoneReq{Target: "13800000002", Code: "123456", Key: "bk3"})
		if err == nil || err.Error() != "新手机号与当前绑定手机号相同" {
			t.Fatalf("应提示新手机号与当前绑定手机号相同, 实得 %v", err)
		}
	})
	t.Run("目标手机号被他人绑定应报错", func(t *testing.T) {
		if err := db.SystemUserPhone.Create(&model.SystemUserPhone{Phone: "13800000009", UserCode: "u9"}); err != nil {
			t.Fatal(err)
		}
		cache.SetBindPhoneCode("bk4"+"13800000009", "123456", time.Minute*5)
		err := svc.BindPhone(claims, BindPhoneReq{Target: "13800000009", Code: "123456", Key: "bk4"})
		if err == nil || err.Error() != "该手机号已被其他账号绑定" {
			t.Fatalf("应提示该手机号已被其他账号绑定, 实得 %v", err)
		}
	})
}

// TestGenBindPhoneCodeGuards 绑定/换绑发码端点失败路径（成功路径依赖真实短信网关，不做单测）。
func TestGenBindPhoneCodeGuards(t *testing.T) {
	db := setupRegisterDB(t)
	svc := &service{}
	cache.SetSystemConfigSms(model.SystemConfigSms{Enable: "1", Token: "tk"})
	claims := jwt.Claims{Code: "u1"}

	t.Run("短信服务未启用应报错", func(t *testing.T) {
		cache.SetSystemConfigSms(model.SystemConfigSms{Enable: "2"})
		_, err := svc.GenBindPhoneCode(claims, GenBindPhoneCodeReq{Target: "13800000001"})
		if err == nil || err.Error() != "管理员未启用短信服务" {
			t.Fatalf("应提示管理员未启用短信服务, 实得 %v", err)
		}
		cache.SetSystemConfigSms(model.SystemConfigSms{Enable: "1", Token: "tk"})
	})
	t.Run("手机号格式错误应报错", func(t *testing.T) {
		_, err := svc.GenBindPhoneCode(claims, GenBindPhoneCodeReq{Target: "123"})
		if err == nil || err.Error() != "手机号格式错误" {
			t.Fatalf("应提示手机号格式错误, 实得 %v", err)
		}
	})
	t.Run("目标手机号被他人绑定应报错", func(t *testing.T) {
		if err := db.SystemUserPhone.Create(&model.SystemUserPhone{Phone: "13800000009", UserCode: "u9"}); err != nil {
			t.Fatal(err)
		}
		_, err := svc.GenBindPhoneCode(claims, GenBindPhoneCodeReq{Target: "13800000009"})
		if err == nil || err.Error() != "该手机号已被其他账号绑定" {
			t.Fatalf("应提示该手机号已被其他账号绑定, 实得 %v", err)
		}
	})
	t.Run("与当前绑定相同应报错", func(t *testing.T) {
		if err := db.SystemUserPhone.Create(&model.SystemUserPhone{Phone: "13800000001", UserCode: "u1"}); err != nil {
			t.Fatal(err)
		}
		_, err := svc.GenBindPhoneCode(claims, GenBindPhoneCodeReq{Target: "13800000001"})
		if err == nil || err.Error() != "新手机号与当前绑定手机号相同" {
			t.Fatalf("应提示新手机号与当前绑定手机号相同, 实得 %v", err)
		}
	})
	t.Run("六十秒冷却内应报错", func(t *testing.T) {
		cache.SetBindPhoneLastTime("u1")
		_, err := svc.GenBindPhoneCode(claims, GenBindPhoneCodeReq{Target: "13800000002"})
		if err == nil || !strings.Contains(err.Error(), "请等待") {
			t.Fatalf("冷却期内应提示请等待, 实得 %v", err)
		}
	})
}
