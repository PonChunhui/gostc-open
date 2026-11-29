package event

import (
	"sync"
	"time"

	"github.com/SianHH/frp-package/pkg/nathole"
	"github.com/lesismal/arpc"
	"gostc-sub/internal/common"
)

// NatReport 客户端NAT探测结果上报（rpc/client/nat_report）。
type NatReport struct {
	NatType  string `json:"natType"`  // EasyNAT / SymmetricNAT
	Behavior string `json:"behavior"` // frp行为细分，仅日志参考
}

// natProbe 进程级单例探测循环：同一STUN地址只跑一个循环，地址变化时重启。
var natProbe = struct {
	sync.Mutex
	addr string
	stop chan struct{}
}{}

// startNatProbe 在收到含STUN配置的P2P配置后启动（或维持）NAT探测循环。
// 立即探测一次，之后每10分钟复探一次（网络环境可能变化），结果上报面板。
func startNatProbe(client *arpc.Client, stunAddr string) {
	if stunAddr == "" {
		return
	}
	natProbe.Lock()
	defer natProbe.Unlock()
	if natProbe.addr == stunAddr && natProbe.stop != nil {
		return
	}
	if natProbe.stop != nil {
		close(natProbe.stop)
	}
	stop := make(chan struct{})
	natProbe.addr = stunAddr
	natProbe.stop = stop
	go func() {
		probeNAT(client, stunAddr)
		ticker := time.NewTicker(10 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				probeNAT(client, stunAddr)
			}
		}
	}()
}

// probeNAT 复用frp的nathole.Prepare与frpc打洞前完全一致的探测逻辑：
// 同一UDP socket向STUN服务器及其OTHER-ADDRESS各发一次Binding请求，
// 按两次映射地址是否变化分类NAT。探测失败不上报（保留面板最近一次结果）。
func probeNAT(client *arpc.Client, stunAddr string) {
	result, err := nathole.Prepare([]string{stunAddr}, nathole.PrepareOptions{DisableAssistedAddrs: true})
	if err != nil {
		common.Logger.AddLog("nat", "NAT探测失败："+err.Error())
		return
	}
	_ = result.ListenConn.Close()

	natType := result.NatType
	if natType == nathole.HardNAT {
		natType = "SymmetricNAT"
	}
	common.Logger.AddLog("nat", "NAT探测结果："+natType+"（behavior="+result.Behavior+"）")
	_ = client.CallAsync("rpc/client/nat_report", NatReport{
		NatType:  natType,
		Behavior: result.Behavior,
	}, func(c *arpc.Context, err error) {}, time.Second*5)
}
