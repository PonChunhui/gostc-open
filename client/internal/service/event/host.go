package event

import (
	v1 "github.com/fatedier/frp/pkg/config/v1"
	"github.com/lesismal/arpc"
	"gostc-sub/internal/service/frpcmgr"
	"gostc-sub/pkg/keylock"
	"os"
	"strconv"
)

func HostHandle(client *arpc.Client, callback func(key, updateTag string), checkUpdate func(key, updateTag string) bool) {
	client.Handler.Handle("host_config", func(c *arpc.Context) {
		var req HostConfig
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
		if err := ApplyHost(req); err != nil {
			_ = c.Write(err.Error())
			return
		}
		// F：应用成功后持久化原始请求，供离线启动回放。
		CacheSave(req.Key, "host", req)
		callback(req.Key, req.UpdateTag)
		_ = c.Write("success")
	})
}

// ApplyHost 构建并应用域名解析隧道（推送与离线回放共用）。
func ApplyHost(req HostConfig) error {
	if req.IsHttps {
		req.Http.Plugin = v1.TypedClientPluginOptions{
			Type: v1.PluginHTTP2HTTPS,
			ClientPluginOptions: &v1.HTTP2HTTPSPluginOptions{
				Type:      v1.PluginHTTP2HTTPS,
				LocalAddr: req.Http.LocalIP + ":" + strconv.Itoa(req.Http.LocalPort),
			},
		}
	}
	var proxyCfgs []v1.ProxyConfigurer
	if req.Http.Name != "" {
		proxyCfgs = append(proxyCfgs, req.Http.To())
	}
	req.BaseCfg.Transport.ProxyURL = os.Getenv("GOSTC_TRANSPORT_PROXY_URL")
	return frpcmgr.Apply(req.Key, frpcmgr.Config{Common: req.BaseCfg, ProxyCfgs: proxyCfgs})
}
