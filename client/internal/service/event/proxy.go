package event

import (
	"github.com/fatedier/frp/pkg/config/types"
	v1 "github.com/fatedier/frp/pkg/config/v1"
	"github.com/lesismal/arpc"
	"gostc-sub/internal/service/frpcmgr"
	"gostc-sub/pkg/keylock"
	"os"
)

func ProxyHandle(client *arpc.Client, callback func(key, updateTag string), checkUpdate func(key, updateTag string) bool) {
	client.Handler.Handle("proxy_config", func(c *arpc.Context) {
		var req ProxyConfig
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
		if err := ApplyProxy(req); err != nil {
			_ = c.Write(err.Error())
			return
		}
		// F：应用成功后持久化原始请求，供离线启动回放。
		CacheSave(req.Key, "proxy", req)
		callback(req.Key, req.UpdateTag)
		_ = c.Write("success")
	})
}

// ApplyProxy 构建并应用代理隧道（socks5，推送与离线回放共用）。
func ApplyProxy(req ProxyConfig) error {
	var proxyCfgs []v1.ProxyConfigurer
	if req.Name != "" {
		proxyCfgs = append(proxyCfgs, &v1.TCPProxyConfig{
			ProxyBaseConfig: v1.ProxyBaseConfig{
				Name: req.Name,
				Type: "tcp",
				Transport: v1.ProxyTransport{
					UseEncryption:  req.UseEncryption == 1,
					UseCompression: req.UseCompression == 1,
					BandwidthLimit: func() types.BandwidthQuantity {
						quantity, _ := types.NewBandwidthQuantity(req.Limiter)
						return quantity
					}(),
					BandwidthLimitMode:   "",
					ProxyProtocolVersion: "",
				},
				Metadatas: req.Metadata,
				ProxyBackend: v1.ProxyBackend{
					Plugin: v1.TypedClientPluginOptions{
						Type: "socks5",
						ClientPluginOptions: &v1.Socks5PluginOptions{
							Type:     "socks5",
							Username: req.AuthUser,
							Password: req.AuthPwd,
						},
					},
				},
			},
			RemotePort: req.Port,
		})
	}
	req.BaseCfg.Transport.ProxyURL = os.Getenv("GOSTC_TRANSPORT_PROXY_URL")
	return frpcmgr.Apply(req.Key, frpcmgr.Config{Common: req.BaseCfg, ProxyCfgs: proxyCfgs})
}
