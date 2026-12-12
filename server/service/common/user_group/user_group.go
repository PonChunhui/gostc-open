// Package user_group 用户组限制：按组控制可用节点/套餐、隧道数量上限、每月流量上限。
// 与套餐流量包(tunnel_quota)、节点流量独立叠加，连接须全部通过。
package user_group

import (
	"errors"
	"server/model"
	"server/repository"
	"server/repository/cache"
	"server/repository/query"
	"time"
)

// Load 直查数据库返回用户生效配额：用户组基线 + 用户级覆盖(SystemUserQuota)合并后的副本。
// 管理员返回 nil(=不限制)；无组且无有效覆盖返回 nil；无组但有显式覆盖返回合成组(Name=自定义配额)。
// 合并点集中于此，创建隧道/节点列表/仪表盘/FRP 钩子等全部调用方零改动自动生效。
func Load(db *query.Query, userCode string) *model.SystemUserGroup {
	user, err := db.SystemUser.Where(db.SystemUser.Code.Eq(userCode)).First()
	if err != nil || user == nil {
		return nil
	}
	if user.Admin == model.SYSTEM_IS_ADMIN {
		return nil
	}
	var group *model.SystemUserGroup
	if user.GroupCode != "" {
		group, _ = db.SystemUserGroup.Where(db.SystemUserGroup.Code.Eq(user.GroupCode)).First()
	}
	quota, _ := db.SystemUserQuota.Where(db.SystemUserQuota.UserCode.Eq(userCode)).First()
	return mergeQuota(group, quota)
}

// mergeQuota 将用户级覆盖叠加到组基线，返回合并副本(不修改入参)。
// 数值三态：-1=继承组，0=无限制，>0=显式上限；白名单：空=继承组，*=全部，否则逗号分隔覆盖。
func mergeQuota(group *model.SystemUserGroup, quota *model.SystemUserQuota) *model.SystemUserGroup {
	if quota == nil {
		return group
	}
	var merged model.SystemUserGroup
	if group != nil {
		merged = *group
	} else {
		merged.Name = "自定义配额"
	}
	if quota.TunnelLimit != model.QUOTA_INHERIT {
		merged.TunnelLimit = quota.TunnelLimit
	}
	if quota.MonthTraffic != model.QUOTA_INHERIT {
		merged.MonthTraffic = quota.MonthTraffic
	}
	if quota.NodeCodes != "" {
		if quota.NodeCodes == "*" {
			merged.NodeCodes = ""
		} else {
			merged.NodeCodes = quota.NodeCodes
		}
	}
	if quota.ConfigCodes != "" {
		if quota.ConfigCodes == "*" {
			merged.ConfigCodes = ""
		} else {
			merged.ConfigCodes = quota.ConfigCodes
		}
	}
	// 无组且合并后仍完全无限制 → 视为无覆盖。
	if group == nil && merged.TunnelLimit <= 0 && merged.MonthTraffic <= 0 && merged.NodeCodes == "" && merged.ConfigCodes == "" {
		return nil
	}
	return &merged
}

// AllowNode 节点白名单：组为 nil 或白名单为空表示全部允许。
func AllowNode(group *model.SystemUserGroup, nodeCode string) bool {
	if group == nil {
		return true
	}
	codes := group.GetNodeCodes()
	if len(codes) == 0 {
		return true
	}
	for _, code := range codes {
		if code == nodeCode {
			return true
		}
	}
	return false
}

// AllowConfig 套餐白名单：组为 nil 或白名单为空表示全部允许。
func AllowConfig(group *model.SystemUserGroup, configCode string) bool {
	if group == nil {
		return true
	}
	codes := group.GetConfigCodes()
	if len(codes) == 0 {
		return true
	}
	for _, code := range codes {
		if code == configCode {
			return true
		}
	}
	return false
}

// TunnelCount 统计用户全部 5 类隧道数量合计。
func TunnelCount(db *query.Query, userCode string) (total int64) {
	tunnel, _ := db.GostClientTunnel.Where(db.GostClientTunnel.UserCode.Eq(userCode)).Count()
	forward, _ := db.GostClientForward.Where(db.GostClientForward.UserCode.Eq(userCode)).Count()
	host, _ := db.GostClientHost.Where(db.GostClientHost.UserCode.Eq(userCode)).Count()
	proxy, _ := db.GostClientProxy.Where(db.GostClientProxy.UserCode.Eq(userCode)).Count()
	p2p, _ := db.GostClientP2P.Where(db.GostClientP2P.UserCode.Eq(userCode)).Count()
	return tunnel + forward + host + proxy + p2p
}

// MonthUsedBytes 用户近30天滚动已用流量。
// MONTH_DATEONLY_LIST 已含今日，与仪表盘/用户管理页口径一致，不再额外叠加今日。
func MonthUsedBytes(userCode string) int64 {
	obs := cache.GetUserObsDateRange(cache.MONTH_DATEONLY_LIST, userCode)
	return obs.InputBytes + obs.OutputBytes
}

// MonthExhausted 判断用户月流量配额是否用尽(limitGB 单位 GB，0=无限制)。
func MonthExhausted(userCode string, limitGB int) bool {
	if limitGB <= 0 {
		return false
	}
	return MonthUsedBytes(userCode) >= int64(limitGB)*1024*1024*1024
}

// VerifyCreate 创建隧道前校验用户组限制：节点/套餐白名单(自建节点豁免)+隧道数量+月流量。
func VerifyCreate(tx *query.Query, userCode, nodeCode, configCode string) error {
	group := Load(tx, userCode)
	if group == nil {
		return nil
	}
	// 用户自建节点豁免节点/套餐白名单，但仍计隧道数量与月流量。
	selfBound, _ := tx.GostNodeBind.Where(
		tx.GostNodeBind.NodeCode.Eq(nodeCode),
		tx.GostNodeBind.UserCode.Eq(userCode),
	).Count()
	if selfBound == 0 {
		if !AllowNode(group, nodeCode) {
			return errors.New("当前用户组不允许使用该节点")
		}
		if !AllowConfig(group, configCode) {
			return errors.New("当前用户组不允许使用该套餐")
		}
	}
	if group.TunnelLimit > 0 && TunnelCount(tx, userCode) >= int64(group.TunnelLimit) {
		return errors.New("隧道数量已达上限")
	}
	if group.MonthTraffic > 0 && MonthExhausted(userCode, group.MonthTraffic) {
		return errors.New("本月流量已用完")
	}
	return nil
}

// LimitsCached 供 FRP 连接钩子使用，60s 缓存避免每连接查库；管理员/无组返回零值(=不限制)。
func LimitsCached(userCode string) cache.UserGroupLimit {
	if limit, found := cache.GetUserGroupLimit(userCode); found {
		return limit
	}
	db, _, _ := repository.Get("")
	var limit cache.UserGroupLimit
	if group := Load(db, userCode); group != nil {
		limit.MonthTraffic = group.MonthTraffic
		limit.TunnelLimit = group.TunnelLimit
	}
	cache.SetUserGroupLimit(userCode, limit)
	return limit
}

// ApplyGrant 将发放的用户组应用到用户（纯函数，便于单测；CDK 兑换与套餐订单结算共用）：
//  1. 已是目标组且永久(GroupExpAt==0) → 保持不变；
//  2. 永久卡(days==0) → 升级为目标组，永久有效；
//  3. 已是目标组且未到期 → 在原到期时间上续期；
//  4. 其他 → 记录回落基准组（当前组永久则以它为基准；当前组本身限时则保留既有基准，防链式升级丢失原免费组），升级为目标组并设置到期时间。
//
// 到期回落由 task/cdk_expire.go 承担；调用方保存用户后应失效限额缓存 cache.DelUserGroupLimit。
func ApplyGrant(user *model.SystemUser, groupCode string, days int, now time.Time) {
	if user.GroupCode == groupCode && user.GroupExpAt == 0 {
		return
	}
	if days == 0 {
		user.GroupCode = groupCode
		user.GroupExpAt = 0
		user.PrevGroupCode = ""
		return
	}
	if user.GroupCode == groupCode && user.GroupExpAt > now.Unix() {
		user.GroupExpAt += int64(days) * 86400
		return
	}
	if user.GroupExpAt > 0 {
		// 当前组本身是限时组（链式升级 / 同组已过期重发）：保留既有回落基准组，避免丢失最初的免费组。
	} else {
		// 当前组是永久组：它成为到期回落基准。
		user.PrevGroupCode = user.GroupCode
	}
	user.GroupCode = groupCode
	user.GroupExpAt = now.Unix() + int64(days)*86400
}
