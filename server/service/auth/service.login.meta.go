package service

import (
	"time"

	"go.uber.org/zap"
	"server/global"
	"server/model"
	"server/repository"
)

// recordLoginMeta 记录一次成功登录：把原“最近登录”顺延为“上次登录”，再写入本次的时间/IP/设备。
// 使用 UpdateColumns 精确更新指定列，避免触发 UpdatedAt 把账号“更新时间”刷成登录时间。
func recordLoginMeta(user *model.SystemUser, ip, ua string) {
	if user == nil || user.Code == "" {
		return
	}
	// User-Agent 列宽 500，超长按字符截断，避免极端 UA 导致写库失败。
	if runes := []rune(ua); len(runes) > 500 {
		ua = string(runes[:500])
	}
	db, _, _ := repository.Get("")
	if err := db.SystemUser.UnderlyingDB().Model(&model.SystemUser{}).
		Where("code = ?", user.Code).
		UpdateColumns(map[string]interface{}{
			"login_at":      time.Now().Unix(),
			"login_ip":      ip,
			"login_ua":      ua,
			"prev_login_at": user.LoginAt,
			"prev_login_ip": user.LoginIP,
		}).Error; err != nil {
		global.Logger.Warn("记录登录信息失败", zap.String("account", user.Account), zap.Error(err))
	}
}
