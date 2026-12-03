// Package service 审查命中处置：归属反查→范围过滤→去重→入库→（可选）封禁→告警。
// 面板是归属与处置的唯一权威；未归属域名仅记录，绝不封禁。
package service

import (
	"errors"
	"fmt"
	"net"
	"server/global"
	"server/model"
	"server/repository"
	"server/repository/cache"
	"server/repository/query"
	"server/service/common/alert"
	"server/service/engine"
	"strings"
	"time"
	"unicode/utf8"

	"go.uber.org/zap"
)

// HitReq 审查器上报命中（契约见 PRD §11.2）。
type HitReq struct {
	Code       string `json:"code"`
	Domain     string `json:"domain" binding:"required"`
	Keyword    string `json:"keyword" binding:"required"`
	Snippet    string `json:"snippet"`
	Direction  string `json:"direction"`
	Method     string `json:"method"`
	Path       string `json:"path"`
	RemoteAddr string `json:"remoteAddr"`
	GatewayId  string `json:"gatewayId"`
	Ts         int64  `json:"ts"`
	Count      int    `json:"count"`
}

// HandleHit 处置一条聚合命中。cfg 由 ReviewCodeAuth 中间件注入（已校验启用）。
func (s *service) HandleHit(cfg *model.SystemReviewConfig, req HitReq) error {
	domain := NormalizeDomain(req.Domain)
	if domain == "" || strings.TrimSpace(req.Keyword) == "" {
		return errors.New("参数错误")
	}
	count := req.Count
	if count < 1 {
		count = 1
	}
	ts := req.Ts
	if ts <= 0 {
		ts = time.Now().Unix()
	}
	snippet := SanitizeSnippet(req.Snippet, 512)

	db, _, log := repository.Get("")
	host := resolveHost(db, domain)
	tunnelCode, userCode, nodeCode := "", "", ""
	inScope := false
	if host != nil {
		tunnelCode, userCode, nodeCode = host.Code, host.UserCode, host.NodeCode
		inScope = scopeContains(cfg.GetScopeNodeCodes(), host.NodeCode)
	}

	// 去重：同配置+域名+关键词（已归属再加隧道）窗口内只累计，不重复处置/告警。
	dedupSec := int64(global.Config.Review.HitDedupSecOr())
	q := db.SystemReviewHit.Where(
		db.SystemReviewHit.ConfigCode.Eq(cfg.Code),
		db.SystemReviewHit.Domain.Eq(domain),
		db.SystemReviewHit.Keyword.Eq(req.Keyword),
		db.SystemReviewHit.LastHitAt.Gte(time.Now().Unix()-dedupSec),
	)
	if tunnelCode != "" {
		q = q.Where(db.SystemReviewHit.TunnelCode.Eq(tunnelCode))
	}
	if old, err := q.First(); err == nil && old != nil {
		old.HitCount += count
		old.LastHitAt = ts
		if err := db.SystemReviewHit.Save(old); err != nil {
			log.Warn("更新审查命中失败", zap.Error(err))
			return errors.New("命中入库失败")
		}
		return nil
	}

	// 处置决策：仅「已归属＋范围内＋配置封禁＋隧道正常」才封禁。
	action := model.REVIEW_ACTION_RECORD
	if cfg.Action == model.REVIEW_ACTION_BAN && host != nil && inScope && host.Status == model.STATUS_NORMAL {
		action = model.REVIEW_ACTION_BAN
	}
	hit := &model.SystemReviewHit{
		ConfigCode: cfg.Code, TunnelCode: tunnelCode, UserCode: userCode, NodeCode: nodeCode,
		Domain: domain, Keyword: req.Keyword, Snippet: snippet,
		Direction: req.Direction, Method: req.Method, Path: req.Path,
		RemoteAddr: req.RemoteAddr, GatewayId: req.GatewayId,
		Action: action, HitCount: count, LastHitAt: ts,
	}
	if err := db.SystemReviewHit.Create(hit); err != nil {
		log.Error("写入审查命中失败", zap.Error(err))
		return errors.New("命中入库失败")
	}
	if action == model.REVIEW_ACTION_BAN {
		if err := banHost(db, host, req.Keyword); err != nil {
			// 封禁失败：命中仍保留，动作回落为记录，交由告警提示人工处理。
			log.Error("审查自动封禁失败", zap.String("tunnel", tunnelCode), zap.Error(err))
			hit.Action = model.REVIEW_ACTION_RECORD
			action = model.REVIEW_ACTION_RECORD
			_ = db.SystemReviewHit.Save(hit)
		}
	}

	actionText := "记录"
	if action == model.REVIEW_ACTION_BAN {
		actionText = "已自动封禁隧道"
	}
	title := "隧道审查命中"
	message := fmt.Sprintf("域名 %s 命中关键词「%s」，处置：%s，本次聚合 %d 次", domain, req.Keyword, actionText, count)
	if tunnelCode == "" {
		message += "（域名未归属到隧道，仅记录）"
	}
	alert.DispatchPayload(model.ALERT_EVENT_REVIEW_HIT, model.ALERT_TARGET_TUNNEL, tunnelCode, userCode, title, message,
		map[string]any{"domain": domain, "keyword": req.Keyword, "action": action, "count": count})
	return nil
}

// banHost 镜像 admin/gost_client_host/service.ban.go 的封禁事务：
// 置状态与原因→写封禁缓存→引擎移除节点配置；连接钩子经缓存同步拒绝。
func banHost(db *query.Query, host *model.GostClientHost, keyword string) error {
	reason := []rune("内容审查命中：" + keyword)
	if len(reason) > 500 {
		reason = reason[:500]
	}
	return db.Transaction(func(tx *query.Query) error {
		h, err := tx.GostClientHost.Where(tx.GostClientHost.Code.Eq(host.Code)).First()
		if err != nil || h == nil {
			return errors.New("域名解析不存在")
		}
		if h.Status != model.STATUS_NORMAL {
			return nil // 并发下已被封禁，视为成功
		}
		h.Status = model.STATUS_BANNED
		h.BanReason = string(reason)
		if err := tx.GostClientHost.Save(h); err != nil {
			return err
		}
		cache.SetTunnelBan(h.Code, model.STATUS_BANNED)
		engine.ClientHostConfig(tx, h.Code)
		return nil
	})
}

// resolveHost 域名归属反查：自定义域名精确 → 泛域名后缀 → 前缀+节点基础域名。
func resolveHost(db *query.Query, domain string) *model.GostClientHost {
	if h, err := db.GostClientHost.Where(db.GostClientHost.CustomDomain.Eq(domain)).First(); err == nil && h != nil {
		return h
	}
	wildcards, _ := db.GostClientHost.Where(db.GostClientHost.CustomDomainMatcher.Eq(1), db.GostClientHost.CustomDomain.Neq("")).Find()
	for _, h := range wildcards {
		if strings.HasSuffix(domain, "."+h.CustomDomain) {
			return h
		}
	}
	idx := strings.Index(domain, ".")
	if idx <= 0 {
		return nil
	}
	prefix, base := domain[:idx], domain[idx+1:]
	node, err := db.GostNode.Where(db.GostNode.Domain.Eq(base)).First()
	if err != nil || node == nil {
		return nil
	}
	h, err := db.GostClientHost.Where(db.GostClientHost.DomainPrefix.Eq(prefix), db.GostClientHost.NodeCode.Eq(node.Code)).First()
	if err != nil {
		return nil
	}
	return h
}

func scopeContains(scope []string, nodeCode string) bool {
	if len(scope) == 0 {
		return true
	}
	for _, code := range scope {
		if code == nodeCode {
			return true
		}
	}
	return false
}

// NormalizeDomain 小写化并剥离端口（Host 头可能带端口）。
func NormalizeDomain(domain string) string {
	domain = strings.ToLower(strings.TrimSpace(domain))
	if domain == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(domain); err == nil {
		domain = host
	}
	return strings.TrimSuffix(domain, ".")
}

// SanitizeSnippet 剔除控制字符（保留 \n\t）并按 UTF-8 边界截断到 maxBytes 字节。
func SanitizeSnippet(snippet string, maxBytes int) string {
	var b strings.Builder
	for _, r := range snippet {
		if r < 0x20 && r != '\n' && r != '\t' {
			continue
		}
		if r == 0x7f {
			continue
		}
		b.WriteRune(r)
	}
	s := b.String()
	if len(s) <= maxBytes {
		return s
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}
