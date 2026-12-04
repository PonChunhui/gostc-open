package event

import (
	v1 "github.com/fatedier/frp/pkg/config/v1"
	"github.com/lesismal/arpc"
	"gostc-sub/internal/service/frpcmgr"
	"gostc-sub/pkg/keylock"
	"os"
)

func TunnelHandle(client *arpc.Client, callback func(key, updateTag string), checkUpdate func(key, updateTag string) bool) {
	client.Handler.Handle("tunnel_config", func(c *arpc.Context) {
		var req TunnelConfig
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

		// B1/B2/B3：自管 frpc 生命周期（先校验后拆旧 + 失败回滚 + 监管重启）
		if err := ApplyTunnel(req); err != nil {
			_ = c.Write(err.Error())
			return
		}
		// F：应用成功后持久化原始请求，供离线启动回放。
		CacheSave(req.Key, "tunnel", req)
		callback(req.Key, req.UpdateTag)
		_ = c.Write("success")
	})
}

// ApplyTunnel 构建并应用私有隧道（推送与离线回放共用）。
func ApplyTunnel(req TunnelConfig) error {
	var proxyCfgs []v1.ProxyConfigurer
	if req.STCP.Name != "" {
		proxyCfgs = append(proxyCfgs, req.STCP.To())
	}
	if req.SUDP.Name != "" {
		proxyCfgs = append(proxyCfgs, req.SUDP.To())
	}
	req.BaseCfg.Transport.ProxyURL = os.Getenv("GOSTC_TRANSPORT_PROXY_URL")
	return frpcmgr.Apply(req.Key, frpcmgr.Config{Common: req.BaseCfg, ProxyCfgs: proxyCfgs})
}
