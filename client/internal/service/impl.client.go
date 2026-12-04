package service

import (
	"context"
	"errors"
	"github.com/fatedier/frp/package"
	"github.com/lesismal/arpc"
	"gostc-sub/internal/common"
	"gostc-sub/internal/service/event"
	"gostc-sub/internal/service/frpcmgr"
	"gostc-sub/pkg/keylock"
	"gostc-sub/pkg/rpc_protocol/websocket"
	"net"
	"net/http"
	"runtime"
	"sync"
	"time"
)

type Client struct {
	key          string
	generate     common.GenerateUrl
	core         service.Service
	svcMap       *sync.Map
	svcUpdateMap *sync.Map
	stopMu       sync.Mutex // A4：保护 stopFunc 的并发读写（run 赋值 / Stop 读取）
	stopFunc     func()
}

func NewClient(url common.GenerateUrl, key string) *Client {
	return &Client{
		key:          key,
		generate:     url,
		svcMap:       &sync.Map{},
		svcUpdateMap: &sync.Map{},
	}
}

func (svc *Client) Start() error {
	if State.Get(svc.key) {
		return errors.New("客户端已在运行中")
	}
	// A4：首轮结果经 channel 传递，消除命名返回值 err 被 goroutine 写的数据竞态。
	firstResult := make(chan error, 1)
	go func() {
		State.Set(svc.key, true)
		// F：先回放离线缓存再连接平台——平台不可达时隧道也能自愈；
		// 连接成功后平台期望态对账（C2/C6）仍是最终事实源。
		svc.replayCache()
		backoff := reconnectBaseBackoff
		first := true
		for State.Get(svc.key) {
			started := time.Now()
			err := svc.run()
			if first {
				firstResult <- err
				first = false
			}
			if !State.Get(svc.key) {
				break
			}
			// A3：连接稳定运行足够久则重置退避；正常断连（err==nil）同样走退避，避免紧密重连惊群。
			if time.Since(started) >= reconnectStableThreshold {
				backoff = reconnectBaseBackoff
			}
			d := jitterBackoff(backoff)
			common.Logger.AddLog("client", svc.key+"客户端连接断开，"+d.String()+"后重试")
			if !sleepReconnect(svc.key, d) {
				break
			}
			backoff = nextReconnectBackoff(backoff)
		}
	}()
	select {
	case err := <-firstResult:
		return err
	case <-time.After(time.Second * 2):
		return nil
	}
}

func (svc *Client) Stop() {
	State.Set(svc.key, false)
	svc.stopMu.Lock()
	fn := svc.stopFunc
	svc.stopMu.Unlock()
	if fn != nil {
		fn()
	}
	svc.svcMap.Range(func(key, value any) bool {
		k := key.(string)
		// B2：与事件应用路径共用 key 锁，避免 Stop 与推送并发触发二次 Stop panic
		mu := keylock.Get(k)
		mu.Lock()
		// 结构化隧道由 frpcmgr 自管；custom_cfg 等仍在 wrapper 注册表。两者均幂等。
		frpcmgr.Remove(k)
		service.Del(k)
		mu.Unlock()
		// A2：应用态缓存必须随服务实例一起清理，否则再启动时同 UpdateTag
		// 被 checkUpdate 拒绝，隧道静默不恢复
		svc.svcMap.Delete(k)
		svc.svcUpdateMap.Delete(k)
		return true
	})
}

func (svc *Client) IsRunning() bool {
	return State.Get(svc.key)
}

// replayCache F：启动时回放离线缓存（仅客户端隧道类型）。
// 在首轮 run 之前同步执行，避免与平台推送竞争；应用态记入 svcUpdateMap，
// 平台随后推送相同 UpdateTag 会被 checkUpdate 跳过，更新则正常覆盖。
func (svc *Client) replayCache() {
	for key, entry := range event.CacheLoadAll() {
		if entry.Kind == "server" {
			continue // 节点 frps 配置不属于客户端
		}
		if _, ok := svc.svcUpdateMap.Load(key); ok {
			continue
		}
		mu := keylock.Get(key)
		mu.Lock()
		tag, err := event.ReplayEntry(entry.Kind, entry.Req, "")
		mu.Unlock()
		if err != nil {
			common.Logger.AddLog("client", key+" 离线缓存回放失败: "+err.Error())
			continue
		}
		svc.svcMap.Store(key, true)
		svc.svcUpdateMap.Store(key, tag)
		common.Logger.AddLog("client", key+" 离线缓存回放成功")
	}
}

func (svc *Client) run() (err error) {
	if svc.key == "" {
		return errors.New("please entry key")
	}
	client, err := arpc.NewClient(func() (net.Conn, error) {
		return websocket.Dial(svc.generate.WsUrl()+"/rpc/ws", http.Header{
			"key": []string{svc.key},
		})
	})
	if err != nil {
		return err
	}
	// A1：run 退出时必须终止 arpc 客户端，取消其内置自动重连；
	// 否则旧连接后台重连成功后会反踢新连接（"已在别处连接"），客户端整体停摆
	defer client.Stop()
	// A4：每轮 run 派生 context，ping/report 随其取消及时退出，避免 goroutine 累积。
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// A4：注册失败错误经 mutex 保护传递，消除回调 goroutine 写命名返回值 err 的竞态。
	var errMu sync.Mutex
	var runErr error
	setRunErr := func(e error) {
		errMu.Lock()
		runErr = e
		errMu.Unlock()
	}
	client.Keepalive(rpcKeepalive)                // 一期 FR1：启用 keepalive，加快断连感知（A6 可配）
	client.Handler.SetReadTimeout(rpcReadTimeout) // 一期 FR1：读超时由 50s 收紧到 20s（A6 可配）
	// 缓冲 1 + 非阻塞发送：run 已返回后 defered Stop 触发的断连回调不再阻塞泄漏
	var stopChan = make(chan struct{}, 1)
	client.Handler.HandleDisconnected(func(client *arpc.Client) {
		select {
		case stopChan <- struct{}{}:
		default:
		}
	})
	// 连接成功，发送注册请求
	client.Handler.HandleConnected(func(client *arpc.Client) {
		var data = map[string]string{
			"key":     svc.key,
			"version": common.VERSION,
			"os":      runtime.GOOS,
		}
		var reply string
		if err := client.Call("rpc/client/reg", data, &reply, time.Second*5); err != nil {
			client.Stop()
			return
		}
		if reply != "success" {
			setRunErr(errors.New(reply))
			common.Logger.AddLog("Client", reply)
			client.Stop()
			return
		}
	})

	// 注册事件
	var callback = func(key, updateTag string) {
		svc.svcMap.Store(key, true)
		svc.svcUpdateMap.Store(key, updateTag)
	}
	// true:allowUpdate false:denyUpdate
	var checkUpdate = func(key, updateTag string) bool {
		if updateTag == "" {
			return true
		}
		value, ok := svc.svcUpdateMap.Load(key)
		if !ok {
			return true
		}
		u, ok := value.(string)
		if !ok {
			return true
		}
		return u != updateTag
	}
	event.PortCheckHandle(client)
	event.LoggerHandle(client)
	event.HostHandle(client, callback, checkUpdate)
	event.ForwardHandle(client, callback, checkUpdate)
	event.TunnelHandle(client, callback, checkUpdate)
	event.ProxyHandle(client, callback, checkUpdate)
	event.P2PHandle(client, callback, checkUpdate)
	event.CustomCfgHandle(client, callback, checkUpdate)
	event.StopHandle(client, func() {
		svc.Stop()
	})
	event.RemoveHandle(client, func(key string) {
		svc.svcMap.Delete(key)
		svc.svcUpdateMap.Delete(key)
	})
	go svc.ping(ctx, client)
	go svc.report(ctx, client)
	// 开启证书目录变动监听
	certWatcherDone := certWatcher(client)
	svc.stopMu.Lock()
	svc.stopFunc = func() {
		if certWatcherDone != nil {
			certWatcherDone()
		}
		client.Stop()
	}
	svc.stopMu.Unlock()
	<-stopChan
	errMu.Lock()
	e := runErr
	errMu.Unlock()
	return e
}

func (svc *Client) ping(ctx context.Context, client *arpc.Client) {
	ticker := time.NewTicker(time.Second * 15)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if err := client.CheckState(); err != nil {
			if !errors.Is(err, arpc.ErrClientReconnecting) {
				return
			}
		} else {
			_ = client.CallAsync("rpc/client/ping", nil, func(c *arpc.Context, err error) {}, time.Second*5)
		}
	}
}

// report C2：周期上报应用态（key→已应用 UpdateTag 摘要），供服务端期望态对账。
// 首轮延迟 10s 等待 reg 全量推送应用；此后每 60s 上报。客户端停止（CheckState 非重连错误）即退出，
// 随 run 的 defer client.Stop() 一并回收，不泄漏。
func (svc *Client) report(ctx context.Context, client *arpc.Client) {
	select {
	case <-ctx.Done():
		return
	case <-time.After(time.Second * 10):
	}
	ticker := time.NewTicker(time.Second * 60)
	defer ticker.Stop()
	for {
		if err := client.CheckState(); err != nil {
			if !errors.Is(err, arpc.ErrClientReconnecting) {
				return
			}
		} else {
			tags := make(map[string]string)
			svc.svcUpdateMap.Range(func(key, value any) bool {
				if k, ok := key.(string); ok {
					if v, ok := value.(string); ok {
						tags[k] = v
					}
				}
				return true
			})
			// D2：上报 frpcmgr 监管的真实运行态，作为 proxy/tunnel/p2p 健康 ground truth。
			running := make(map[string]bool)
			for _, k := range frpcmgr.Keys() {
				running[k] = frpcmgr.Has(k)
			}
			payload := map[string]any{"tags": tags, "running": running}
			// A：附带代理级工作状态（phase/err/remoteAddr），平台据此细化健康判定与错误展示。
			if status := frpcmgr.StatusSnapshot(); len(status) > 0 {
				payload["status"] = status
			}
			_ = client.CallAsync("rpc/client/report", payload, func(c *arpc.Context, err error) {}, time.Second*10)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
