package service

import (
	"errors"
	"go.uber.org/zap"
	"server/model"
	"server/repository"
	"server/repository/cache"
	"server/service/common/user_group"
	"strings"
	"time"
)

type QuotaQueryReq struct {
	Code string `binding:"required" json:"code" label:"编号"`
}

// QuotaQueryResp 用户级限额覆盖查询：已存覆盖(无行返默认) + 组基线 + 当前生效限额，供管理端预览。
// 到期回落组由 SystemUser.PrevGroupCode 单一字段管理，不在本接口范围。
type QuotaQueryResp struct {
	TunnelLimit           int    `json:"tunnelLimit"`
	MonthTraffic          int    `json:"monthTraffic"`
	NodeCodes             string `json:"nodeCodes"`
	ConfigCodes           string `json:"configCodes"`
	Remark                string `json:"remark"`
	GroupCode             string `json:"groupCode"`
	GroupName             string `json:"groupName"`
	GroupTunnelLimit      int    `json:"groupTunnelLimit"`
	GroupMonthTraffic     int    `json:"groupMonthTraffic"`
	EffectiveName         string `json:"effectiveName"`
	EffectiveTunnelLimit  int    `json:"effectiveTunnelLimit"`
	EffectiveMonthTraffic int    `json:"effectiveMonthTraffic"`
}

func (service *service) QuotaQuery(req QuotaQueryReq) (QuotaQueryResp, error) {
	db, _, _ := repository.Get("")
	user, _ := db.SystemUser.Where(db.SystemUser.Code.Eq(req.Code)).First()
	if user == nil {
		return QuotaQueryResp{}, errors.New("用户不存在")
	}
	resp := QuotaQueryResp{
		TunnelLimit:  model.QUOTA_INHERIT,
		MonthTraffic: model.QUOTA_INHERIT,
		GroupCode:    user.GroupCode,
	}
	quota, _ := db.SystemUserQuota.Where(db.SystemUserQuota.UserCode.Eq(req.Code)).First()
	if quota != nil {
		resp.TunnelLimit = quota.TunnelLimit
		resp.MonthTraffic = quota.MonthTraffic
		resp.NodeCodes = quota.NodeCodes
		resp.ConfigCodes = quota.ConfigCodes
		resp.Remark = quota.Remark
	}
	if user.GroupCode != "" {
		group, _ := db.SystemUserGroup.Where(db.SystemUserGroup.Code.Eq(user.GroupCode)).First()
		if group != nil {
			resp.GroupName = group.Name
			resp.GroupTunnelLimit = group.TunnelLimit
			resp.GroupMonthTraffic = group.MonthTraffic
		}
	}
	if eff := user_group.Load(db, req.Code); eff != nil {
		resp.EffectiveName = eff.Name
		resp.EffectiveTunnelLimit = eff.TunnelLimit
		resp.EffectiveMonthTraffic = eff.MonthTraffic
	}
	return resp, nil
}

type QuotaSaveReq struct {
	Code         string `binding:"required" json:"code" label:"编号"`
	TunnelLimit  int    `json:"tunnelLimit" label:"隧道数量上限"`
	MonthTraffic int    `json:"monthTraffic" label:"每月流量上限"`
	NodeCodes    string `json:"nodeCodes" label:"节点白名单"`
	ConfigCodes  string `json:"configCodes" label:"套餐白名单"`
	Remark       string `json:"remark" label:"备注"`
}

// QuotaSave 保存用户级限额覆盖：校验→upsert；全部继承/空时删除记录恢复纯组行为；保存后失效限额缓存。
func (service *service) QuotaSave(req QuotaSaveReq) error {
	db, _, log := repository.Get("")
	user, _ := db.SystemUser.Where(db.SystemUser.Code.Eq(req.Code)).First()
	if user == nil {
		return errors.New("用户不存在")
	}
	if req.TunnelLimit < model.QUOTA_INHERIT || req.MonthTraffic < model.QUOTA_INHERIT {
		return errors.New("配额数值不能小于-1")
	}
	nodeCodes := normalizeQuotaCodes(req.NodeCodes)
	configCodes := normalizeQuotaCodes(req.ConfigCodes)

	allInherit := req.TunnelLimit == model.QUOTA_INHERIT && req.MonthTraffic == model.QUOTA_INHERIT &&
		nodeCodes == "" && configCodes == "" && req.Remark == ""
	if allInherit {
		if _, err := db.SystemUserQuota.Where(db.SystemUserQuota.UserCode.Eq(req.Code)).Delete(); err != nil {
			log.Error("清除用户配额失败", zap.Error(err))
			return errors.New("操作失败")
		}
		cache.DelUserGroupLimit(user.Code)
		return nil
	}

	quota, _ := db.SystemUserQuota.Where(db.SystemUserQuota.UserCode.Eq(req.Code)).First()
	isNew := quota == nil
	if isNew {
		quota = &model.SystemUserQuota{UserCode: req.Code}
	}
	quota.TunnelLimit = req.TunnelLimit
	quota.MonthTraffic = req.MonthTraffic
	quota.NodeCodes = nodeCodes
	quota.ConfigCodes = configCodes
	quota.Remark = req.Remark
	if isNew {
		// 数值字段无 default 标签，Create 会写入零值(0=无限制)，不会被 DB 默认覆盖。
		if err := db.SystemUserQuota.Create(quota); err != nil {
			log.Error("保存用户配额失败", zap.Error(err))
			return errors.New("操作失败")
		}
	} else {
		// 更新走 UpdateSimple 逐列显式写值，确保 0(无限制) 等零值落库（gorm-gen Save 会省略零值列）。
		q := db.SystemUserQuota
		if _, err := q.Where(q.UserCode.Eq(req.Code)).UpdateSimple(
			q.TunnelLimit.Value(quota.TunnelLimit),
			q.MonthTraffic.Value(quota.MonthTraffic),
			q.NodeCodes.Value(quota.NodeCodes),
			q.ConfigCodes.Value(quota.ConfigCodes),
			q.Remark.Value(quota.Remark),
			q.UpdatedAt.Value(time.Now()),
		); err != nil {
			log.Error("保存用户配额失败", zap.Error(err))
			return errors.New("操作失败")
		}
	}
	cache.DelUserGroupLimit(user.Code)
	return nil
}

// normalizeQuotaCodes 规范化白名单覆盖：去首尾空格、去空项；空=继承组，*=全部，原样保留。
func normalizeQuotaCodes(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || s == "*" {
		return s
	}
	var parts []string
	for _, p := range strings.Split(s, ",") {
		p = strings.TrimSpace(p)
		if p != "" {
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, ",")
}
