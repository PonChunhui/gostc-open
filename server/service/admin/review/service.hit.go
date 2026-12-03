package service

import (
	"server/pkg/bean"
	"server/repository"
	"server/repository/query"
	"time"
)

// HitPageReq 命中记录分页筛选（start/end 为 Unix 秒，按最近命中时间过滤）。
type HitPageReq struct {
	bean.PageParam
	Domain     string `json:"domain"`
	Keyword    string `json:"keyword"`
	TunnelCode string `json:"tunnelCode"`
	Action     int    `json:"action"`
	Start      int64  `json:"start"`
	End        int64  `json:"end"`
}

// HitItem 命中记录列表项。
type HitItem struct {
	Code       string `json:"code"`
	ConfigCode string `json:"configCode"`
	TunnelCode string `json:"tunnelCode"`
	UserCode   string `json:"userCode"`
	Account    string `json:"account"`
	NodeCode   string `json:"nodeCode"`
	Domain     string `json:"domain"`
	Keyword    string `json:"keyword"`
	Snippet    string `json:"snippet"`
	Direction  string `json:"direction"`
	Method     string `json:"method"`
	Path       string `json:"path"`
	RemoteAddr string `json:"remoteAddr"`
	GatewayId  string `json:"gatewayId"`
	Action     int    `json:"action"`
	HitCount   int    `json:"hitCount"`
	LastHitAt  string `json:"lastHitAt"`
	CreatedAt  string `json:"createdAt"`
}

func (s *service) PageHit(req HitPageReq) (list []HitItem, total int64) {
	db, _, _ := repository.Get("")
	q := db.SystemReviewHit.Where().Order(db.SystemReviewHit.Id.Desc())
	if req.Domain != "" {
		q = q.Where(db.SystemReviewHit.Domain.Like("%" + req.Domain + "%"))
	}
	if req.Keyword != "" {
		q = q.Where(db.SystemReviewHit.Keyword.Like("%" + req.Keyword + "%"))
	}
	if req.TunnelCode != "" {
		q = q.Where(db.SystemReviewHit.TunnelCode.Eq(req.TunnelCode))
	}
	if req.Action > 0 {
		q = q.Where(db.SystemReviewHit.Action.Eq(req.Action))
	}
	if req.Start > 0 {
		q = q.Where(db.SystemReviewHit.LastHitAt.Gte(req.Start))
	}
	if req.End > 0 {
		q = q.Where(db.SystemReviewHit.LastHitAt.Lte(req.End))
	}
	hits, total, _ := q.FindByPage(req.GetOffset(), req.GetLimit())
	codes := make([]string, 0, len(hits))
	for _, h := range hits {
		codes = append(codes, h.UserCode)
	}
	accounts := hitAccounts(db, codes)
	for _, h := range hits {
		lastHitAt := ""
		if h.LastHitAt > 0 {
			lastHitAt = time.Unix(h.LastHitAt, 0).Format(time.DateTime)
		}
		list = append(list, HitItem{
			Code: h.Code, ConfigCode: h.ConfigCode, TunnelCode: h.TunnelCode,
			UserCode: h.UserCode, Account: accounts[h.UserCode], NodeCode: h.NodeCode,
			Domain: h.Domain, Keyword: h.Keyword, Snippet: h.Snippet,
			Direction: h.Direction, Method: h.Method, Path: h.Path,
			RemoteAddr: h.RemoteAddr, GatewayId: h.GatewayId,
			Action: h.Action, HitCount: h.HitCount,
			LastHitAt: lastHitAt, CreatedAt: h.CreatedAt.Format(time.DateTime),
		})
	}
	return list, total
}

func hitAccounts(db *query.Query, codes []string) map[string]string {
	m := map[string]string{}
	if len(codes) == 0 {
		return m
	}
	users, _ := db.SystemUser.Where(db.SystemUser.Code.In(codes...)).Find()
	for _, u := range users {
		m[u.Code] = u.Account
	}
	return m
}
