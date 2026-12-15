package rpc

import (
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/lesismal/arpc"
	arpcLog "github.com/lesismal/arpc/log"
	cache2 "github.com/patrickmn/go-cache"
	"go.uber.org/zap"
	"net"
	"server/global"
	"server/model"
	"server/pkg/crypto"
	"server/pkg/rpc_protocol/websocket"
	"server/repository"
	cache3 "server/repository/cache"
	"server/service/common/ban"
	"server/service/engine"
	"strings"
	"time"
)

func checkRegister(client *arpc.Client) {
	time.Sleep(time.Second * 120)
	_, ok := client.Get("registered")
	if !ok {
		_ = client.Notify("stop", "客户端连接注册超时", time.Second*5)
		time.Sleep(time.Second * 2)
		client.Stop()
	}
}

func InitFrp(ginEngine *gin.Engine, ln net.Listener) {
	if global.MODE == "dev" {
		arpcLog.SetLevel(arpcLog.LevelDebug)
	} else {
		arpcLog.SetLevel(arpcLog.LevelNone)
	}
	rpcServer := arpc.NewServer()
	// 一期 FR1：arpc 读超时由硬编码 50s 改为可配置（默认 20s），加快静默断连发现。
	rpcServer.Handler.SetReadTimeout(time.Duration(global.Config.Health.ReadTimeoutSecOr()) * time.Second)
	rpcServer.Handler.HandleConnected(func(client *arpc.Client) {
		go checkRegister(client)
	})
	rpcServer.Handler.HandleDisconnected(func(client *arpc.Client) {
		fmt.Println("HandleDisconnected")
		code, ok := client.Get("code")
		if ok {
			cache3.SetClientOnline(code.(string), false, cache2.NoExpiration)
			cache3.SetNodeOnline(code.(string), false, cache2.NoExpiration)
			cache3.DelNodeLoad(code.(string))
			cache3.DelClientApplied(code.(string))     // C2：断连清理应用态，避免陈旧上报参与对账
			cache3.DelClientRunning(code.(string))     // D2：断连清理运行态
			cache3.DelClientProxyStatus(code.(string)) // A：断连清理代理状态
			engine.StopPushWorker(code.(string))       // C4：关闭推送 worker，避免 goroutine 泄漏
		}
	})
	rpcServer.Handler.HandleMessageDone(func(c *arpc.Client, m *arpc.Message) {
		//fmt.Println(string(m.Data()))
	})

	// 路由
	rpcServer.Handler.Handle("rpc/client/ping", func(c *arpc.Context) {
		code, ok := c.Client.Get("code")
		if ok {
			cache3.SetClientOnline(code.(string), true, cache2.NoExpiration)
		}
		_ = c.Write("success")
	})
	// 客户端NAT探测上报：更新该客户端全部P2P隧道的最近NAT类型（预检展示用）。
	rpcServer.Handler.Handle("rpc/client/nat_report", func(c *arpc.Context) {
		var req NatReportReq
		if err := c.Bind(&req); err != nil {
			_ = c.Write(err.Error())
			return
		}
		code, ok := c.Client.Get("code")
		if !ok {
			_ = c.Write("未注册")
			return
		}
		switch req.NatType {
		case "EasyNAT", "SymmetricNAT", "Unknown":
		default:
			_ = c.Write("NAT类型无效")
			return
		}
		db, _, _ := repository.Get("")
		_, _ = db.GostClientP2P.Where(db.GostClientP2P.ClientCode.Eq(code.(string))).UpdateSimple(
			db.GostClientP2P.NatType.Value(req.NatType),
		)
		_ = c.Write("success")
	})
	// C2：客户端应用态上报（key→已应用 UpdateTag 摘要），供期望态对账比对。
	// 旧客户端不发此消息时，服务端退化为现有 reg 重推 + pending 队列对账，向后兼容。
	rpcServer.Handler.Handle("rpc/client/report", func(c *arpc.Context) {
		var raw map[string]any
		if err := c.Bind(&raw); err != nil {
			_ = c.Write(err.Error())
			return
		}
		code, ok := c.Client.Get("code")
		if !ok {
			_ = c.Write("未注册")
			return
		}
		// 兼容两种上报格式：旧客户端直接发 key→tag 映射；新客户端发 {tags, running}（D2 运行态）。
		tags := make(map[string]string)
		var running map[string]bool
		var proxyStatus map[string][]cache3.ProxyStatus
		if tagsRaw, ok := raw["tags"].(map[string]any); ok {
			for k, v := range tagsRaw {
				if s, ok := v.(string); ok {
					tags[k] = s
				}
			}
			if runRaw, ok := raw["running"].(map[string]any); ok {
				running = make(map[string]bool)
				for k, v := range runRaw {
					if b, ok := v.(bool); ok {
						running[k] = b
					}
				}
			}
			// A：代理级工作状态（可选字段，旧客户端不发）。
			if statusRaw, ok := raw["status"].(map[string]any); ok {
				proxyStatus = make(map[string][]cache3.ProxyStatus)
				for k, v := range statusRaw {
					listRaw, ok := v.([]any)
					if !ok {
						continue
					}
					var list []cache3.ProxyStatus
					for _, item := range listRaw {
						m, ok := item.(map[string]any)
						if !ok {
							continue
						}
						ps := cache3.ProxyStatus{}
						ps.Name, _ = m["name"].(string)
						ps.Type, _ = m["type"].(string)
						ps.Phase, _ = m["phase"].(string)
						ps.Err, _ = m["err"].(string)
						ps.RemoteAddr, _ = m["remoteAddr"].(string)
						if ps.Name != "" {
							list = append(list, ps)
						}
					}
					if len(list) > 0 {
						proxyStatus[k] = list
					}
				}
			}
		} else {
			for k, v := range raw {
				if s, ok := v.(string); ok {
					tags[k] = s
				}
			}
		}
		cache3.SetClientOnline(code.(string), true, cache2.NoExpiration)
		cache3.SetClientApplied(code.(string), tags)
		if running != nil {
			cache3.SetClientRunning(code.(string), running)
		}
		if proxyStatus != nil {
			cache3.SetClientProxyStatus(code.(string), proxyStatus)
		}
		_ = c.Write("success")
	})
	rpcServer.Handler.Handle("rpc/node/ping", func(c *arpc.Context) {
		code, ok := c.Client.Get("code")
		if ok {
			cache3.SetNodeOnline(code.(string), true, cache2.NoExpiration)
		}
		_ = c.Write("success")
	})
	rpcServer.Handler.Handle("rpc/node/load", func(c *arpc.Context) {
		var req NodeLoadReq
		if err := c.Bind(&req); err != nil {
			_ = c.Write(err.Error())
			return
		}
		code, ok := c.Client.Get("code")
		if ok {
			cache3.SetNodeOnline(code.(string), true, cache2.NoExpiration)
			cache3.SetNodeLoad(code.(string), cache3.NodeLoad{
				ClientCount:     req.ClientCount,
				TunnelCount:     req.TunnelCount,
				ConnectionCount: req.ConnectionCount,
			}, time.Minute)
		}
		_ = c.Write("success")
	})
	rpcServer.Handler.Handle("rpc/client/reg", func(c *arpc.Context) {
		var reply = make(map[string]string)
		if err := c.Bind(&reply); err != nil {
			_ = c.Write(err.Error())
			return
		}
		key := reply["key"]
		version := reply["version"]
		os := reply["os"]
		if key == "" {
			_ = c.Write("no key")
			return
		}

		client := c.Client
		client.Set("key", key)
		client.Set("version", version)
		client.Set("os", os)
		client.Set("registered", 1)

		db, _, _ := repository.Get("")
		gostClient, _ := db.GostClient.Where(db.GostClient.Key.Eq(key)).First()
		if gostClient == nil {
			gostClient = &model.GostClient{}
		}
		if gostClient.Code != "" && ban.UserBanned(gostClient.UserCode) {
			_ = c.Write("账号已被封禁")
			return
		}

		value, ok := engine.EngineRegistry.Get(gostClient.Code)
		if ok {
			value.GetClient().Stop("客户端已在别处连接")
			engine.StopPushWorker(gostClient.Code) // C4：踢旧连接时关闭其推送 worker
			time.Sleep(time.Second * 2)
		}

		e := engine.NewARpcClientEngine(gostClient.Code, client)
		clientEngine := engine.NewClientEngine(gostClient.Code, e)
		if gostClient.Code == "" {
			_ = c.Write("客户端不存在")
			return
		} else {
			engine.EngineRegistry.Set(clientEngine)
		}
		_ = c.Write("success")
		cache3.SetClientLastTime(gostClient.Code)
		cache3.SetClientOnline(gostClient.Code, true, cache2.NoExpiration)
		cache3.SetClientVersion(gostClient.Code, version)
		cache3.SetClientOs(gostClient.Code, os)
		client.Set("code", gostClient.Code)
		client.Set("userCode", gostClient.UserCode)
		engine.ClientAllConfigUpdateByClientCode(db, gostClient.Code)
	})
	rpcServer.Handler.Handle("rpc/node/reg", func(c *arpc.Context) {
		var reply = make(map[string]string)
		if err := c.Bind(&reply); err != nil {
			_ = c.Write(err.Error())
			return
		}
		key := reply["key"]
		version := reply["version"]
		domain := reply["domain"]
		domainCache := reply["domain_cache"]
		if key == "" {
			_ = c.Write("no key")
			return
		}

		client := c.Client
		client.Set("key", key)
		client.Set("version", version)
		client.Set("registered", 1)

		db, _, _ := repository.Get("")

		gostNode, _ := db.GostNode.Where(db.GostNode.Key.Eq(key)).First()
		if gostNode == nil {
			_ = c.Write("节点不存在")
			return
		}

		value, ok := engine.EngineRegistry.Get(gostNode.Code)
		if ok {
			value.GetNode().Stop("节点已在别处连接")
			engine.StopPushWorker(gostNode.Code) // C4：踢旧连接时关闭其推送 worker
			time.Sleep(time.Second)
		}

		e := engine.NewARpcNodeEngine(gostNode.Code, "", client)
		clientEngine := engine.NewNodeEngine(gostNode.Code, e)
		if gostNode.Code == "" {
			_ = c.Write("节点不存在")
			return
		} else {
			engine.EngineRegistry.Set(clientEngine)
		}
		_ = c.Write("success")
		cache3.SetNodeOnline(gostNode.Code, true, cache2.NoExpiration)
		cache3.SetNodeVersion(gostNode.Code, version)
		cache3.SetNodeCustomDomain(gostNode.Code, domain == "1")
		cache3.SetNodeCache(gostNode.Code, domainCache == "1")
		cache3.DelNodeLoad(gostNode.Code)
		client.Set("code", gostNode.Code)
		engine.NodeConfig(db, gostNode.Code)
		// 节点注册/重连后补推网关域名路由：NodeConfig 只下发 frps 配置，不含网关路由，
		// 网关一直在线时默认子域名路由此前永不写入，导致 :http-addr 访问全部 404。
		engine.NodeGatewaySync(db, gostNode.Code)
		// 节点重连（含面板重启后）立即触发一次健康探测，由探测ground truth重建隧道注册态，
		// 避免重启后注册缓存丢失、客户端配置未变又不重新注册导致的"未注册"假象。
		if global.HealthProbeTrigger != nil {
			global.HealthProbeTrigger()
		}
	})

	rpcServer.Handler.Handle("rpc/metrics/input", func(c *arpc.Context) {
		var req TrafficOutput
		if err := c.Bind(&req); err != nil {
			_ = c.Write(err.Error())
			return
		}
		code := strings.Split(req.Name, "_")[0]
		tunnelInfo := cache3.GetTunnelInfo(code)
		go func() {
			userTotal := cache3.IncreaseObs(time.Now().Format(time.DateOnly), tunnelInfo.Code, tunnelInfo.ClientCode, tunnelInfo.NodeCode, tunnelInfo.UserCode, cache3.TunnelObs{
				InputBytes:  req.Total,
				OutputBytes: 0,
			})
			// 全局限速：越过当日阈值时立即向该用户在线客户端下发限速，不等下一轮期望态对账。
			engine.OnUserDailyTraffic(tunnelInfo.UserCode, userTotal)
		}()
		if strings.HasSuffix(req.Name, "_p2pstcp") {
			go cache3.IncreaseP2PRelay(code, req.Total)
		}
		_ = c.Write("success")
	})
	rpcServer.Handler.Handle("rpc/metrics/output", func(c *arpc.Context) {
		var req TrafficOutput
		if err := c.Bind(&req); err != nil {
			_ = c.Write(err.Error())
			return
		}
		code := strings.Split(req.Name, "_")[0]
		tunnelInfo := cache3.GetTunnelInfo(code)
		go func() {
			userTotal := cache3.IncreaseObs(time.Now().Format(time.DateOnly), tunnelInfo.Code, tunnelInfo.ClientCode, tunnelInfo.NodeCode, tunnelInfo.UserCode, cache3.TunnelObs{
				InputBytes:  0,
				OutputBytes: req.Total,
			})
			// 全局限速：越过当日阈值时立即向该用户在线客户端下发限速，不等下一轮期望态对账。
			engine.OnUserDailyTraffic(tunnelInfo.UserCode, userTotal)
		}()
		if strings.HasSuffix(req.Name, "_p2pstcp") {
			go cache3.IncreaseP2PRelay(code, req.Total)
		}
		_ = c.Write("success")
	})

	rpcServer.Handler.Handle("rpc/client/host_set_domain_certs", func(c *arpc.Context) {
		var req HostSetDomainCerts
		if err := c.Bind(&req); err != nil {
			_ = c.Write(err.Error())
			return
		}
		userCodeTemp, ok := c.Client.Get("userCode")
		if !ok {
			_ = c.Write("unknown error")
			return
		}
		userCode := userCodeTemp.(string)
		db, _, _ := repository.Get("")
		host, err := db.GostClientHost.Preload(
			db.GostClientHost.Node,
		).Where(
			db.GostClientHost.CustomDomain.Eq(req.Domain),
			db.GostClientHost.UserCode.Eq(userCode),
		).First()
		if err != nil {
			_ = c.Write("no tunnel matching the domain name was queried.")
			return
		}
		plainKey := crypto.DecryptSafe(host.CustomKey, global.Config.Encrypt.Key)
		if host.CustomCert == req.Cert && plainKey == req.Key {
			_ = c.Write("success")
			return
		}
		// 兼容旧客户端上报证书：存为存量快照（绑定 UI 已改为引用证书管理）。
		encKey, err := crypto.EncryptIfEnabled(req.Key, global.Config.Encrypt.Key)
		if err != nil {
			_ = c.Write(err.Error())
			return
		}
		host.CustomCert = req.Cert
		host.CustomKey = encKey
		if err := db.GostClientHost.Save(host); err != nil {
			_ = c.Write(err.Error())
			return
		}
		engine.NodeAddDomain(db, host.NodeCode, host.GetCustomDomain(), req.Cert, req.Key, host.CustomForceHttps)
		_ = c.Write("success")
	})

	// 入口
	ginEngine.GET("rpc/ws", func(c *gin.Context) {
		ln.(*websocket.Listener).Handler(c.Writer, c.Request)
	})

	go func() {
		if err := rpcServer.Serve(ln); err != nil {
			global.Logger.Fatal("rpc serve fail", zap.Error(err))
			panic(err)
		}
	}()
	time.Sleep(time.Second)
	global.Logger.Info("rpc server on address: " + global.Config.Address)
}

type TrafficOutput struct {
	Name      string
	ProxyType string
	Total     int64
}

type NodeLoadReq struct {
	ClientCount     int64 `json:"clientCount"`
	TunnelCount     int64 `json:"tunnelCount"`
	ConnectionCount int64 `json:"connectionCount"`
}

type HostSetDomainCerts struct {
	Domain string `json:"domain"`
	Cert   string `json:"cert"`
	Key    string `json:"key"`
}

type NatReportReq struct {
	NatType  string `json:"natType"`
	Behavior string `json:"behavior"`
}
