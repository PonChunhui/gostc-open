package service

import (
	"errors"
	"go.uber.org/zap"
	"server/model"
	"server/repository"
	"server/repository/cache"
	"server/repository/query"
)

type SmsReq struct {
	Enable string `binding:"required" json:"enable"` // 是否启用短信服务
	Token  string `json:"token"`                     // spug推送Token
}

func (service *service) Sms(req SmsReq) error {
	if req.Enable == "1" && req.Token == "" {
		return errors.New("请填写短信推送Token")
	}
	db, _, log := repository.Get("")
	return db.Transaction(func(tx *query.Query) error {
		_, _ = tx.SystemConfig.Where(tx.SystemConfig.Kind.Eq(model.SYSTEM_CONFIG_KIND_SMS)).Delete()
		if err := tx.SystemConfig.Create(model.GenerateSystemConfigSms(
			req.Enable,
			req.Token,
		)...); err != nil {
			log.Error("修改系统短信配置失败", zap.Error(err))
			return errors.New("操作失败")
		}
		cache.SetSystemConfigSms(model.SystemConfigSms{
			Enable: req.Enable,
			Token:  req.Token,
		})
		return nil
	})
}
