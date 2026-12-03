package cache

import (
	"github.com/patrickmn/go-cache"
	"server/global"
	"time"
)

const (
	auth_register_sms_key           = "auth:register:sms:"
	auth_register_sms_last_time_key = "auth:register:sms:last:time:"
	auth_login_sms_key              = "auth:login:sms:"
	auth_login_sms_last_time_key    = "auth:login:sms:last:time:"
	auth_bind_phone_key             = "auth:bind:phone:"
	auth_bind_phone_last_time_key   = "auth:bind:phone:last:time:"
)

// 记录手机号上一次发送注册验证码时间
func SetRegisterSmsLastTime(phone string) {
	global.Cache.SetString(auth_register_sms_last_time_key+phone, time.Now().Format(time.DateTime), cache.NoExpiration)
}

// 获取手机号上一次发送注册验证码时间
func GetRegisterSmsLastTime(phone string) time.Time {
	value := global.Cache.GetString(auth_register_sms_last_time_key + phone)
	if value == "" {
		return time.Time{}
	}
	location, _ := time.ParseInLocation(time.DateTime, value, time.Local)
	return location
}

func SetRegisterSmsCode(key string, value string, duration time.Duration) {
	global.Cache.SetString(auth_register_sms_key+key, value, duration)
}

func GetRegisterSmsCode(key string, remove bool) string {
	defer func() {
		if remove {
			global.Cache.Del(auth_register_sms_key + key)
		}
	}()
	return global.Cache.GetString(auth_register_sms_key + key)
}

// 记录手机号上一次发送登录验证码时间
func SetLoginSmsLastTime(phone string) {
	global.Cache.SetString(auth_login_sms_last_time_key+phone, time.Now().Format(time.DateTime), cache.NoExpiration)
}

// 获取手机号上一次发送登录验证码时间
func GetLoginSmsLastTime(phone string) time.Time {
	value := global.Cache.GetString(auth_login_sms_last_time_key + phone)
	if value == "" {
		return time.Time{}
	}
	location, _ := time.ParseInLocation(time.DateTime, value, time.Local)
	return location
}

func SetLoginSmsCode(key string, value string, duration time.Duration) {
	global.Cache.SetString(auth_login_sms_key+key, value, duration)
}

func GetLoginSmsCode(key string, remove bool) string {
	defer func() {
		if remove {
			global.Cache.Del(auth_login_sms_key + key)
		}
	}()
	return global.Cache.GetString(auth_login_sms_key + key)
}

// 记录用户上一次发送绑定手机号验证码时间
func SetBindPhoneLastTime(code string) {
	global.Cache.SetString(auth_bind_phone_last_time_key+code, time.Now().Format(time.DateTime), cache.NoExpiration)
}

// 获取用户上一次发送绑定手机号验证码时间
func GetBindPhoneLastTime(code string) time.Time {
	value := global.Cache.GetString(auth_bind_phone_last_time_key + code)
	if value == "" {
		return time.Time{}
	}
	location, _ := time.ParseInLocation(time.DateTime, value, time.Local)
	return location
}

func SetBindPhoneCode(key string, value string, duration time.Duration) {
	global.Cache.SetString(auth_bind_phone_key+key, value, duration)
}

func GetBindPhoneCode(key string, remove bool) string {
	defer func() {
		if remove {
			global.Cache.Del(auth_bind_phone_key + key)
		}
	}()
	return global.Cache.GetString(auth_bind_phone_key + key)
}
