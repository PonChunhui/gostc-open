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

type LoginReq struct {
	Account      string `binding:"required" json:"account" label:"账号"`
	Password     string `binding:"required" json:"password" label:"秘密"`
	CaptchaKey   string `json:"captchaKey" label:"验证码Key"`
	CaptchaValue string `json:"captchaValue" label:"验证码Value"`
	// UserAgent 由服务端从请求头写入，不参与请求体绑定；用于记录登录设备。
	UserAgent string `json:"-" label:"登录设备"`
}

type LoginResp struct {
	Otp   int    `json:"otp"`
	Token string `json:"token"`
	ExpAt int64  `json:"expAt"`
}

func (service *service) Login(ip string, req LoginReq) (result LoginResp, err error) {
	defer func() {
		if err != nil {
			cache2.SetIpSecurity(ip, false)
		} else {
			cache2.SetIpSecurity(ip, true)
		}
	}()
	db, _, _ := repository.Get("")
	if !cache2.GetIpSecurity(ip) && !cache2.ValidCaptcha(req.CaptchaKey, req.CaptchaValue, true) {
		return result, errors.New("验证码错误")
	}

	if cache2.LoginLocked(req.Account) {
		return result, errors.New("账号已锁定，请15分钟后再试")
	}

	user, _ := db.SystemUser.Where(db.SystemUser.Account.Eq(req.Account)).First()
	if user == nil {
		return result, errors.New("未查询到账户信息")
	}

	if !utils.VerifyPassword(req.Password, user.Password, user.Salt) {
		cache2.LoginFail(req.Account)
		return result, errors.New("账号或密码错误")
	}

	if user.Status == model.STATUS_BANNED {
		if user.BanReason != "" {
			return result, errors.New("账号已被封禁：" + user.BanReason)
		}
		return result, errors.New("账号已被封禁，请联系管理员")
	}

	// 旧 MD5 哈希透明升级为 bcrypt（升级失败不阻塞登录，保留旧哈希仍可登录）
	if utils.PasswordNeedsUpgrade(user.Password) {
		if h, e := utils.HashPassword(req.Password); e == nil {
			_, _ = db.SystemUser.Where(db.SystemUser.Code.Eq(user.Code)).Update(db.SystemUser.Password, h)
		}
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
	cache2.LoginSuccess(req.Account)
	return result, nil
}
