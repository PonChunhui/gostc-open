package service

import (
	"errors"
	"regexp"
	"server/model"
	"server/pkg/sms"
	"server/repository/cache"
)

type SmsVerifyReq struct {
	Phone string `binding:"required" json:"phone" label:"手机号"`
}

// SmsVerify 测试短信发送
func (service *service) SmsVerify(req SmsVerifyReq) error {
	var cfg model.SystemConfigSms
	cache.GetSystemConfigSms(&cfg)
	if cfg.Enable != "1" {
		return errors.New("未启用服务")
	}
	if !regexp.MustCompile(`^1\d{10}$`).MatchString(req.Phone) {
		return errors.New("手机号格式错误")
	}
	return sms.Send(cfg.Token, req.Phone, "123456", 5)
}
