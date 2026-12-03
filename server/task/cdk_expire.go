package task

import (
	"go.uber.org/zap"
	"server/model"
	"server/repository"
	"server/repository/cache"
	"time"
)

// cdkExpire 限时用户组到期后回落到「到期回落组」(SystemUser.PrevGroupCode)：
// 该字段由卡密/套餐发放时自动记录升级前的永久组，管理员也可在修改用户时编辑。
// 为空时回落到平台默认免费组(注册默认用户组 RegisterGroupCode，校验存在)，避免无原组用户到期变"不限制"。
// 到期后限额 = 回落组基线 + 用户级持久限额覆盖(SystemUserQuota)，无需一次性交换。
func cdkExpire() {
	now := time.Now().Unix()
	db, _, log := repository.Get("")
	var cfg model.SystemConfigBase
	cache.GetSystemConfigBase(&cfg)
	users, _ := db.SystemUser.Where(
		db.SystemUser.GroupExpAt.Gt(0),
		db.SystemUser.GroupExpAt.Lte(now),
	).Find()
	for _, user := range users {
		targetGroup := user.PrevGroupCode
		if targetGroup == "" && cfg.RegisterGroupCode != "" {
			if g, _ := db.SystemUserGroup.Where(db.SystemUserGroup.Code.Eq(cfg.RegisterGroupCode)).First(); g != nil {
				targetGroup = cfg.RegisterGroupCode
			}
		}
		user.GroupCode = targetGroup
		user.GroupExpAt = 0
		user.PrevGroupCode = ""
		if err := db.SystemUser.Save(user); err != nil {
			log.Error("用户组到期回落失败", zap.String("account", user.Account), zap.Error(err))
			continue
		}
		cache.DelUserGroupLimit(user.Code)
	}
}
