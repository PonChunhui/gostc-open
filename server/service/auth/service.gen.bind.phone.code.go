package service

import (
	"errors"
	"fmt"
	"server/model"
	"server/pkg/jwt"
	"server/pkg/sms"
	"server/pkg/utils"
	"server/repository"
	cache2 "server/repository/cache"
	"server/repository/query"
	"time"
)

type GenBindPhoneCodeReq struct {
	Target string `binding:"required" json:"target" label:"手机号"`
}

// GenBindPhoneCode 绑定/更换手机号发码；手机号只能更换不能解绑
func (service *service) GenBindPhoneCode(claims jwt.Claims, req GenBindPhoneCodeReq) (string, error) {
	var cfg model.SystemConfigSms
	cache2.GetSystemConfigSms(&cfg)
	if cfg.Enable != "1" {
		return "", errors.New("管理员未启用短信服务")
	}

	if !phoneRegexp.MatchString(req.Target) {
		return "", errors.New("手机号格式错误")
	}

	lastTime := cache2.GetBindPhoneLastTime(claims.Code)
	space := lastTime.Add(time.Minute).Sub(time.Now()).Milliseconds()
	if space > 0 {
		return "", fmt.Errorf("请等待%d秒后再尝试", space/1000)
	}

	db, _, _ := repository.Get("")
	if err := db.Transaction(func(tx *query.Query) error {
		bind, _ := tx.SystemUserPhone.Where(tx.SystemUserPhone.Phone.Eq(req.Target)).First()
		if bind != nil && bind.UserCode != claims.Code {
			return errors.New("该手机号已被其他账号绑定")
		}
		current, _ := tx.SystemUserPhone.Where(tx.SystemUserPhone.UserCode.Eq(claims.Code)).First()
		if current != nil && current.Phone == req.Target {
			return errors.New("新手机号与当前绑定手机号相同")
		}
		return nil
	}); err != nil {
		return "", err
	}

	str := utils.RandStr(32, utils.AllDict)
	code := utils.RandStr(6, utils.NumDict)
	cache2.SetBindPhoneCode(str+req.Target, code, time.Minute*5)
	if err := sms.Send(cfg.Token, req.Target, code, 5); err != nil {
		return "", err
	}
	cache2.SetBindPhoneLastTime(claims.Code)
	return str, nil
}
