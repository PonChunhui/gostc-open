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
	Version     string `binding:"required" json:"version"`
	FuncWeb     string `binding:"required" json:"funcWeb"`
	FuncForward string `binding:"required" json:"funcForward"`
	FuncTunnel  string `binding:"required" json:"funcTunnel"`
	FuncP2P     string `binding:"required" json:"funcP2P"`
	FuncProxy   string `binding:"required" json:"funcProxy"`
	FuncNode    string `binding:"required" json:"funcNode"`
	Custom404Page string `json:"custom404Page"` // 自定义404页面HTML（空=frp默认页）
}

func (service *service) Gost(req GostReq) error {
	if len(req.Custom404Page) > 64*1024 {
		return errors.New("自定义404页面内容过大（上限64KB）")
	}
	db, _, log := repository.Get("")
	var old model.SystemConfigGost
	cache.GetSystemConfigGost(&old)
	if err := db.Transaction(func(tx *query.Query) error {
		_, _ = tx.SystemConfig.Where(tx.SystemConfig.Kind.Eq(model.SYSTEM_CONFIG_KIND_GOST)).Delete()
		if err := tx.SystemConfig.Create(model.GenerateSystemConfigGost(
			req.Version,
			"2",
			req.FuncWeb,
			req.FuncForward,
			req.FuncTunnel,
			req.FuncP2P,
			req.FuncProxy,
			req.FuncNode,
			req.Custom404Page,
		)...); err != nil {
			log.Error("修改系统GOST配置失败", zap.Error(err))
			return errors.New("操作失败")
		}
		cache.SetSystemConfigGost(model.SystemConfigGost{
			Version:     req.Version,
			Logger:      "2",
			FuncWeb:     req.FuncWeb,
			FuncForward: req.FuncForward,
			FuncTunnel:  req.FuncTunnel,
			FuncP2P:     req.FuncP2P,
			FuncProxy:   req.FuncProxy,
			FuncNode:    req.FuncNode,
			Custom404Page: req.Custom404Page,
		})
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
