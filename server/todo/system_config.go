package todo

import (
	"server/model"
	"server/repository"
	"server/repository/cache"
)

func systemConfig() {
	db, _, _ := repository.Get("")
	for _, item := range model.GenerateSystemConfigBase(
		"GOSTC",
		"https://oss.sian.one/static/master/325ebdbe993146e08f9a7aa5b8e59d02.png",
		"https://gost.sian.one",
		"",
		"2",
		"",
		"2",
		"2",
		"2",
		"2",
		1,
		5,
	) {
		_ = db.SystemConfig.Create(item)
	}
	for _, item := range model.GenerateSystemConfigGost(model.SystemConfigGost{
		Version:          "v1.0.0",
		Logger:           "1",
		FuncWeb:          "1",
		FuncForward:      "1",
		FuncTunnel:       "1",
		FuncP2P:          "1",
		FuncProxy:        "1",
		FuncNode:         "1",
		Custom404Page:    "",
		DailyLimitEnable: "2",
		DailyLimitGB:     model.DAILY_LIMIT_DEFAULT_GB,
		DailyLimitMbps:   model.DAILY_LIMIT_DEFAULT_MBPS,
	}) {
		_ = db.SystemConfig.Create(item)
	}

	for _, item := range model.GenerateSystemConfigEmail(
		"2",
		"管理员",
		"",
		"",
		"",
		"",
		"您正在进行重置密码操作，请勿将验证码告诉他人，验证码：{{CODE}}(5分钟有效)，发件时间：{{DATETIME}}",
	) {
		_ = db.SystemConfig.Create(item)
	}

	for _, item := range model.GenerateSystemConfigSms(
		"2",
		"",
	) {
		_ = db.SystemConfig.Create(item)
	}

	for _, item := range model.GenerateSystemConfigDownload(nil) {
		_ = db.SystemConfig.Create(item)
	}

	configs, _ := db.SystemConfig.Find()
	baseConfig := model.GetSystemConfigBase(configs)
	cache.SetSystemConfigBase(baseConfig)
	gostConfig := model.GetSystemConfigGost(configs)
	cache.SetSystemConfigGost(gostConfig)
	emailConfig := model.GetSystemConfigEmail(configs)
	cache.SetSystemConfigEmail(emailConfig)
	smsConfig := model.GetSystemConfigSms(configs)
	cache.SetSystemConfigSms(smsConfig)
	downloadConfig := model.GetSystemConfigDownload(configs)
	cache.SetSystemConfigDownload(downloadConfig)
}
