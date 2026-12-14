package task

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"server/global"
	"server/model"
	"server/repository"
	cache2 "server/repository/cache"
	"server/repository/query"
	"server/service/common/alert"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"
)

// probeItem 一条待探测隧道的归一化描述。
type probeItem struct {
	Code       string
	Type       int
	UserCode   string
	ClientCode string
	NodeCode   string
	HostHeader string // host 类型探测用 Host 头
	RemotePort string // forward 类型探测用远端口
}

// healthProbe 周期性探测全部启用隧道的健康三态，状态变化时落库并触发告警。
func healthProbe() {
	cfg := global.Config.Health
	if !cfg.Enable {
		return
	}
	timeout := time.Duration(cfg.ProbeTimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = time.Second * 5
	}
	concurrency := cfg.Concurrency
	if concurrency <= 0 {
		concurrency = 16
	}

	db, _, log := repository.Get("")
	nodes, err := db.GostNode.Find()
	if err != nil {
		log.Warn("健康探测加载节点失败", zap.Error(err))
		return
	}
	nodeMap := make(map[string]*model.GostNode, len(nodes))
	for _, n := range nodes {
		nodeMap[n.Code] = n
	}

	items := gatherProbeItems(db, nodeMap)
	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	for _, it := range items {
		wg.Add(1)
		sem <- struct{}{}
		go func(it probeItem) {
			defer wg.Done()
			defer func() { <-sem }()
			probeOne(db, it, nodeMap[it.NodeCode], timeout)
		}(it)
	}
	wg.Wait()
	markDisabledTunnels(db)
	monitorNodes(nodes)
}

var (
	probeTriggerMu    sync.Mutex
	probeTriggerTimer *time.Timer
)

// ScheduleHealthProbe 防抖地触发一次即时健康探测（2 秒内多次调用合并为一次）。
// 节点重连/面板重启后调用，使隧道注册态在数秒内由探测重建，而不必等下一个探测周期。
func ScheduleHealthProbe() {
	if !global.Config.Health.Enable {
		return
	}
	probeTriggerMu.Lock()
	defer probeTriggerMu.Unlock()
	if probeTriggerTimer != nil {
		probeTriggerTimer.Stop()
	}
	probeTriggerTimer = time.AfterFunc(time.Second*2, healthProbe)
}

// monitorNodes 监测节点在线状态，由在线转离线时触发 node_offline 告警（面向管理员）。
func monitorNodes(nodes []*model.GostNode) {
	for _, n := range nodes {
		online := cache2.GetNodeOnline(n.Code)
		cur := "2"
		if online {
			cur = "1"
		}
		key := "node:health:prev:" + n.Code
		prev := global.Cache.GetString(key)
		if prev == "1" && cur == "2" {
			alert.Dispatch(model.ALERT_EVENT_NODE_OFFLINE, model.ALERT_TARGET_NODE, n.Code, "1",
				"节点离线告警", "节点 "+n.Name+"("+n.Code+") 已离线")
		}
		global.Cache.SetString(key, cur, time.Hour*24)
	}
}

func gatherProbeItems(db *query.Query, nodeMap map[string]*model.GostNode) []probeItem {
	var items []probeItem
	hosts, _ := db.GostClientHost.Where(db.GostClientHost.Enable.Eq(1)).Find()
	for _, h := range hosts {
		n := nodeMap[h.NodeCode]
		header := ""
		if n != nil {
			header = n.GetDomainHost(h.DomainPrefix, h.GetCustomDomain(), cache2.GetNodeCustomDomain(h.NodeCode))
		}
		items = append(items, probeItem{Code: h.Code, Type: model.TUNNEL_HEALTH_TYPE_HOST, UserCode: h.UserCode, ClientCode: h.ClientCode, NodeCode: h.NodeCode, HostHeader: header})
	}
	forwards, _ := db.GostClientForward.Where(db.GostClientForward.Enable.Eq(1)).Find()
	for _, f := range forwards {
		items = append(items, probeItem{Code: f.Code, Type: model.TUNNEL_HEALTH_TYPE_FORWARD, UserCode: f.UserCode, ClientCode: f.ClientCode, NodeCode: f.NodeCode, RemotePort: f.Port})
	}
	proxies, _ := db.GostClientProxy.Where(db.GostClientProxy.Enable.Eq(1)).Find()
	for _, p := range proxies {
		items = append(items, probeItem{Code: p.Code, Type: model.TUNNEL_HEALTH_TYPE_PROXY, UserCode: p.UserCode, ClientCode: p.ClientCode, NodeCode: p.NodeCode})
	}
	tunnels, _ := db.GostClientTunnel.Where(db.GostClientTunnel.Enable.Eq(1)).Find()
	for _, t := range tunnels {
		items = append(items, probeItem{Code: t.Code, Type: model.TUNNEL_HEALTH_TYPE_TUNNEL, UserCode: t.UserCode, ClientCode: t.ClientCode, NodeCode: t.NodeCode})
	}
	p2ps, _ := db.GostClientP2P.Where(db.GostClientP2P.Enable.Eq(1)).Find()
	for _, p := range p2ps {
		items = append(items, probeItem{Code: p.Code, Type: model.TUNNEL_HEALTH_TYPE_P2P, UserCode: p.UserCode, ClientCode: p.ClientCode, NodeCode: p.NodeCode})
	}
	return items
}

// markDisabledTunnels 把已停用隧道标记为停用态。
// 健康探测只探测启用隧道，停用后若不清理，NoExpiration 缓存会残留旧的"健康"状态，
// 导致组详情/健康页对停用隧道仍显示健康。这里周期性把停用隧道统一标记为"已停用"。
func markDisabledTunnels(db *query.Query) {
	hosts, _ := db.GostClientHost.Where(db.GostClientHost.Enable.Neq(1)).Find()
	for _, h := range hosts {
		markTunnelDisabled(db, h.Code, model.TUNNEL_HEALTH_TYPE_HOST, h.UserCode, h.ClientCode, h.NodeCode)
	}
	forwards, _ := db.GostClientForward.Where(db.GostClientForward.Enable.Neq(1)).Find()
	for _, f := range forwards {
		markTunnelDisabled(db, f.Code, model.TUNNEL_HEALTH_TYPE_FORWARD, f.UserCode, f.ClientCode, f.NodeCode)
	}
	proxies, _ := db.GostClientProxy.Where(db.GostClientProxy.Enable.Neq(1)).Find()
	for _, p := range proxies {
		markTunnelDisabled(db, p.Code, model.TUNNEL_HEALTH_TYPE_PROXY, p.UserCode, p.ClientCode, p.NodeCode)
	}
	tunnels, _ := db.GostClientTunnel.Where(db.GostClientTunnel.Enable.Neq(1)).Find()
	for _, t := range tunnels {
		markTunnelDisabled(db, t.Code, model.TUNNEL_HEALTH_TYPE_TUNNEL, t.UserCode, t.ClientCode, t.NodeCode)
	}
	p2ps, _ := db.GostClientP2P.Where(db.GostClientP2P.Enable.Neq(1)).Find()
	for _, p := range p2ps {
		markTunnelDisabled(db, p.Code, model.TUNNEL_HEALTH_TYPE_P2P, p.UserCode, p.ClientCode, p.NodeCode)
	}
}

func markTunnelDisabled(db *query.Query, code string, typ int, userCode, clientCode, nodeCode string) {
	prev := cache2.GetTunnelHealth(code)
	if prev.HealthStatus == 0 && prev.TunnelRegistered == 2 && prev.LastError == "隧道已停用" {
		return
	}
	h := cache2.TunnelHealth{
		TunnelCode: code, TunnelType: typ, UserCode: userCode, ClientCode: clientCode, NodeCode: nodeCode,
		ClientOnline: b2i(cache2.GetClientOnline(clientCode)), TunnelRegistered: 2, BackendReachable: 0,
		HealthStatus: 0, LastCheckAt: time.Now().Unix(), LastError: "隧道已停用", ProbeDisable: prev.ProbeDisable,
	}
	cache2.SetTunnelHealth(code, h)
	cache2.SetTunnelRegistered(code, false)
	upsertHealth(db, h)
}

func probeOne(db *query.Query, it probeItem, node *model.GostNode, timeout time.Duration) {
	prev := cache2.GetTunnelHealth(it.Code)
	online := cache2.GetClientOnline(it.ClientCode)
	registered := cache2.GetTunnelRegistered(it.Code)

	reachable := 0 // 0 未探测
	regHint := 0   // 探测得到的注册态ground truth：1已注册 2未注册 0无法判定
	lastErr := ""
	if prev.ProbeDisable != 1 && node != nil {
		switch it.Type {
		case model.TUNNEL_HEALTH_TYPE_HOST:
			reachable, regHint, lastErr = probeHTTP(node, it.HostHeader, timeout)
		case model.TUNNEL_HEALTH_TYPE_FORWARD:
			reachable, regHint, lastErr = probeTCP(node, it.RemotePort, timeout)
		}
	}

	// 用探测ground truth校正注册态缓存：frps 实际路由结果是最权威来源。
	// 面板重启会丢失事件式注册缓存，且客户端配置未变时不会重新注册（UpdateTag 跳过），
	// 故由探测周期性重建注册态，重启后一个探测周期内即恢复准确，无需等待客户端重连。
	if regHint != 0 {
		registered = regHint == 1
		cache2.SetTunnelRegistered(it.Code, registered)
	}

	// D2：proxy/tunnel/p2p 面板侧无法直接探测，用客户端上报的真实运行态作 ground truth。
	// 仅在上报新鲜且含该隧道时校正，避免面板重启后注册缓存丢失被误判为未注册。
	if it.Type == model.TUNNEL_HEALTH_TYPE_PROXY || it.Type == model.TUNNEL_HEALTH_TYPE_TUNNEL || it.Type == model.TUNNEL_HEALTH_TYPE_P2P {
		if runMap, fresh := cache2.GetClientRunning(it.ClientCode); fresh {
			if r, ok := runMap[it.Code]; ok {
				registered = r
				cache2.SetTunnelRegistered(it.Code, registered)
			}
		}
		// A：代理级工作状态是更细粒度的 ground truth——frpc 实例存活（running）
		// 不代表代理注册成功，可能处于 start error / check failed。新鲜上报优先。
		if statusMap, fresh := cache2.GetClientProxyStatus(it.ClientCode); fresh {
			if list, ok := statusMap[it.Code]; ok && len(list) > 0 {
				allRunning := true
				for _, ps := range list {
					if ps.Phase != "running" {
						allRunning = false
						if ps.Err != "" {
							lastErr = ps.Err
						} else {
							lastErr = "代理状态异常: " + ps.Phase
						}
						break
					}
				}
				registered = allRunning
				cache2.SetTunnelRegistered(it.Code, registered)
			}
		}
	}

	status := decideHealth(online, registered, reachable)
	if !online {
		lastErr = "客户端离线"
	} else if !registered && lastErr == "" {
		lastErr = "隧道未在节点注册"
	}

	h := cache2.TunnelHealth{
		TunnelCode: it.Code, TunnelType: it.Type, UserCode: it.UserCode,
		ClientCode: it.ClientCode, NodeCode: it.NodeCode,
		ClientOnline: b2i(online), TunnelRegistered: b2i(registered),
		BackendReachable: reachable, HealthStatus: status,
		LastCheckAt: time.Now().Unix(), LastError: lastErr, ProbeDisable: prev.ProbeDisable,
	}
	cache2.SetTunnelHealth(it.Code, h)

	// 状态变化（或首次）才落库，并按需告警。
	if prev.LastCheckAt == 0 || prev.HealthStatus != status {
		upsertHealth(db, h)
		if prev.LastCheckAt != 0 {
			if status == model.TUNNEL_HEALTH_ABNORMAL {
				alert.Dispatch(model.ALERT_EVENT_TUNNEL_DOWN, model.ALERT_TARGET_TUNNEL, it.Code, it.UserCode,
					"隧道异常告警", fmt.Sprintf("隧道 %s 转为异常：%s", it.Code, lastErr))
			} else if status == model.TUNNEL_HEALTH_HEALTHY && prev.HealthStatus == model.TUNNEL_HEALTH_ABNORMAL {
				alert.Dispatch(model.ALERT_EVENT_TUNNEL_UP, model.ALERT_TARGET_TUNNEL, it.Code, it.UserCode,
					"隧道恢复通知", fmt.Sprintf("隧道 %s 已恢复健康", it.Code))
			}
		}
	}
}

func upsertHealth(db *query.Query, h cache2.TunnelHealth) {
	row, err := db.GostTunnelHealth.Where(db.GostTunnelHealth.TunnelCode.Eq(h.TunnelCode)).First()
	rec := &model.GostTunnelHealth{
		TunnelCode: h.TunnelCode, TunnelType: h.TunnelType, UserCode: h.UserCode,
		ClientCode: h.ClientCode, NodeCode: h.NodeCode, ClientOnline: h.ClientOnline,
		TunnelRegistered: h.TunnelRegistered, BackendReachable: h.BackendReachable,
		HealthStatus: h.HealthStatus, LastCheckAt: h.LastCheckAt, LastError: h.LastError, ProbeDisable: h.ProbeDisable,
	}
	if err != nil || row == nil {
		_ = db.GostTunnelHealth.Create(rec)
		return
	}
	rec.Id = row.Id
	rec.Code = row.Code
	rec.CreatedAt = row.CreatedAt
	_ = db.GostTunnelHealth.Save(rec)
}

// cleanupOrphanHealth 清理孤儿健康记录：隧道已被删除（用户/管理员删除、到期自动清理、
// 客户端/节点级联删除等），但 gost_tunnel_health 仍残留的行。这些行在健康列表因回查不到
// 隧道名称而显示「-」。此兜底与探测开关无关，覆盖所有删除路径，并清除历史存量孤儿。
func cleanupOrphanHealth(db *query.Query) {
	valid := make(map[string]struct{})
	var codes []string
	_ = db.GostClientHost.Pluck(db.GostClientHost.Code, &codes)
	for _, c := range codes {
		valid[c] = struct{}{}
	}
	codes = nil
	_ = db.GostClientForward.Pluck(db.GostClientForward.Code, &codes)
	for _, c := range codes {
		valid[c] = struct{}{}
	}
	codes = nil
	_ = db.GostClientTunnel.Pluck(db.GostClientTunnel.Code, &codes)
	for _, c := range codes {
		valid[c] = struct{}{}
	}
	codes = nil
	_ = db.GostClientP2P.Pluck(db.GostClientP2P.Code, &codes)
	for _, c := range codes {
		valid[c] = struct{}{}
	}
	codes = nil
	_ = db.GostClientProxy.Pluck(db.GostClientProxy.Code, &codes)
	for _, c := range codes {
		valid[c] = struct{}{}
	}

	rows, _ := db.GostTunnelHealth.Find()
	var orphan []int
	for _, r := range rows {
		if _, ok := valid[r.TunnelCode]; !ok {
			orphan = append(orphan, r.Id)
		}
	}
	if len(orphan) > 0 {
		if _, err := db.GostTunnelHealth.Where(db.GostTunnelHealth.Id.In(orphan...)).Delete(); err != nil {
			global.Logger.Warn("清理孤儿健康记录失败", zap.Error(err))
			return
		}
		global.Logger.Info("清理孤儿健康记录", zap.Int("count", len(orphan)))
	}
}

// cleanupOrphanHealthTask 周期兜底清理孤儿健康记录（独立于健康探测开关）。
func cleanupOrphanHealthTask() {
	db, _, _ := repository.Get("")
	cleanupOrphanHealth(db)
}

// probeHTTP 经节点 HTTP 入口探测 host 隧道（服务器本地，绕过外网拦截）。
// 返回 (可达性, 注册态提示, 错误)：可达性 1可达 2不可达 0未探测；
// 注册态提示 1已注册 2未注册 0无法判定（连接失败时不臆断注册态）。
func probeHTTP(node *model.GostNode, hostHeader string, timeout time.Duration) (int, int, string) {
	ip, _ := node.GetOriginAddress()
	if ip == "" || node.HttpPort == "" || hostHeader == "" {
		return 0, 0, ""
	}
	url := fmt.Sprintf("http://%s:%s/", ip, node.HttpPort)
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return 2, 0, err.Error()
	}
	req.Host = hostHeader
	client := &http.Client{Timeout: timeout}
	resp, err := client.Do(req)
	if err != nil {
		return 2, 0, "探测失败:" + err.Error()
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode >= 500 {
		// frps 已把请求路由到上游（说明代理已注册），只是上游返回 5xx。
		return 2, 1, fmt.Sprintf("上游返回 %d", resp.StatusCode)
	}
	if resp.StatusCode == 404 && isFrp404Body(body) {
		// frps 自身 404 页（内置或平台自定义）→ 该域名无代理注册。
		return 2, 2, "frp 未找到转发(404)"
	}
	// 上游正常响应（含上游自身的 404 等）→ 代理已注册且后端可达。
	return 1, 1, ""
}

// isFrp404Body 判定404响应体是否为frps自身页面：内置页含"frp"字样；
// 平台自定义页可能不含该字样，用配置内容前256字节匹配（探测body截断4096，长页面仍可命中）。
func isFrp404Body(body []byte) bool {
	if strings.Contains(strings.ToLower(string(body)), "frp") {
		return true
	}
	if global.Cache == nil {
		return false
	}
	var cfg model.SystemConfigGost
	cache2.GetSystemConfigGost(&cfg)
	custom := strings.TrimSpace(cfg.Custom404Page)
	if custom == "" {
		return false
	}
	if len(custom) > 256 {
		custom = custom[:256]
	}
	return strings.Contains(strings.TrimSpace(string(body)), custom)
}

// probeTCP 探测 forward 隧道远端端口可达性。
// 返回 (可达性, 注册态提示, 错误)：端口可连 → frps 已绑定该端口（代理已注册）。
func probeTCP(node *model.GostNode, port string, timeout time.Duration) (int, int, string) {
	ip, _ := node.GetOriginAddress()
	if ip == "" || port == "" {
		return 0, 0, ""
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(ip, port), timeout)
	if err != nil {
		return 2, 0, "端口不可达:" + err.Error()
	}
	_ = conn.Close()
	return 1, 1, ""
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 2
}

// decideHealth 由三态判定综合健康状态：在线且已注册且后端非不可达 → 健康，否则异常。
func decideHealth(online, registered bool, reachable int) int {
	if online && registered && reachable != 2 {
		return model.TUNNEL_HEALTH_HEALTHY
	}
	return model.TUNNEL_HEALTH_ABNORMAL
}
