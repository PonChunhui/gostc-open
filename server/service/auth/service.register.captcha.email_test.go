package service

import (
	"testing"
	"time"

	"server/model"
	"server/repository/cache"
)

// TestRegisterCaptchaWithOptionalEmail 图形验证码注册模式：邮箱选填，
// 填写则校验格式+唯一性并同事务绑定；不填维持旧流程。
func TestRegisterCaptchaWithOptionalEmail(t *testing.T) {
	db := setupRegisterDB(t)
	svc := &service{}
	cache.SetSystemConfigBase(model.SystemConfigBase{Register: "1", RegisterEmailVerify: "2", RegisterSmsVerify: "2"})

	t.Run("选填邮箱格式错误应报错", func(t *testing.T) {
		cache.SetCaptcha("ck1", "1234", time.Minute*5)
		err := svc.Register("127.0.0.1", RegisterReq{Account: "u1", Password: "p1", CaptchaKey: "ck1", CaptchaValue: "1234", Email: "not-an-email"})
		if err == nil || err.Error() != "邮箱格式错误" {
			t.Fatalf("应提示邮箱格式错误, 实得 %v", err)
		}
	})
	t.Run("选填邮箱注册成功且绑定", func(t *testing.T) {
		cache.SetCaptcha("ck2", "1234", time.Minute*5)
		if err := svc.Register("127.0.0.1", RegisterReq{Account: "u1", Password: "p1", CaptchaKey: "ck2", CaptchaValue: "1234", Email: "u1@example.com"}); err != nil {
			t.Fatal(err)
		}
		user, err := db.SystemUser.Where(db.SystemUser.Account.Eq("u1")).First()
		if err != nil {
			t.Fatal("应创建用户")
		}
		bind, err := db.SystemUserEmail.Where(db.SystemUserEmail.Email.Eq("u1@example.com")).First()
		if err != nil {
			t.Fatal("选填邮箱应生成绑定")
		}
		if bind.UserCode != user.Code {
			t.Fatalf("绑定应指向新用户: %s != %s", bind.UserCode, user.Code)
		}
	})
	t.Run("选填邮箱已被绑定应报错", func(t *testing.T) {
		cache.SetCaptcha("ck3", "1234", time.Minute*5)
		err := svc.Register("127.0.0.1", RegisterReq{Account: "u2", Password: "p1", CaptchaKey: "ck3", CaptchaValue: "1234", Email: "u1@example.com"})
		if err == nil || err.Error() != "该邮箱已被其他账号绑定" {
			t.Fatalf("应提示邮箱已被绑定, 实得 %v", err)
		}
	})
	t.Run("不填邮箱维持旧流程不绑定", func(t *testing.T) {
		cache.SetCaptcha("ck4", "1234", time.Minute*5)
		if err := svc.Register("127.0.0.1", RegisterReq{Account: "u3", Password: "p1", CaptchaKey: "ck4", CaptchaValue: "1234"}); err != nil {
			t.Fatal(err)
		}
		user, _ := db.SystemUser.Where(db.SystemUser.Account.Eq("u3")).First()
		binds, _ := db.SystemUserEmail.Where(db.SystemUserEmail.UserCode.Eq(user.Code)).Find()
		if len(binds) != 0 {
			t.Fatalf("不填邮箱不应生成绑定, 实得 %d", len(binds))
		}
	})
}