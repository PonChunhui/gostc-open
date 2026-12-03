package service

import (
	"errors"
	"fmt"
	"server/model"
	"server/pkg/sms"
	"server/pkg/utils"
	"server/repository"
	cache2 "server/repository/cache"
	"time"
)

type GenLoginSmsCodeReq struct {
	Target       string `binding:"required" json:"target" label:"手机号"`
	CaptchaKey   string `binding:"required" json:"captchaKey" label:"验证码Key"`
	CaptchaValue string `binding:"required" json:"captchaValue" label:"验证码Value"`
}

func (service *service) GenLoginSmsCode(req GenLoginSmsCodeReq) (string, error) {
	var baseCfg model.SystemConfigBase
	cache2.GetSystemConfigBase(&baseCfg)
	if baseCfg.LoginSmsVerify != "1" {
		return "", errors.New("管理员未启用短信登录")
	}

	var cfg model.SystemConfigSms
	cache2.GetSystemConfigSms(&cfg)
	if cfg.Enable != "1" {
		return "", errors.New("管理员未启用短信服务")
	}

	if !phoneRegexp.MatchString(req.Target) {
		return "", errors.New("手机号格式错误")
	}

	if !cache2.ValidCaptcha(req.CaptchaKey, req.CaptchaValue, true) {
		return "", errors.New("验证码错误")
	}

	db, _, _ := repository.Get("")
	if exist, _ := db.SystemUserPhone.Where(db.SystemUserPhone.Phone.Eq(req.Target)).First(); exist == nil {
		return "", errors.New("该手机号未绑定账号")
	}

	lastTime := cache2.GetLoginSmsLastTime(req.Target)
	space := lastTime.Add(time.Minute).Sub(time.Now()).Milliseconds()
	if space > 0 {
		return "", fmt.Errorf("请等待%d秒后再尝试", space/1000)
	}

	str := utils.RandStr(32, utils.AllDict)
	code := utils.RandStr(6, utils.NumDict)
	cache2.SetLoginSmsCode(str+req.Target, code, time.Minute*5)
	if err := sms.Send(cfg.Token, req.Target, code, 5); err != nil {
		return "", err
	}
	cache2.SetLoginSmsLastTime(req.Target)
	return str, nil
}
