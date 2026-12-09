package service

import (
	"errors"
	"go.uber.org/zap"
	"server/global"
	"server/model"
	"server/pkg/jwt"
	"server/repository"
	cache2 "server/repository/cache"
	"server/repository/query"
)

type BindPhoneReq struct {
	Target string `binding:"required" json:"target" label:"手机号"`
	Code   string `binding:"required" json:"code" label:"验证码"`
	Key    string `binding:"required" json:"key" label:"验证码Key"`
}

// BindPhone 绑定/更换手机号；已绑定时更新为新手机号（旧手机号释放），不支持解绑
func (service *service) BindPhone(claims jwt.Claims, req BindPhoneReq) error {
	var cfg model.SystemConfigSms
	cache2.GetSystemConfigSms(&cfg)
	if cfg.Enable != "1" {
		return errors.New("管理员未启用短信服务")
	}

	if !phoneRegexp.MatchString(req.Target) {
		return errors.New("手机号格式错误")
	}

	code := cache2.GetBindPhoneCode(req.Key+req.Target, false)
	if code != req.Code {
		return errors.New("验证码错误")
	}
	cache2.GetBindPhoneCode(req.Key+req.Target, true)

	db, _, _ := repository.Get("")
	return db.Transaction(func(tx *query.Query) error {
		bind, _ := tx.SystemUserPhone.Where(tx.SystemUserPhone.Phone.Eq(req.Target)).First()
		if bind != nil && bind.UserCode != claims.Code {
			return errors.New("该手机号已被其他账号绑定")
		}
		current, _ := tx.SystemUserPhone.Where(tx.SystemUserPhone.UserCode.Eq(claims.Code)).First()
		if current != nil {
			if current.Phone == req.Target {
				return errors.New("新手机号与当前绑定手机号相同")
			}
			if _, err := tx.SystemUserPhone.Where(tx.SystemUserPhone.UserCode.Eq(claims.Code)).Update(tx.SystemUserPhone.Phone, req.Target); err != nil {
				global.Logger.Error("更换手机号失败", zap.Error(err))
				return errors.New("更换失败")
			}
			return nil
		}
		if err := tx.SystemUserPhone.Create(&model.SystemUserPhone{
			Phone:    req.Target,
			UserCode: claims.Code,
		}); err != nil {
			global.Logger.Error("绑定手机号失败", zap.Error(err))
			return errors.New("绑定失败")
		}
		return nil
	})
}
