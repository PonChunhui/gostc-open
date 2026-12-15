package service

import (
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
	"server/model"
	"server/pkg/utils"
	"server/repository/cache"
)

// TestLoginRecordsLoginMeta 密码登录成功记录 登录时间/IP/设备；再次登录会把原值顺延为“上次登录”。
func TestLoginRecordsLoginMeta(t *testing.T) {
	db := setupRegisterDB(t)
	setupSmsLogin(t)
	svc := &service{}

	hash, err := utils.HashPassword("p123456")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SystemUser.Create(&model.SystemUser{Base: model.Base{Code: "u1"}, Account: "alice", Password: hash}); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.Login("10.0.0.1", LoginReq{Account: "alice", Password: "p123456", UserAgent: "UA-1"}); err != nil {
		t.Fatal(err)
	}
	user, _ := db.SystemUser.Where(db.SystemUser.Code.Eq("u1")).First()
	firstAt := user.LoginAt
	if firstAt <= 0 || user.LoginIP != "10.0.0.1" || user.LoginUA != "UA-1" {
		t.Fatalf("首次登录信息记录错误: %+v", user)
	}
	if user.PrevLoginAt != 0 || user.PrevLoginIP != "" {
		t.Fatalf("首次登录不应有上次登录: %+v", user)
	}

	time.Sleep(time.Second) // 时间戳秒级，确保第二次登录时间不同
	if _, err := svc.Login("10.0.0.2", LoginReq{Account: "alice", Password: "p123456", UserAgent: "UA-2"}); err != nil {
		t.Fatal(err)
	}
	user, _ = db.SystemUser.Where(db.SystemUser.Code.Eq("u1")).First()
	if user.LoginIP != "10.0.0.2" || user.LoginUA != "UA-2" {
		t.Fatalf("最近登录信息未更新: %+v", user)
	}
	if user.PrevLoginAt != firstAt || user.PrevLoginIP != "10.0.0.1" {
		t.Fatalf("上次登录应继承首次登录: %+v", user)
	}
	if user.LoginAt <= firstAt {
		t.Fatalf("最近登录时间应递增: %d <= %d", user.LoginAt, firstAt)
	}
}

// TestLoginOtpRecordsLoginMeta 开启两步验证的账号：密码步骤不记录，登录完成(LoginOtp)后才记录。
func TestLoginOtpRecordsLoginMeta(t *testing.T) {
	db := setupRegisterDB(t)
	setupSmsLogin(t)
	svc := &service{}

	hash, err := utils.HashPassword("p123456")
	if err != nil {
		t.Fatal(err)
	}
	key, err := totp.Generate(totp.GenerateOpts{Issuer: "gostc", AccountName: "otpuser"})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SystemUser.Create(&model.SystemUser{
		Base: model.Base{Code: "u2"}, Account: "otpuser", Password: hash, OtpKey: key.Secret(),
	}); err != nil {
		t.Fatal(err)
	}

	res, err := svc.Login("10.0.0.3", LoginReq{Account: "otpuser", Password: "p123456", UserAgent: "UA-1"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Otp != 1 {
		t.Fatalf("应进入两步验证, 实得 %+v", res)
	}
	user, _ := db.SystemUser.Where(db.SystemUser.Code.Eq("u2")).First()
	if user.LoginAt != 0 {
		t.Fatalf("两步验证完成前不应记录登录: %+v", user)
	}

	code, err := totp.GenerateCode(key.Secret(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.LoginOtp("10.0.0.4", LoginOtpReq{Key: res.Token, Value: code, UserAgent: "UA-2"}); err != nil {
		t.Fatal(err)
	}
	user, _ = db.SystemUser.Where(db.SystemUser.Code.Eq("u2")).First()
	if user.LoginAt <= 0 || user.LoginIP != "10.0.0.4" || user.LoginUA != "UA-2" {
		t.Fatalf("两步验证通过后应记录登录信息: %+v", user)
	}
}

// TestLoginSmsRecordsLoginMeta 短信登录成功同样记录登录信息。
func TestLoginSmsRecordsLoginMeta(t *testing.T) {
	db := setupRegisterDB(t)
	setupSmsLogin(t)
	svc := &service{}
	cache.SetSystemConfigBase(model.SystemConfigBase{LoginSmsVerify: "1"})
	cache.SetSystemConfigSms(model.SystemConfigSms{Enable: "1", Token: "tk"})

	if err := db.SystemUser.Create(&model.SystemUser{Base: model.Base{Code: "u3"}, Account: "smsuser"}); err != nil {
		t.Fatal(err)
	}
	if err := db.SystemUserPhone.Create(&model.SystemUserPhone{Phone: "13800000009", UserCode: "u3"}); err != nil {
		t.Fatal(err)
	}
	cache.SetLoginSmsCode("lk"+"13800000009", "123456", time.Minute*5)
	if _, err := svc.LoginSms("10.0.0.5", LoginSmsReq{Phone: "13800000009", Key: "lk", Code: "123456", UserAgent: "UA-3"}); err != nil {
		t.Fatal(err)
	}
	user, _ := db.SystemUser.Where(db.SystemUser.Code.Eq("u3")).First()
	if user.LoginAt <= 0 || user.LoginIP != "10.0.0.5" || user.LoginUA != "UA-3" {
		t.Fatalf("短信登录应记录登录信息: %+v", user)
	}
}
