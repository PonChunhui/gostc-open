package cache

import (
	"github.com/patrickmn/go-cache"
	"server/global"
	"time"
)

const (
	auth_register_email_key           = "auth:register:email:"
	auth_register_email_last_time_key = "auth:register:email:last:time:"
)

// 记录邮箱上一次发送注册验证码时间
func SetRegisterEmailLastTime(code string) {
	global.Cache.SetString(auth_register_email_last_time_key+code, time.Now().Format(time.DateTime), cache.NoExpiration)
}

// 获取邮箱上一次发送注册验证码时间
func GetRegisterEmailLastTime(code string) time.Time {
	value := global.Cache.GetString(auth_register_email_last_time_key + code)
	if value == "" {
		return time.Time{}
	}
	location, _ := time.ParseInLocation(time.DateTime, value, time.Local)
	return location
}

func SetRegisterEmailCode(key string, value string, duration time.Duration) {
	global.Cache.SetString(auth_register_email_key+key, value, duration)
}

func GetRegisterEmailCode(key string, remove bool) string {
	defer func() {
		if remove {
			global.Cache.Del(auth_register_email_key + key)
		}
	}()
	return global.Cache.GetString(auth_register_email_key + key)
}
