package service

import (
	"errors"
	"go.uber.org/zap"
	"server/model"
	"server/repository"
	"server/repository/cache"
	"server/repository/query"
	"server/service/engine"
)

type GostReq struct {
	Version       string `binding:"required" json:"version"`
	FuncWeb       string `binding:"required" json:"funcWeb"`
	FuncForward   string `binding:"required" json:"funcForward"`
	FuncTunnel    string `binding:"required" json:"funcTunnel"`
	FuncP2P       string `binding:"required" json:"funcP2P"`
	FuncProxy     string `binding:"required" json:"funcProxy"`
	FuncNode      string `binding:"required" json:"funcNode"`
	Custom404Page string `json:"custom404Page"` // 自定义404页面HTML（空=frp默认页）

	// 全局限速策略：每位用户当日流量达到阈值后，其平台托管节点上的隧道限速到设定速率。
	DailyLimitEnable string `json:"dailyLimitEnable"` // 1启用 2关闭
	DailyLimitGB     int    `json:"dailyLimitGB"`     // 每用户每日流量阈值(GB)
	DailyLimitMbps   int    `json:"dailyLimitMbps"`   // 超限后限速速率(Mbps)
}

func (service *service) Gost(req GostReq) error {
	if len(req.Custom404Page) > 64*1024 {
		return errors.New("自定义404页面内容过大（上限64KB）")
	}
	// 全局限速：启用时必须给出合法的阈值与速率；关闭时保留管理员填写的数值（非法值归一为缺省）。
	dailyLimitEnable := "2"
	if req.DailyLimitEnable == "1" {
		if req.DailyLimitGB < 1 || req.DailyLimitGB > 1000000 {
			return errors.New("启用全局限速时，每日流量阈值须为 1~1000000 GB")
		}
		if req.DailyLimitMbps < 1 || req.DailyLimitMbps > 100000 {
			return errors.New("启用全局限速时，限速速率须为 1~100000 Mbps")
		}
		dailyLimitEnable = "1"
	}
	// 关闭状态下也落库为合法默认值，保证后台回显与运行时策略读取口径一致。
	if req.DailyLimitGB <= 0 {
		req.DailyLimitGB = model.DAILY_LIMIT_DEFAULT_GB
	}
	if req.DailyLimitMbps <= 0 {
		req.DailyLimitMbps = model.DAILY_LIMIT_DEFAULT_MBPS
	}
	db, _, log := repository.Get("")
	var old model.SystemConfigGost
	cache.GetSystemConfigGost(&old)
	cfg := model.SystemConfigGost{
		Version:          req.Version,
		Logger:           "2",
		FuncWeb:          req.FuncWeb,
		FuncForward:      req.FuncForward,
		FuncTunnel:       req.FuncTunnel,
		FuncP2P:          req.FuncP2P,
		FuncProxy:        req.FuncProxy,
		FuncNode:         req.FuncNode,
		Custom404Page:    req.Custom404Page,
		DailyLimitEnable: dailyLimitEnable,
		DailyLimitGB:     req.DailyLimitGB,
		DailyLimitMbps:   req.DailyLimitMbps,
	}
	if err := db.Transaction(func(tx *query.Query) error {
		_, _ = tx.SystemConfig.Where(tx.SystemConfig.Kind.Eq(model.SYSTEM_CONFIG_KIND_GOST)).Delete()
		if err := tx.SystemConfig.Create(model.GenerateSystemConfigGost(cfg)...); err != nil {
			log.Error("修改系统GOST配置失败", zap.Error(err))
			return errors.New("操作失败")
		}
		cache.SetSystemConfigGost(cfg)
		return nil
	}); err != nil {
		return err
	}
	// 自定义404变化 → 全节点重推frps配置（离线节点入对账队列，重连补推；节点侧一次性约1s重启）。
	if old.Custom404Page != req.Custom404Page {
		nodes, _ := db.GostNode.Find()
		for _, node := range nodes {
			engine.NodeConfig(db, node.Code)
		}
	}
	return nil
}
