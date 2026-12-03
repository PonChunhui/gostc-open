package cache

import (
	"github.com/patrickmn/go-cache"
	"server/global"
	"server/model"
)

const (
	system_config_base_key     = "system:config:base"
	system_config_gost_key     = "system:config:gost"
	system_config_email_key    = "system:config:email"
	system_config_sms_key      = "system:config:sms"
	system_config_download_key = "system:config:download"
)

func SetSystemConfigBase(cfg model.SystemConfigBase) {
	global.Cache.SetStruct(system_config_base_key, cfg, cache.NoExpiration)
}

func GetSystemConfigBase(cfg *model.SystemConfigBase) {
	_ = global.Cache.GetStruct(system_config_base_key, cfg)
}

func SetSystemConfigGost(cfg model.SystemConfigGost) {
	global.Cache.SetStruct(system_config_gost_key, cfg, cache.NoExpiration)
}

func GetSystemConfigGost(cfg *model.SystemConfigGost) {
	_ = global.Cache.GetStruct(system_config_gost_key, cfg)
}

func SetSystemConfigEmail(cfg model.SystemConfigEmail) {
	global.Cache.SetStruct(system_config_email_key, cfg, cache.NoExpiration)
}

func GetSystemConfigEmail(cfg *model.SystemConfigEmail) {
	_ = global.Cache.GetStruct(system_config_email_key, cfg)
}

func SetSystemConfigSms(cfg model.SystemConfigSms) {
	global.Cache.SetStruct(system_config_sms_key, cfg, cache.NoExpiration)
}

func GetSystemConfigSms(cfg *model.SystemConfigSms) {
	_ = global.Cache.GetStruct(system_config_sms_key, cfg)
}

func SetSystemConfigDownload(cfg model.SystemConfigDownload) {
	global.Cache.SetStruct(system_config_download_key, cfg, cache.NoExpiration)
}

func GetSystemConfigDownload(cfg *model.SystemConfigDownload) {
	_ = global.Cache.GetStruct(system_config_download_key, cfg)
}
