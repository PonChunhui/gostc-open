package service

import (
	"context"
	"errors"
	service "github.com/fatedier/frp/package"
	"github.com/lesismal/arpc"
	"gostc-sub/internal/common"
	"gostc-sub/internal/service/event"
	"gostc-sub/pkg/keylock"
	"gostc-sub/pkg/rpc_protocol/websocket"
	"net"
	"net/http"
	"sync"
	"time"
)

type Node struct {
	key          string
	proxyBaseUrl string
	generate     common.GenerateUrl
	svcMap       *sync.Map
	svcUpdateMap *sync.Map
	stopMu       sync.Mutex // A4：保护 stopFunc 的并发读写
	stopFunc     func()
}

func NewNode(url common.GenerateUrl, key, proxyBaseUrl string) *Node {
	return &Node{
		key:          key,
		proxyBaseUrl: proxyBaseUrl,
		svcMap:       &sync.Map{},
		svcUpdateMap: &sync.Map{},
		generate:     url,
	}
}

func (svc *Node) Start() error {
	if State.Get(svc.key) {
		return errors.New("客户端已在运行中")
	}
	// A4：首轮结果经 channel 传递，消除命名返回值 err 的数据竞态。
	firstResult := make(chan error, 1)
	go func() {
		State.Set(svc.key, true)
		// F：先回放离线缓存再连接平台——平台不可达时节点 frps 也能自愈。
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
			// A3：稳定运行后重置退避；正常断连同样走退避，避免紧密重连惊群。
			if time.Since(started) >= reconnectStableThreshold {
				backoff = reconnectBaseBackoff
			}
			d := jitterBackoff(backoff)
			common.Logger.AddLog("client", svc.key+"节点连接断开，"+d.String()+"后重试")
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

func (svc *Node) Stop() {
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
		service.Del(k)
		mu.Unlock()
		// A2：应用态缓存必须随服务实例一起清理，否则再启动时同 UpdateTag
		// 被 checkUpdate 拒绝，隧道静默不恢复
		svc.svcMap.Delete(k)
		svc.svcUpdateMap.Delete(k)
		return true
	})
}

func (svc *Node) IsRunning() bool {
	return State.Get(svc.key)
}

// replayCache F：启动时回放离线缓存（仅节点 frps 配置）。
// 在首轮 run 之前同步执行；应用态记入 svcUpdateMap，平台随后推送相同
// UpdateTag 会被 checkUpdate 跳过，更新则正常覆盖。
func (svc *Node) replayCache() {
	for key, entry := range event.CacheLoadAll() {
		if _, ok := svc.svcUpdateMap.Load(key); ok {
			continue
		}
		mu := keylock.Get(key)
		mu.Lock()
		tag, err := event.ReplayAll(entry, svc.generate.HttpUrl(), func(kind string) bool {
			return kind != "server" // 节点仅回放 frps
		})
		mu.Unlock()
		if err != nil {
			common.Logger.AddLog("client", key+" 节点离线缓存回放失败: "+err.Error())
			continue
		}
		svc.svcMap.Store(key, true)
		svc.svcUpdateMap.Store(key, tag)
		common.Logger.AddLog("client", key+" 节点离线缓存回放成功")
	}
}

func (svc *Node) run() (err error) {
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
	defer client.Stop()
	// A4：每轮 run 派生 context，ping 随其取消及时退出，避免 goroutine 累积。
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// A4：注册失败错误经 mutex 保护传递，消除回调写命名返回值 err 的竞态。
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
		}
		if svc.proxyBaseUrl != "" {
			data["domain"] = "1"
		}
		var reply string
		if err := client.Call("rpc/node/reg", data, &reply, time.Second*5); err != nil {
			client.Stop()
			return
		}
		if reply != "success" {
			setRunErr(errors.New(reply))
			common.Logger.AddLog("Node", reply)
			client.Stop()
		}
	})

	// 注册事件
	if err := InitMetrics(client); err != nil {
		return err
	}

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

	event.ServerHandle(client, svc.generate.HttpUrl(), callback, checkUpdate)
	event.PortCheckHandle(client)
	event.ServerDomainHandle(client, svc.proxyBaseUrl)
	event.ServerDomainRemoveHandle(client, svc.proxyBaseUrl)
	event.StopHandle(client, func() {
		svc.Stop()
	})
	go svc.ping(ctx, client)
	svc.stopMu.Lock()
	svc.stopFunc = func() { client.Stop() }
	svc.stopMu.Unlock()
	<-stopChan
	errMu.Lock()
	e := runErr
	errMu.Unlock()
	return e
}

func (svc *Node) ping(ctx context.Context, client *arpc.Client) {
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
			_ = client.CallAsync("rpc/node/ping", nil, func(c *arpc.Context, err error) {}, time.Second*5)
		}
	}
}
