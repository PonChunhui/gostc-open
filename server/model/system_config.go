package model

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

const (
	SYSTEM_CONFIG_KIND_BASE     = "SystemConfigBase"     // 基础配置
	SYSTEM_CONFIG_KIND_GOST     = "SystemConfigGost"     // Gost配置
	SYSTEM_CONFIG_KIND_EMAIL    = "SystemConfigEmail"    // 邮件配置
	SYSTEM_CONFIG_KIND_SMS      = "SystemConfigSms"      // 短信配置
	SYSTEM_CONFIG_KIND_DOWNLOAD = "SystemConfigDownload" // 客户端下载配置
)

type SystemConfig struct {
	Kind  string `gorm:"column:kind;size:100;uniqueIndex:system_config_uidx"`
	Key   string `gorm:"column:key;size:100;uniqueIndex:system_config_uidx"`
	Value string `gorm:"column:value"`
}

type SystemConfigBase struct {
	Title               string `json:"title"`
	Favicon             string `json:"favicon"`
	BaseUrl             string `json:"baseUrl"`
	ApiKey              string `json:"apiKey"`
	Register            string `json:"register"`
	RegisterGroupCode   string `json:"registerGroupCode"`
	RegisterEmailVerify string `json:"registerEmailVerify"` // 注册是否必须邮箱验证 1开启 2关闭
	RegisterSmsVerify   string `json:"registerSmsVerify"`   // 注册是否必须短信验证 1开启 2关闭
	LoginSmsVerify      string `json:"loginSmsVerify"`      // 是否启用短信验证码登录 1开启 2关闭
	CheckIn             string `json:"checkIn"`
	CheckInStart        int    `json:"checkInStart"`
	CheckInEnd          int    `json:"checkInEnd"`
}

func GetSystemConfigBase(list []*SystemConfig) (result SystemConfigBase) {
	for _, item := range list {
		if item.Kind != SYSTEM_CONFIG_KIND_BASE {
			continue
		}
		switch item.Key {
		case "title":
			result.Title = item.Value
		case "favicon":
			result.Favicon = item.Value
		case "baseUrl":
			result.BaseUrl = item.Value
		case "apiKey":
			result.ApiKey = item.Value
		case "register":
			result.Register = item.Value
		case "registerGroupCode":
			result.RegisterGroupCode = item.Value
		case "registerEmailVerify":
			result.RegisterEmailVerify = item.Value
		case "registerSmsVerify":
			result.RegisterSmsVerify = item.Value
		case "loginSmsVerify":
			result.LoginSmsVerify = item.Value
		case "checkIn":
			result.CheckIn = item.Value
		case "checkInStart":
			result.CheckInStart, _ = strconv.Atoi(item.Value)
		case "checkInEnd":
			result.CheckInEnd, _ = strconv.Atoi(item.Value)
		}
	}
	return result
}

func GenerateSystemConfigBase(title, favicon, baseUrl, apiKey, register, registerGroupCode, registerEmailVerify, registerSmsVerify, loginSmsVerify, checkIn string, checkInStart, checkInEnd int) []*SystemConfig {
	return []*SystemConfig{
		{Kind: SYSTEM_CONFIG_KIND_BASE, Key: "title", Value: title},
		{Kind: SYSTEM_CONFIG_KIND_BASE, Key: "favicon", Value: favicon},
		{Kind: SYSTEM_CONFIG_KIND_BASE, Key: "baseUrl", Value: baseUrl},
		{Kind: SYSTEM_CONFIG_KIND_BASE, Key: "apiKey", Value: apiKey},
		{Kind: SYSTEM_CONFIG_KIND_BASE, Key: "register", Value: register},
		{Kind: SYSTEM_CONFIG_KIND_BASE, Key: "registerGroupCode", Value: registerGroupCode},
		{Kind: SYSTEM_CONFIG_KIND_BASE, Key: "registerEmailVerify", Value: registerEmailVerify},
		{Kind: SYSTEM_CONFIG_KIND_BASE, Key: "registerSmsVerify", Value: registerSmsVerify},
		{Kind: SYSTEM_CONFIG_KIND_BASE, Key: "loginSmsVerify", Value: loginSmsVerify},
		{Kind: SYSTEM_CONFIG_KIND_BASE, Key: "checkIn", Value: checkIn},
		{Kind: SYSTEM_CONFIG_KIND_BASE, Key: "checkInStart", Value: strconv.Itoa(checkInStart)},
		{Kind: SYSTEM_CONFIG_KIND_BASE, Key: "checkInEnd", Value: strconv.Itoa(checkInEnd)},
	}
}

type SystemConfigGost struct {
	Version string `json:"version"`
	Logger  string `json:"logger"`

	// 功能菜单
	FuncWeb     string `json:"funcWeb"`
	FuncForward string `json:"funcForward"`
	FuncTunnel  string `json:"funcTunnel"`
	FuncP2P     string `json:"funcP2P"`
	FuncProxy   string `json:"funcProxy"`
	FuncNode    string `json:"funcNode"`

	Custom404Page string `json:"custom404Page"` // 自定义404页面HTML（空=frp默认页），下发节点frps

	// 全局限速策略：每位用户当日流量达到阈值后，其平台托管节点上的隧道限速到设定速率，次日0点恢复。
	DailyLimitEnable string `json:"dailyLimitEnable"` // 1启用 2关闭
	DailyLimitGB     int    `json:"dailyLimitGB"`     // 每用户每日流量阈值(GB)
	DailyLimitMbps   int    `json:"dailyLimitMbps"`   // 超限后限速速率(Mbps)
}

// 全局限速策略缺省值（老库无对应 key 时按此归一化）。
const (
	DAILY_LIMIT_DEFAULT_GB   = 50
	DAILY_LIMIT_DEFAULT_MBPS = 1
)

func GenerateSystemConfigGost(cfg SystemConfigGost) []*SystemConfig {
	return []*SystemConfig{
		{Kind: SYSTEM_CONFIG_KIND_GOST, Key: "version", Value: cfg.Version},
		{Kind: SYSTEM_CONFIG_KIND_GOST, Key: "logger", Value: cfg.Logger},
		{Kind: SYSTEM_CONFIG_KIND_GOST, Key: "funcWeb", Value: cfg.FuncWeb},
		{Kind: SYSTEM_CONFIG_KIND_GOST, Key: "funcForward", Value: cfg.FuncForward},
		{Kind: SYSTEM_CONFIG_KIND_GOST, Key: "funcTunnel", Value: cfg.FuncTunnel},
		{Kind: SYSTEM_CONFIG_KIND_GOST, Key: "funcP2P", Value: cfg.FuncP2P},
		{Kind: SYSTEM_CONFIG_KIND_GOST, Key: "funcProxy", Value: cfg.FuncProxy},
		{Kind: SYSTEM_CONFIG_KIND_GOST, Key: "funcNode", Value: cfg.FuncNode},
		{Kind: SYSTEM_CONFIG_KIND_GOST, Key: "custom404Page", Value: cfg.Custom404Page},
		{Kind: SYSTEM_CONFIG_KIND_GOST, Key: "dailyLimitEnable", Value: cfg.DailyLimitEnable},
		{Kind: SYSTEM_CONFIG_KIND_GOST, Key: "dailyLimitGB", Value: strconv.Itoa(cfg.DailyLimitGB)},
		{Kind: SYSTEM_CONFIG_KIND_GOST, Key: "dailyLimitMbps", Value: strconv.Itoa(cfg.DailyLimitMbps)},
	}
}

func GetSystemConfigGost(list []*SystemConfig) (result SystemConfigGost) {
	for _, item := range list {
		if item.Kind != SYSTEM_CONFIG_KIND_GOST {
			continue
		}
		switch item.Key {
		case "version":
			result.Version = item.Value
		case "logger":
			result.Logger = item.Value
		case "funcWeb":
			result.FuncWeb = item.Value
		case "funcForward":
			result.FuncForward = item.Value
		case "funcTunnel":
			result.FuncTunnel = item.Value
		case "funcP2P":
			result.FuncP2P = item.Value
		case "funcProxy":
			result.FuncProxy = item.Value
		case "funcNode":
			result.FuncNode = item.Value
		case "custom404Page":
			result.Custom404Page = item.Value
		case "dailyLimitEnable":
			result.DailyLimitEnable = item.Value
		case "dailyLimitGB":
			result.DailyLimitGB, _ = strconv.Atoi(item.Value)
		case "dailyLimitMbps":
			result.DailyLimitMbps, _ = strconv.Atoi(item.Value)
		}
	}
	// 归一化：老库缺 key 或非法值按缺省策略展示，避免后台出现空值/0 值。
	if result.DailyLimitEnable != "1" {
		result.DailyLimitEnable = "2"
	}
	if result.DailyLimitGB <= 0 {
		result.DailyLimitGB = DAILY_LIMIT_DEFAULT_GB
	}
	if result.DailyLimitMbps <= 0 {
		result.DailyLimitMbps = DAILY_LIMIT_DEFAULT_MBPS
	}
	return result
}

type SystemConfigEmail struct {
	Enable   string `json:"enable"` // 是否启用邮件服务
	NickName string `json:"nickName"`
	Host     string `json:"host"`
	Port     string `json:"port"`
	User     string `json:"user"`
	Pwd      string `json:"pwd"`

	ResetPwdTpl string `json:"resetPwdTpl"` // 重置密码邮件模板
}

func (cfg SystemConfigEmail) GenerateUserBindEmailTpl(code string, now time.Time) string {
	tpl := "您正在进行绑定邮箱操作，请勿将验证码告诉他人，验证码：{{CODE}}(5分钟有效)，发件时间：{{DATETIME}}"
	result := strings.ReplaceAll(tpl, "{{CODE}}", code)
	result = strings.ReplaceAll(result, "{{DATETIME}}", now.Format(time.DateTime))
	return result
}

func (cfg SystemConfigEmail) GenerateRegisterEmailTpl(code string, now time.Time) string {
	tpl := "您正在进行注册账号操作，请勿将验证码告诉他人，验证码：{{CODE}}(5分钟有效)，发件时间：{{DATETIME}}"
	result := strings.ReplaceAll(tpl, "{{CODE}}", code)
	result = strings.ReplaceAll(result, "{{DATETIME}}", now.Format(time.DateTime))
	return result
}

func (cfg SystemConfigEmail) GenerateResetPwdTpl(code string, now time.Time) string {
	result := strings.ReplaceAll(cfg.ResetPwdTpl, "{{CODE}}", code)
	result = strings.ReplaceAll(result, "{{DATETIME}}", now.Format(time.DateTime))
	return result
}

func (cfg SystemConfigEmail) GenerateResetPwdResultTpl(account, password string, now time.Time) string {
	tpl := "重置密码成功，您的账号：{{ACCOUNT}}，您的新密码：{{PASSWORD}}，发件时间：{{DATETIME}}"
	result := strings.ReplaceAll(tpl, "{{PASSWORD}}", password)
	result = strings.ReplaceAll(result, "{{ACCOUNT}}", account)
	result = strings.ReplaceAll(result, "{{DATETIME}}", now.Format(time.DateTime))
	return result
}

func GenerateSystemConfigEmail(enable, nickName, host, port, user, pwd, resetPwdTpl string) []*SystemConfig {
	return []*SystemConfig{
		{Kind: SYSTEM_CONFIG_KIND_EMAIL, Key: "enable", Value: enable},
		{Kind: SYSTEM_CONFIG_KIND_EMAIL, Key: "nickName", Value: nickName},
		{Kind: SYSTEM_CONFIG_KIND_EMAIL, Key: "host", Value: host},
		{Kind: SYSTEM_CONFIG_KIND_EMAIL, Key: "port", Value: port},
		{Kind: SYSTEM_CONFIG_KIND_EMAIL, Key: "user", Value: user},
		{Kind: SYSTEM_CONFIG_KIND_EMAIL, Key: "pwd", Value: pwd},
		{Kind: SYSTEM_CONFIG_KIND_EMAIL, Key: "resetPwdTpl", Value: resetPwdTpl},
	}
}

func GetSystemConfigEmail(list []*SystemConfig) (result SystemConfigEmail) {
	for _, item := range list {
		if item.Kind != SYSTEM_CONFIG_KIND_EMAIL {
			continue
		}
		switch item.Key {
		case "enable":
			result.Enable = item.Value
		case "nickName":
			result.NickName = item.Value
		case "host":
			result.Host = item.Value
		case "port":
			result.Port = item.Value
		case "user":
			result.User = item.Value
		case "pwd":
			result.Pwd = item.Value
		case "resetPwdTpl":
			result.ResetPwdTpl = item.Value
		}
	}
	return result
}

// SystemConfigSms 短信服务配置（spug推送平台）
type SystemConfigSms struct {
	Enable string `json:"enable"` // 是否启用短信服务 1开启 2关闭
	Token  string `json:"token"`  // spug推送Token
}

func GenerateSystemConfigSms(enable, token string) []*SystemConfig {
	return []*SystemConfig{
		{Kind: SYSTEM_CONFIG_KIND_SMS, Key: "enable", Value: enable},
		{Kind: SYSTEM_CONFIG_KIND_SMS, Key: "token", Value: token},
	}
}

func GetSystemConfigSms(list []*SystemConfig) (result SystemConfigSms) {
	for _, item := range list {
		if item.Kind != SYSTEM_CONFIG_KIND_SMS {
			continue
		}
		switch item.Key {
		case "enable":
			result.Enable = item.Value
		case "token":
			result.Token = item.Value
		}
	}
	return result
}

// DownloadItem 客户端下载条目：配置外链后下载页直跳外部存储（如OSS），未配外链则走服务器本地下载兜底
type DownloadItem struct {
	Name string `json:"name"` // 文件名（建议与安装包一致，用于自动识别平台/类型描述）
	Url  string `json:"url"`  // 完整外链URL（可空，空则走本地兜底）
	Size int64  `json:"size"` // 字节大小（可选，0=未知；管理端以MB填写，前端换算）
	Desc string `json:"desc"` // 安装包说明（可选，空则下载页按文件名自动生成描述）
}

type SystemConfigDownload struct {
	List []DownloadItem `json:"list"`
}

func GetSystemConfigDownload(list []*SystemConfig) (result SystemConfigDownload) {
	for _, item := range list {
		if item.Kind != SYSTEM_CONFIG_KIND_DOWNLOAD || item.Key != "list" {
			continue
		}
		var items []DownloadItem
		if err := json.Unmarshal([]byte(item.Value), &items); err == nil {
			result.List = items
		}
	}
	return result
}

func GenerateSystemConfigDownload(items []DownloadItem) []*SystemConfig {
	value, _ := json.Marshal(items)
	return []*SystemConfig{
		{Kind: SYSTEM_CONFIG_KIND_DOWNLOAD, Key: "list", Value: string(value)},
	}
}
