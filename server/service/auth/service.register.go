package service

import (
	"errors"
	"regexp"

	"go.uber.org/zap"
	"server/model"
	"server/pkg/utils"
	"server/repository"
	cache2 "server/repository/cache"
	"server/repository/query"
)

// registerEmailRegexp 注册邮箱格式校验（与前端规则一致）。
var registerEmailRegexp = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)

type RegisterReq struct {
	Account      string `binding:"required" json:"account" label:"账号"`
	Password     string `binding:"required" json:"password" label:"秘密"`
	CaptchaKey   string `json:"captchaKey" label:"验证码Key"`
	CaptchaValue string `json:"captchaValue" label:"验证码Value"`
	Email        string `json:"email" label:"邮箱"`
	EmailKey     string `json:"emailKey" label:"邮箱验证码Key"`
	EmailCode    string `json:"emailCode" label:"邮箱验证码"`
	Phone        string `json:"phone" label:"手机号"`
	PhoneKey     string `json:"phoneKey" label:"短信验证码Key"`
	PhoneCode    string `json:"phoneCode" label:"短信验证码"`
}

func (service *service) Register(ip string, req RegisterReq) (err error) {
	var cfg model.SystemConfigBase
	cache2.GetSystemConfigBase(&cfg)
	if cfg.Register != "1" {
		return errors.New("未启用注册功能")
	}

	db, _, log := repository.Get("")
	emailOn := cfg.RegisterEmailVerify == "1"
	smsOn := cfg.RegisterSmsVerify == "1"
	emailVerified, phoneVerified := false, false
	if !emailOn && !smsOn {
		if req.CaptchaKey == "" || req.CaptchaValue == "" {
			return errors.New("验证码错误")
		}
		if !cache2.ValidCaptcha(req.CaptchaKey, req.CaptchaValue, true) {
			return errors.New("验证码错误")
		}
		// 图形验证码注册模式：邮箱选填，填写则校验格式（绑定时再查唯一性）。
		if req.Email != "" && !registerEmailRegexp.MatchString(req.Email) {
			return errors.New("邮箱格式错误")
		}
	} else {
		// 邮箱/短信验证任选其一通过即可；提供了凭证的通道必须完整校验
		if emailOn && (req.Email != "" || req.EmailKey != "" || req.EmailCode != "") {
			if req.Email == "" {
				return errors.New("请输入邮箱")
			}
			if req.EmailKey == "" {
				return errors.New("请先发送邮箱验证码")
			}
			if req.EmailCode == "" {
				return errors.New("请输入邮箱验证码")
			}
			if cache2.GetRegisterEmailCode(req.EmailKey+req.Email, false) != req.EmailCode {
				return errors.New("验证码错误")
			}
			cache2.GetRegisterEmailCode(req.EmailKey+req.Email, true)
			emailVerified = true
		}
		if smsOn && (req.Phone != "" || req.PhoneKey != "" || req.PhoneCode != "") {
			if req.Phone == "" {
				return errors.New("请输入手机号")
			}
			if !phoneRegexp.MatchString(req.Phone) {
				return errors.New("手机号格式错误")
			}
			if req.PhoneKey == "" {
				return errors.New("请先发送短信验证码")
			}
			if req.PhoneCode == "" {
				return errors.New("请输入短信验证码")
			}
			if cache2.GetRegisterSmsCode(req.PhoneKey+req.Phone, false) != req.PhoneCode {
				return errors.New("验证码错误")
			}
			cache2.GetRegisterSmsCode(req.PhoneKey+req.Phone, true)
			phoneVerified = true
		}
		if !emailVerified && !phoneVerified {
			if emailOn && smsOn {
				return errors.New("请完成邮箱或短信验证")
			}
			if emailOn {
				return errors.New("请先发送邮箱验证码")
			}
			return errors.New("请先发送短信验证码")
		}
	}

	return db.Transaction(func(tx *query.Query) error {
		user, err := tx.SystemUser.Where(tx.SystemUser.Account.Eq(req.Account)).First()
		if user != nil {
			return errors.New("该账号已被注册")
		}
		// 邮箱绑定：验证通道注册=已验证邮箱；图形验证码注册=选填邮箱（未验证，仅格式+唯一性校验）。
		bindEmail := emailVerified || (!emailOn && !smsOn && req.Email != "")
		if bindEmail {
			if exist, _ := tx.SystemUserEmail.Where(tx.SystemUserEmail.Email.Eq(req.Email)).First(); exist != nil {
				return errors.New("该邮箱已被其他账号绑定")
			}
		}
		if phoneVerified {
			if exist, _ := tx.SystemUserPhone.Where(tx.SystemUserPhone.Phone.Eq(req.Phone)).First(); exist != nil {
				return errors.New("该手机号已被其他账号绑定")
			}
		}

		salt := utils.RandStr(8, utils.AllDict)
		pwdHash, err := utils.HashPassword(req.Password)
		if err != nil {
			log.Error("生成密码哈希失败", zap.Error(err))
			return errors.New("注册失败，请联系管理员")
		}
		groupCode := ""
		if cfg.RegisterGroupCode != "" {
			if group, _ := tx.SystemUserGroup.Where(tx.SystemUserGroup.Code.Eq(cfg.RegisterGroupCode)).First(); group != nil {
				groupCode = cfg.RegisterGroupCode
			}
		}
		newUser := model.SystemUser{
			Account:   req.Account,
			Password:  pwdHash,
			Salt:      salt,
			GroupCode: groupCode,
		}
		if err = tx.SystemUser.Create(&newUser); err != nil {
			log.Error("注册账号失败", zap.Error(err))
			return errors.New("注册失败，请联系管理员")
		}
		if bindEmail {
			if err = tx.SystemUserEmail.Create(&model.SystemUserEmail{
				Email:    req.Email,
				UserCode: newUser.Code,
			}); err != nil {
				log.Error("注册绑定邮箱失败", zap.Error(err))
				return errors.New("注册失败，请联系管理员")
			}
		}
		if phoneVerified {
			if err = tx.SystemUserPhone.Create(&model.SystemUserPhone{
				Phone:    req.Phone,
				UserCode: newUser.Code,
			}); err != nil {
				log.Error("注册绑定手机号失败", zap.Error(err))
				return errors.New("注册失败，请联系管理员")
			}
		}
		return nil
	})
}
