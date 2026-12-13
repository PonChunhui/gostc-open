// Package user_group 会员权益：按会员套餐控制可用节点、隧道数量上限、每月流量上限、速率/连接限制。
// 订阅制混合快照：商业条款（隧道数/月流量/限速）购买时快照锁定本周期；节点白名单实时读组。
// 与隧道流量包(tunnel_quota)、节点流量独立叠加，连接须全部通过。
package user_group

import (
	"errors"
	"time"

	"github.com/shopspring/decimal"
	"gorm.io/gen/field"
	"server/model"
	"server/repository"
	"server/repository/cache"
	"server/repository/query"
)

// PermanentExpAt 永久会员隧道的到期时间哨兵值（2100-01-01 UTC），供 FRP 钩子/清理任务按时间判断。
const PermanentExpAt int64 = 4102444800

// Load 直查数据库返回用户生效配额，优先级：管理员用户级覆盖 > 会员权益快照 > 组基线。
// 管理员返回 nil(=不限制)；无组且无快照且无有效覆盖返回 nil。
// 快照只覆盖商业条款（隧道数/月流量/限速四项）；节点白名单始终来自组（运营条款实时）。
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
	// 有效快照（未到期）覆盖商业条款；到期懒失效，自动回落组基线。
	if snap, _ := db.SystemUserMembership.Where(db.SystemUserMembership.UserCode.Eq(userCode)).First(); snap != nil &&
		(snap.ExpAt == 0 || snap.ExpAt > time.Now().Unix()) {
		var base model.SystemUserGroup
		if group != nil {
			base = *group
		}
		base.TunnelLimit = snap.TunnelLimit
		base.MonthTraffic = snap.MonthTraffic
		base.Limiter = snap.Limiter
		base.RLimiter = snap.RLimiter
		base.ConnRate = snap.ConnRate
		base.CLimiter = snap.CLimiter
		group = &base
	}
	quota, _ := db.SystemUserQuota.Where(db.SystemUserQuota.UserCode.Eq(userCode)).First()
	merged := mergeQuota(group, quota)
	// 流量包叠加：未到期包 GB 合计加到月流量额度（0=不限时包无意义）。
	if merged != nil && merged.MonthTraffic > 0 {
		if gb := ActivePackGB(db, userCode); gb > 0 {
			copy := *merged
			copy.MonthTraffic += gb
			merged = &copy
		}
	}
	return merged
}

// ActivePackGB 用户未到期流量包 GB 合计。
func ActivePackGB(db *query.Query, userCode string) int {
	packs, _ := db.SystemTrafficPack.Where(
		db.SystemTrafficPack.UserCode.Eq(userCode),
		db.SystemTrafficPack.ExpAt.Gt(time.Now().Unix()),
	).Find()
	var gb int
	for _, p := range packs {
		gb += p.GB
	}
	return gb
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

// VerifyCreate 创建隧道前校验会员权益：节点白名单(自建节点豁免)+隧道数量+月流量。
// 订阅制：配额内隧道含在会员里，不再校验套餐白名单、不按隧道扣费。
func VerifyCreate(tx *query.Query, userCode, nodeCode string) error {
	group := Load(tx, userCode)
	if group == nil {
		return nil
	}
	// 用户自建节点豁免节点白名单，但仍计隧道数量与月流量。
	selfBound, _ := tx.GostNodeBind.Where(
		tx.GostNodeBind.NodeCode.Eq(nodeCode),
		tx.GostNodeBind.UserCode.Eq(userCode),
	).Count()
	if selfBound == 0 {
		if !AllowNode(group, nodeCode) {
			return errors.New("当前会员套餐不允许使用该节点")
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

// GrantMembership 统一会员授予入口（现金结算/积分购买/CDK 共用，事务内调用）：
//  1. ApplyGrant 语义（同组续期叠加/升级记录回落基准/永久卡）；
//  2. 按套餐当前商业条款写用户权益快照（续期=重快照，升级=替换）；
//  3. 同步该用户零价订阅隧道的 ExpAt 与新会员到期一致（永久=PermanentExpAt），并刷新 FRP 缓存。
//
// 调用方提交事务后应失效限额缓存 cache.DelUserGroupLimit(user.Code)。
func GrantMembership(tx *query.Query, user *model.SystemUser, groupCode string, days int, tierCode, orderCode, source string) error {
	group, _ := tx.SystemUserGroup.Where(tx.SystemUserGroup.Code.Eq(groupCode)).First()
	if group == nil {
		return errors.New("会员套餐不存在")
	}
	ApplyGrant(user, groupCode, days, time.Now())
	if err := tx.SystemUser.Save(user); err != nil {
		return errors.New("会员授予失败")
	}
	fields := []field.AssignExpr{
		tx.SystemUserMembership.PlanCode.Value(groupCode),
		tx.SystemUserMembership.PlanName.Value(group.Name),
		tx.SystemUserMembership.TierCode.Value(tierCode),
		tx.SystemUserMembership.TunnelLimit.Value(group.TunnelLimit),
		tx.SystemUserMembership.MonthTraffic.Value(group.MonthTraffic),
		tx.SystemUserMembership.Limiter.Value(group.Limiter),
		tx.SystemUserMembership.RLimiter.Value(group.RLimiter),
		tx.SystemUserMembership.ConnRate.Value(group.ConnRate),
		tx.SystemUserMembership.CLimiter.Value(group.CLimiter),
		tx.SystemUserMembership.ExpAt.Value(user.GroupExpAt),
		tx.SystemUserMembership.OrderCode.Value(orderCode),
		tx.SystemUserMembership.Source.Value(source),
	}
	existing, _ := tx.SystemUserMembership.Where(tx.SystemUserMembership.UserCode.Eq(user.Code)).First()
	if existing == nil {
		snap := &model.SystemUserMembership{
			UserCode: user.Code, PlanCode: groupCode, PlanName: group.Name, TierCode: tierCode,
			TunnelLimit: group.TunnelLimit, MonthTraffic: group.MonthTraffic,
			Limiter: group.Limiter, RLimiter: group.RLimiter, ConnRate: group.ConnRate, CLimiter: group.CLimiter,
			ExpAt: user.GroupExpAt, OrderCode: orderCode, Source: source,
		}
		if err := tx.SystemUserMembership.Create(snap); err != nil {
			return errors.New("会员快照写入失败")
		}
	} else if _, err := tx.SystemUserMembership.Where(tx.SystemUserMembership.UserCode.Eq(user.Code)).UpdateSimple(fields...); err != nil {
		return errors.New("会员快照更新失败")
	}
	tunnelExp := user.GroupExpAt
	if tunnelExp == 0 {
		tunnelExp = PermanentExpAt
	}
	syncMembershipTunnels(tx, user.Code, tunnelExp)
	return nil
}

// syncMembershipTunnels 把用户零价订阅隧道（周期/Amount=0/Cycle=0）的到期时间对齐会员到期，
// 并刷新 FRP 钩子缓存（钩子纯读缓存，必须 Set 而非 Del）。存量计费隧道不受影响。
func syncMembershipTunnels(tx *query.Query, userCode string, expAt int64) {
	zero := decimal.Zero
	hosts, _ := tx.GostClientHost.Where(tx.GostClientHost.UserCode.Eq(userCode), tx.GostClientHost.Amount.Eq(zero), tx.GostClientHost.ChargingType.Eq(model.GOST_CONFIG_CHARGING_CUCLE_DAY), tx.GostClientHost.Cycle.Eq(0)).Find()
	for _, h := range hosts {
		_, _ = tx.GostClientHost.Where(tx.GostClientHost.Code.Eq(h.Code)).UpdateSimple(tx.GostClientHost.ExpAt.Value(expAt))
		cache.SetTunnelInfo(cache.TunnelInfo{Code: h.Code, Type: model.GOST_TUNNEL_TYPE_HOST, ClientCode: h.ClientCode, UserCode: h.UserCode, NodeCode: h.NodeCode, ChargingTye: h.ChargingType, ExpAt: expAt, Limiter: h.Limiter, LimitTotal: h.LimitTotal})
	}
	forwards, _ := tx.GostClientForward.Where(tx.GostClientForward.UserCode.Eq(userCode), tx.GostClientForward.Amount.Eq(zero), tx.GostClientForward.ChargingType.Eq(model.GOST_CONFIG_CHARGING_CUCLE_DAY), tx.GostClientForward.Cycle.Eq(0)).Find()
	for _, f := range forwards {
		_, _ = tx.GostClientForward.Where(tx.GostClientForward.Code.Eq(f.Code)).UpdateSimple(tx.GostClientForward.ExpAt.Value(expAt))
		cache.SetTunnelInfo(cache.TunnelInfo{Code: f.Code, Type: model.GOST_TUNNEL_TYPE_FORWARD, ClientCode: f.ClientCode, UserCode: f.UserCode, NodeCode: f.NodeCode, ChargingTye: f.ChargingType, ExpAt: expAt, Limiter: f.Limiter, LimitTotal: f.LimitTotal})
	}
	tunnels, _ := tx.GostClientTunnel.Where(tx.GostClientTunnel.UserCode.Eq(userCode), tx.GostClientTunnel.Amount.Eq(zero), tx.GostClientTunnel.ChargingType.Eq(model.GOST_CONFIG_CHARGING_CUCLE_DAY), tx.GostClientTunnel.Cycle.Eq(0)).Find()
	for _, t := range tunnels {
		_, _ = tx.GostClientTunnel.Where(tx.GostClientTunnel.Code.Eq(t.Code)).UpdateSimple(tx.GostClientTunnel.ExpAt.Value(expAt))
		cache.SetTunnelInfo(cache.TunnelInfo{Code: t.Code, Type: model.GOST_TUNNEL_TYPE_TUNNEL, ClientCode: t.ClientCode, UserCode: t.UserCode, NodeCode: t.NodeCode, ChargingTye: t.ChargingType, ExpAt: expAt, Limiter: t.Limiter, LimitTotal: t.LimitTotal})
	}
	proxies, _ := tx.GostClientProxy.Where(tx.GostClientProxy.UserCode.Eq(userCode), tx.GostClientProxy.Amount.Eq(zero), tx.GostClientProxy.ChargingType.Eq(model.GOST_CONFIG_CHARGING_CUCLE_DAY), tx.GostClientProxy.Cycle.Eq(0)).Find()
	for _, p := range proxies {
		_, _ = tx.GostClientProxy.Where(tx.GostClientProxy.Code.Eq(p.Code)).UpdateSimple(tx.GostClientProxy.ExpAt.Value(expAt))
		cache.SetTunnelInfo(cache.TunnelInfo{Code: p.Code, Type: model.GOST_TUNNEL_TYPE_PROXY, ClientCode: p.ClientCode, UserCode: p.UserCode, NodeCode: p.NodeCode, ChargingTye: p.ChargingType, ExpAt: expAt, Limiter: p.Limiter, LimitTotal: p.LimitTotal})
	}
	p2ps, _ := tx.GostClientP2P.Where(tx.GostClientP2P.UserCode.Eq(userCode), tx.GostClientP2P.Amount.Eq(zero), tx.GostClientP2P.ChargingType.Eq(model.GOST_CONFIG_CHARGING_CUCLE_DAY), tx.GostClientP2P.Cycle.Eq(0)).Find()
	for _, p := range p2ps {
		_, _ = tx.GostClientP2P.Where(tx.GostClientP2P.Code.Eq(p.Code)).UpdateSimple(tx.GostClientP2P.ExpAt.Value(expAt))
		cache.SetTunnelInfo(cache.TunnelInfo{Code: p.Code, Type: model.GOST_TUNNEL_TYPE_P2P, ClientCode: p.ClientCode, UserCode: p.UserCode, NodeCode: p.NodeCode, ChargingTye: p.ChargingType, ExpAt: expAt, Limiter: p.Limiter, LimitTotal: p.LimitTotal})
	}
}
