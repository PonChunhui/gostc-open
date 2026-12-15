package service

import (
	"errors"
	"go.uber.org/zap"
	"server/global"
	"server/model"
	"server/pkg/utils"
	"server/repository"
	cache2 "server/repository/cache"
	"strconv"
	"time"
)

type LoginSmsReq struct {
	Phone string `binding:"required" json:"phone" label:"手机号"`
	Key   string `binding:"required" json:"key" label:"验证码Key"`
	Code  string `binding:"required" json:"code" label:"验证码"`
	// UserAgent 由服务端从请求头写入，不参与请求体绑定；用于记录登录设备。
	UserAgent string `json:"-" label:"登录设备"`
}

// LoginSms 手机号+短信验证码免密登录；开启TOTP的账号仍走两步验证(Otp:1)
func (service *service) LoginSms(ip string, req LoginSmsReq) (result LoginResp, err error) {
	defer func() {
		if err != nil {
			cache2.SetIpSecurity(ip, false)
		} else {
			cache2.SetIpSecurity(ip, true)
		}
	}()

	var baseCfg model.SystemConfigBase
	cache2.GetSystemConfigBase(&baseCfg)
	if baseCfg.LoginSmsVerify != "1" {
		return result, errors.New("管理员未启用短信登录")
	}
	var smsCfg model.SystemConfigSms
	cache2.GetSystemConfigSms(&smsCfg)
	if smsCfg.Enable != "1" {
		return result, errors.New("管理员未启用短信服务")
	}

	db, _, _ := repository.Get("")
	bind, _ := db.SystemUserPhone.Where(db.SystemUserPhone.Phone.Eq(req.Phone)).First()
	if bind == nil {
		return result, errors.New("该手机号未绑定账号")
	}
	user, _ := db.SystemUser.Where(db.SystemUser.Code.Eq(bind.UserCode)).First()
	if user == nil {
		return result, errors.New("未查询到账户信息")
	}

	if cache2.LoginLocked(user.Account) {
		return result, errors.New("账号已锁定，请15分钟后再试")
	}

	if cache2.GetLoginSmsCode(req.Key+req.Phone, false) != req.Code {
		cache2.LoginFail(user.Account)
		return result, errors.New("验证码错误")
	}
	cache2.GetLoginSmsCode(req.Key+req.Phone, true)

	if user.Status == model.STATUS_BANNED {
		if user.BanReason != "" {
			return result, errors.New("账号已被封禁：" + user.BanReason)
		}
		return result, errors.New("账号已被封禁，请联系管理员")
	}

	if user.OtpKey == "" {
		token, err := global.Jwt.GenerateToken(global.Jwt.NewClaims(user.Code, map[string]string{
			"admin": strconv.Itoa(user.Admin),
		}, global.Config.AuthExp))
		if err != nil {
			global.Logger.Error("生成Token失败", zap.Error(err))
			return LoginResp{}, errors.New("登录失败，请联系管理员")
		}
		result = LoginResp{
			Otp:   2,
			Token: token,
			ExpAt: time.Now().Add(global.Config.AuthExp).Unix(),
		}
	} else {
		key := utils.RandStr(32, utils.AllDict)
		cache2.SetLoginOtp(key, user.Code, time.Minute*5)
		result = LoginResp{
			Otp:   1,
			Token: key,
			ExpAt: 0,
		}
	}
	// 两步验证的账号在 LoginOtp 成功后才算登录完成，此处只记录直接登录的账号。
	if user.OtpKey == "" {
		recordLoginMeta(user, ip, req.UserAgent)
	}
	cache2.LoginSuccess(user.Account)
	return result, nil
}
