package service

import (
	"errors"
	"fmt"
	"server/model"
	"server/pkg/email"
	"server/pkg/utils"
	"server/repository"
	cache2 "server/repository/cache"
	"time"
)

type GenRegisterEmailCodeReq struct {
	Target       string `binding:"required" json:"target" label:"邮箱"`
	CaptchaKey   string `binding:"required" json:"captchaKey" label:"验证码Key"`
	CaptchaValue string `binding:"required" json:"captchaValue" label:"验证码Value"`
}

func (service *service) GenRegisterEmailCode(req GenRegisterEmailCodeReq) (string, error) {
	var baseCfg model.SystemConfigBase
	cache2.GetSystemConfigBase(&baseCfg)
	if baseCfg.Register != "1" {
		return "", errors.New("未启用注册功能")
	}

	var cfg model.SystemConfigEmail
	cache2.GetSystemConfigEmail(&cfg)
	if cfg.Enable != "1" {
		return "", errors.New("管理员未启用邮件服务")
	}

	if !cache2.ValidCaptcha(req.CaptchaKey, req.CaptchaValue, true) {
		return "", errors.New("验证码错误")
	}

	lastTime := cache2.GetRegisterEmailLastTime(req.Target)
	space := lastTime.Add(time.Minute).Sub(time.Now()).Milliseconds()
	if space > 0 {
		return "", fmt.Errorf("请等待%d秒后再尝试", space/1000)
	}

	db, _, _ := repository.Get("")
	if exist, _ := db.SystemUserEmail.Where(db.SystemUserEmail.Email.Eq(req.Target)).First(); exist != nil {
		return "", errors.New("该邮箱已被其他账号绑定")
	}

	str := utils.RandStr(32, utils.AllDict)
	code := utils.RandStr(6, utils.NumDict)
	cache2.SetRegisterEmailCode(str+req.Target, code, time.Minute*5)
	if err := email.Send(email.Config{
		Host: cfg.Host,
		Port: utils.StrMustInt(cfg.Port),
		User: cfg.User,
		Pwd:  cfg.Pwd,
	}, email.Body{
		Mails:    []string{req.Target},
		NickName: cfg.NickName,
		Title:    "注册账号",
		Body:     cfg.GenerateRegisterEmailTpl(code, time.Now()),
	}); err != nil {
		return "", err
	}
	cache2.SetRegisterEmailLastTime(req.Target)
	return str, nil
}
