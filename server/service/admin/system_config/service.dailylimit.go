package service

import (
	"errors"
	"sort"
	"strings"

	"github.com/shopspring/decimal"
	"server/model"
	"server/repository"
	"server/repository/query"
	"server/service/common/dailylimit"
	"server/service/common/user_group"
	"server/service/engine"
)

// 今日限速用户列表中的状态。
const (
	DAILY_LIMIT_USER_LIMITED  = "limited"  // 限速中
	DAILY_LIMIT_USER_RELEASED = "released" // 今日已被管理员解除
	DAILY_LIMIT_USER_EXEMPT   = "exempt"   // 自建节点豁免（无平台托管节点隧道）
)

// dailyLimitListMax 列表上限：超阈值用户通常很少，超出部分只裁剪展示（Total 仍为全量）。
const dailyLimitListMax = 200

type DailyLimitListReq struct {
	Keyword string `json:"keyword"` // 账号/用户编号模糊过滤（可选）
}

type DailyLimitUserItem struct {
	UserCode       string `json:"userCode"`
	Account        string `json:"account"`
	TodayBytes     int64  `json:"todayBytes"`
	TodayGB        string `json:"todayGB"`
	Status         string `json:"status"`         // limited / released / exempt
	PlanMbps       int    `json:"planMbps"`       // 套餐速率，0=不限
	LimitMbps      int    `json:"limitMbps"`      // 当前实际速率，0=不限
	ManagedTunnels int    `json:"managedTunnels"` // 平台托管节点上的隧道数（0=全部自建，豁免）
}

type DailyLimitListResp struct {
	Enabled     bool                 `json:"enabled"`
	ThresholdGB int                  `json:"thresholdGB"`
	RateMbps    int                  `json:"rateMbps"`
	Total       int                  `json:"total"`
	List        []DailyLimitUserItem `json:"list"`
}

// DailyLimitList 今日流量达到全局限速阈值的用户清单（管理员除外），供后台查看与人工解除。
// 口径：用户当天全部隧道流量（与「近30天已用」一致）；状态区分限速中/今日已解除/自建节点豁免。
func (service *service) DailyLimitList(req DailyLimitListReq) (resp DailyLimitListResp) {
	policy := dailylimit.Current()
	resp.Enabled = policy.Enabled
	resp.ThresholdGB = policy.LimitGB
	resp.RateMbps = policy.RateMbps
	resp.List = []DailyLimitUserItem{}
	if !policy.Enabled {
		return
	}
	db, _, _ := repository.Get("")
	if db == nil {
		return
	}
	keyword := strings.TrimSpace(req.Keyword)
	users, _ := db.SystemUser.Select(db.SystemUser.Code, db.SystemUser.Account, db.SystemUser.Admin).Find()
	// 第一轮只做「今日流量 ≥ 阈值」筛选（每用户一次缓存读），排序后再只为前 N 名查明细，
	// 避免阈值设得很低时对大量用户逐个查库拖慢页面。
	type candidate struct {
		user *model.SystemUser
		used int64
	}
	var candidates []candidate
	for _, user := range users {
		if user.Admin == model.SYSTEM_IS_ADMIN {
			continue
		}
		if keyword != "" && !strings.Contains(user.Account, keyword) && !strings.Contains(user.Code, keyword) {
			continue
		}
		used := dailylimit.TodayUsedBytes(user.Code)
		if used < policy.LimitBytes() {
			continue
		}
		candidates = append(candidates, candidate{user: user, used: used})
	}
	resp.Total = len(candidates)
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].used > candidates[j].used })
	if len(candidates) > dailyLimitListMax {
		candidates = candidates[:dailyLimitListMax]
	}
	for _, c := range candidates {
		resp.List = append(resp.List, service.dailyLimitUserItem(db, c.user, c.used, policy))
	}
	return
}

// dailyLimitUserItem 组装单个用户条目：套餐速率、当前实际速率、平台隧道数（判断自建豁免）。
func (service *service) dailyLimitUserItem(db *query.Query, user *model.SystemUser, usedBytes int64, policy dailylimit.Policy) DailyLimitUserItem {
	item := DailyLimitUserItem{
		UserCode:   user.Code,
		Account:    user.Account,
		TodayBytes: usedBytes,
		TodayGB:    decimal.NewFromInt(usedBytes).DivRound(decimal.NewFromInt(dailylimit.GiB), 2).String(),
	}
	if group := user_group.Load(db, user.Code); group != nil {
		item.PlanMbps = group.Limiter
	}
	item.ManagedTunnels = managedTunnelCount(db, user.Code, selfBoundNodeCodes(db, user.Code))
	switch {
	case dailylimit.ReleasedToday(user.Code):
		item.Status = DAILY_LIMIT_USER_RELEASED
		item.LimitMbps = item.PlanMbps
	case item.ManagedTunnels == 0:
		item.Status = DAILY_LIMIT_USER_EXEMPT
		item.LimitMbps = item.PlanMbps
	default:
		item.Status = DAILY_LIMIT_USER_LIMITED
		item.LimitMbps = dailylimit.Effective(item.PlanMbps, policy.RateMbps)
	}
	return item
}

// selfBoundNodeCodes 该用户自建节点（绑定给本人）的编号集合。
func selfBoundNodeCodes(db *query.Query, userCode string) map[string]struct{} {
	binds, _ := db.GostNodeBind.Where(db.GostNodeBind.UserCode.Eq(userCode)).Find()
	set := make(map[string]struct{}, len(binds))
	for _, bind := range binds {
		set[bind.NodeCode] = struct{}{}
	}
	return set
}

// managedTunnelCount 统计用户落在平台托管节点（非自建）上的 5 类隧道数量。
func managedTunnelCount(db *query.Query, userCode string, selfBound map[string]struct{}) int {
	// gen 的 Pluck 会覆盖目标切片（不追加），故每类隧道单独取后合并。
	var hosts, forwards, tunnels, proxies, p2ps []string
	_ = db.GostClientHost.Where(db.GostClientHost.UserCode.Eq(userCode)).Pluck(db.GostClientHost.NodeCode, &hosts)
	_ = db.GostClientForward.Where(db.GostClientForward.UserCode.Eq(userCode)).Pluck(db.GostClientForward.NodeCode, &forwards)
	_ = db.GostClientTunnel.Where(db.GostClientTunnel.UserCode.Eq(userCode)).Pluck(db.GostClientTunnel.NodeCode, &tunnels)
	_ = db.GostClientProxy.Where(db.GostClientProxy.UserCode.Eq(userCode)).Pluck(db.GostClientProxy.NodeCode, &proxies)
	_ = db.GostClientP2P.Where(db.GostClientP2P.UserCode.Eq(userCode)).Pluck(db.GostClientP2P.NodeCode, &p2ps)
	managed := 0
	for _, nodeCodes := range [][]string{hosts, forwards, tunnels, proxies, p2ps} {
		for _, nodeCode := range nodeCodes {
			if _, self := selfBound[nodeCode]; !self {
				managed++
			}
		}
	}
	return managed
}

type DailyLimitReleaseReq struct {
	UserCode string `binding:"required" json:"userCode"`
	Action   string `binding:"required,oneof=release revoke" json:"action"` // release=解除今日；revoke=恢复限速
}

// DailyLimitRelease 管理员按用户解除/恢复当日全局限速，并立即向其在线客户端重推配置。
func (service *service) DailyLimitRelease(req DailyLimitReleaseReq) error {
	if !dailylimit.Current().Enabled {
		return errors.New("全局限速策略未启用")
	}
	db, _, _ := repository.Get("")
	user, _ := db.SystemUser.Where(db.SystemUser.Code.Eq(req.UserCode)).First()
	if user == nil {
		return errors.New("用户不存在")
	}
	if user.Admin == model.SYSTEM_IS_ADMIN {
		return errors.New("管理员账号不受该策略限制")
	}
	engine.ReleaseDailyLimit(user.Code, req.Action == "release")
	return nil
}
