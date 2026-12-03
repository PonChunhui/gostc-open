package event

import (
	v1 "github.com/SianHH/frp-package/pkg/config/v1"
	"github.com/lesismal/arpc"
	"gostc-sub/internal/service/frpcmgr"
	"gostc-sub/pkg/keylock"
	"os"
)

func P2PHandle(client *arpc.Client, callback func(key, updateTag string), checkUpdate func(key, updateTag string) bool) {
	client.Handler.Handle("p2p_config", func(c *arpc.Context) {
		var req P2PConfig
		if err := c.Bind(&req); err != nil {
			_ = c.Write(err.Error())
			return
		}

		// B2：同 key 串行化，避免并发 Del/Set 触发二次 Stop panic
		mu := keylock.Get(req.Key)
		mu.Lock()
		defer mu.Unlock()

		if !checkUpdate(req.Key, req.UpdateTag) {
			_ = c.Write("success")
			return
		}

		var proxyCfgs []v1.ProxyConfigurer
		if req.XTCP.Name != "" {
			proxyCfgs = append(proxyCfgs, req.XTCP.To())
		}
		if req.STCP.Name != "" {
			proxyCfgs = append(proxyCfgs, req.STCP.To())
		}
		req.BaseCfg.Transport.ProxyURL = os.Getenv("GOSTC_TRANSPORT_PROXY_URL")
		// B1/B2/B3：自管 frpc 生命周期（先校验后拆旧 + 失败回滚 + 监管重启）
		if err := frpcmgr.Apply(req.Key, frpcmgr.Config{Common: req.BaseCfg, ProxyCfgs: proxyCfgs}); err != nil {
			_ = c.Write(err.Error())
			return
		}
		callback(req.Key, req.UpdateTag)
		startNatProbe(client, req.BaseCfg.NatHoleSTUNServer)
		_ = c.Write("success")
	})
}
