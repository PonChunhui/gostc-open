package bootstrap

import (
	"errors"
	"os"
	"strconv"
	"time"

	"go.uber.org/zap"
	"server/global"
	"server/model"
	"server/repository/cache"
	"server/repository/query"
)

// InitCacheWarmup 在面板启动时从 DB 预热 frp 插件鉴权缓存。
//
// 背景：面板的 /api/v1/public/frp/{login,newProxy,newWorkConn,newUserConn}
// 走的是内存/Redis 缓存；鉴权缓存此前只在创建隧道时写入，面板硬重启、
// Redis 丢失或 cache.db 丢失后，面板虽然"健康"，但 Login 会返回
// unauthorized。节点本地插件代理会把这种权威 reject 当成隧道失效并清缓存，
// 导致"面板重启 → 全站隧道不可用"（评审 H1）。
//
// 预热在 HTTP 监听启动前执行：面板重启期间由节点本地插件代理兜住隧道，
// 面板起来后即可直接给出正确鉴权。失败只记录日志，不阻塞面板启动。
func InitCacheWarmup() {
	if v, ok := os.LookupEnv("GOSTC_CACHE_WARMUP"); ok {
		if disabled, err := strconv.ParseBool(v); err == nil && !disabled {
			global.Logger.Info("frp 缓存预热已禁用（GOSTC_CACHE_WARMUP=false）")
			return
		}
	}
	if global.DB == nil || global.DB.GetDB() == nil {
		global.Logger.Warn("frp 缓存预热跳过：数据库未就绪")
		return
	}
	start := time.Now()
	auths, tunnels, err := warmupCache(query.Use(global.DB.GetDB()))
	if err != nil {
		global.Logger.Warn("frp 缓存预热失败", zap.Error(err), zap.Int("auth", auths), zap.Int("tunnels", tunnels))
		return
	}
	global.Logger.Info("frp 缓存预热完成",
		zap.Int("auth", auths),
		zap.Int("tunnels", tunnels),
		zap.Duration("cost", time.Since(start)))
}

// warmupCache 从 DB 加载鉴权与五类隧道信息到缓存。返回加载条数。
func warmupCache(tx *query.Query) (authCount int, tunnelCount int, err error) {
	if tx == nil {
		return 0, 0, errors.New("nil query")
	}

	auths, err := tx.GostAuth.Find()
	if err != nil {
		return 0, 0, err
	}
	for _, a := range auths {
		if a.User == "" || a.Password == "" || a.TunnelCode == "" {
			continue
		}
		cache.SetGostAuth(a.User, a.Password, a.TunnelCode)
		authCount++
	}

	set := func(code, clientCode, userCode, nodeCode string, typ int, cfg model.GostClientConfig) {
		if code == "" {
			return
		}
		cache.SetTunnelInfo(cache.TunnelInfo{
			Code:        code,
			Type:        typ,
			ClientCode:  clientCode,
			UserCode:    userCode,
			NodeCode:    nodeCode,
			ChargingTye: cfg.ChargingType,
			ExpAt:       cfg.ExpAt,
			Limiter:     cfg.Limiter,
			LimitTotal:  cfg.LimitTotal,
		})
		tunnelCount++
	}

	hosts, e := tx.GostClientHost.Find()
	if e != nil {
		return authCount, tunnelCount, e
	}
	for _, h := range hosts {
		set(h.Code, h.ClientCode, h.UserCode, h.NodeCode, model.GOST_TUNNEL_TYPE_HOST, h.GostClientConfig)
	}
	forwards, e := tx.GostClientForward.Find()
	if e != nil {
		return authCount, tunnelCount, e
	}
	for _, f := range forwards {
		set(f.Code, f.ClientCode, f.UserCode, f.NodeCode, model.GOST_TUNNEL_TYPE_FORWARD, f.GostClientConfig)
	}
	tunnels, e := tx.GostClientTunnel.Find()
	if e != nil {
		return authCount, tunnelCount, e
	}
	for _, t := range tunnels {
		set(t.Code, t.ClientCode, t.UserCode, t.NodeCode, model.GOST_TUNNEL_TYPE_TUNNEL, t.GostClientConfig)
	}
	proxies, e := tx.GostClientProxy.Find()
	if e != nil {
		return authCount, tunnelCount, e
	}
	for _, p := range proxies {
		set(p.Code, p.ClientCode, p.UserCode, p.NodeCode, model.GOST_TUNNEL_TYPE_PROXY, p.GostClientConfig)
	}
	p2ps, e := tx.GostClientP2P.Find()
	if e != nil {
		return authCount, tunnelCount, e
	}
	for _, p := range p2ps {
		set(p.Code, p.ClientCode, p.UserCode, p.NodeCode, model.GOST_TUNNEL_TYPE_P2P, p.GostClientConfig)
	}
	return authCount, tunnelCount, nil
}
