package engine

import (
	"time"

	"go.uber.org/zap"
	"server/global"
	"server/model"
	"server/repository"
	"server/repository/query"
	"server/service/common/dailylimit"
)

// 全局限速策略接线：
//
//   - dailyLimitFor：计算单条隧道当前应下发的限速与 UpdateTag 后缀（推送与期望态对账共用同一公式，
//     保证 tag 一致、对账不抖动）；
//   - OnUserDailyTraffic：流量上报越过阈值时立即推送，缩短生效延迟；60s 期望态对账仍是兜底
//     （离线客户端重连补推、次日 0 点恢复）。
//
// 豁免：管理员账号、以及隧道所在节点绑定给该用户（自建节点）。

// dailyLimitExemptTTL 豁免判定缓存时长。管理员身份/节点归属变更是低频操作，5 分钟延迟可接受；
// 不缓存会让每 60s 的期望态对账为每条隧道多打 1~2 次库。
const dailyLimitExemptTTL = 5 * time.Minute

func dailyLimitExemptKey(userCode, nodeCode string) string {
	return "engine:dailylimit:exempt:" + userCode + ":" + nodeCode
}

// dailyLimitExempt 是否豁免全局限速（管理员，或自建节点上的隧道）。
// nodeCode 为空时仅判定管理员，供「按用户即时推送」使用。
func dailyLimitExempt(tx *query.Query, userCode, nodeCode string) bool {
	if userCode == "" {
		return true
	}
	key := dailyLimitExemptKey(userCode, nodeCode)
	if global.Cache != nil {
		var cached int
		if err := global.Cache.GetStruct(key, &cached); err == nil {
			return cached == 1
		}
	}
	exempt := false
	if tx != nil {
		if user, _ := tx.SystemUser.Where(tx.SystemUser.Code.Eq(userCode)).First(); user != nil && user.Admin == model.SYSTEM_IS_ADMIN {
			exempt = true
		} else if nodeCode != "" {
			if count, _ := tx.GostNodeBind.Where(
				tx.GostNodeBind.NodeCode.Eq(nodeCode),
				tx.GostNodeBind.UserCode.Eq(userCode),
			).Count(); count > 0 {
				exempt = true
			}
		}
	}
	if global.Cache != nil {
		value := 0
		if exempt {
			value = 1
		}
		global.Cache.SetStruct(key, value, dailyLimitExemptTTL)
	}
	return exempt
}

// dailyLimitFor 计算该隧道当前实际下发的限速（Mbps）与 UpdateTag 后缀。
// 后缀为空串表示「未命中策略或速率无变化」，即不产生额外推送；命中且速率变化时返回 "#d<Mbps>"。
func dailyLimitFor(tx *query.Query, userCode, nodeCode string, planMbps int) (limiter int, tagSuffix string) {
	policy := dailylimit.Current()
	if !policy.Reached(dailylimit.TodayUsedBytes(userCode)) {
		return planMbps, ""
	}
	// 管理员当日已解除：按套餐速率下发（tag 回到常态，对账会把恢复配置推下去）。
	if dailylimit.ReleasedToday(userCode) {
		return planMbps, ""
	}
	if dailyLimitExempt(tx, userCode, nodeCode) {
		return planMbps, ""
	}
	effective := dailylimit.Effective(planMbps, policy.RateMbps)
	if effective == planMbps {
		return planMbps, ""
	}
	return effective, dailylimit.TagSuffix(true, effective)
}

// OnUserDailyTraffic 用户流量上报回调：当日累计达到阈值时，立即向该用户的在线客户端
// 下发限速配置（自建节点隧道在配置构造期自动豁免）。每用户每天最多触发一次；
// 推送幂等，漏推由期望态对账兜底。
func OnUserDailyTraffic(userCode string, todayTotal int64) {
	if userCode == "" {
		return
	}
	policy := dailylimit.Current()
	if !policy.Reached(todayTotal) {
		return
	}
	if dailylimit.ReleasedToday(userCode) {
		return
	}
	if !dailylimit.TryMarkPushed(userCode) {
		return
	}
	db, _, log := repository.Get("")
	if db == nil {
		return
	}
	if dailyLimitExempt(db, userCode, "") {
		return
	}
	clients, _ := db.GostClient.Where(db.GostClient.UserCode.Eq(userCode)).Find()
	for _, client := range clients {
		ClientAllConfigUpdateByClientCode(db, client.Code)
	}
	if log != nil {
		log.Info("全局限速策略命中，已向在线客户端下发限速",
			zap.String("user", userCode),
			zap.Int("rateMbps", policy.RateMbps),
			zap.Int64("todayBytes", todayTotal),
			zap.Int("clients", len(clients)))
	}
}

// ReleaseDailyLimit 管理员解除/恢复某用户当日的全局限速，并立即向其在线的客户端重推配置
// （解除→恢复套餐速率；恢复→若仍超阈值则立即重新限速）。离线客户端重连或下一轮期望态对账同样生效。
func ReleaseDailyLimit(userCode string, release bool) {
	if userCode == "" {
		return
	}
	dailylimit.SetReleased(userCode, release)
	db, _, log := repository.Get("")
	if db == nil {
		return
	}
	clients, _ := db.GostClient.Where(db.GostClient.UserCode.Eq(userCode)).Find()
	for _, client := range clients {
		ClientAllConfigUpdateByClientCode(db, client.Code)
	}
	if log != nil {
		log.Info("全局限速：管理员调整用户当日限速状态",
			zap.String("user", userCode),
			zap.Bool("released", release),
			zap.Int("clients", len(clients)))
	}
}
