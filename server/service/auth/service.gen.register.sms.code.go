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

type GenRegisterSmsCodeReq struct {
	Target       string `binding:"required" json:"target" label:"手机号"`
	CaptchaKey   string `binding:"required" json:"captchaKey" label:"验证码Key"`
	CaptchaValue string `binding:"required" json:"captchaValue" label:"验证码Value"`
}

func (service *service) GenRegisterSmsCode(req GenRegisterSmsCodeReq) (string, error) {
	var baseCfg model.SystemConfigBase
	cache2.GetSystemConfigBase(&baseCfg)
	if baseCfg.Register != "1" {
		return "", errors.New("未启用注册功能")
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

	lastTime := cache2.GetRegisterSmsLastTime(req.Target)
	space := lastTime.Add(time.Minute).Sub(time.Now()).Milliseconds()
	if space > 0 {
		return "", fmt.Errorf("请等待%d秒后再尝试", space/1000)
	}

	db, _, _ := repository.Get("")
	if exist, _ := db.SystemUserPhone.Where(db.SystemUserPhone.Phone.Eq(req.Target)).First(); exist != nil {
		return "", errors.New("该手机号已被其他账号绑定")
	}

	str := utils.RandStr(32, utils.AllDict)
	code := utils.RandStr(6, utils.NumDict)
	cache2.SetRegisterSmsCode(str+req.Target, code, time.Minute*5)
	if err := sms.Send(cfg.Token, req.Target, code, 5); err != nil {
		return "", err
	}
	cache2.SetRegisterSmsLastTime(req.Target)
	return str, nil
}
