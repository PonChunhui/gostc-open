package event

import (
	"os"
	"path/filepath"
	"time"

	service "github.com/fatedier/frp/package"
	"github.com/fatedier/frp/package/frps"
	v1 "github.com/fatedier/frp/pkg/config/v1"
	"github.com/lesismal/arpc"
	"gostc-sub/pkg/keylock"
)

// ServerHandle 处理节点 frps 配置推送。
// pluginAddr 是节点本地插件代理地址（未启用时为面板地址），用于改写 HTTPPlugins.Addr。
func ServerHandle(client *arpc.Client, pluginAddr string, callback func(key, updateTag string), checkUpdate func(key, updateTag string) bool) {
	client.Handler.Handle("server_config", func(c *arpc.Context) {
		var req ServerConfig
		if err := c.Bind(&req); err != nil {
			_ = c.Write(err.Error())
			return
		}

		// B2：同 key 串行化，避免并发 Del/Set 触发二次 Stop panic（节点 frps 与 frpc 同理）
		mu := keylock.Get(req.Key)
		mu.Lock()
		defer mu.Unlock()

		if !checkUpdate(req.Key, req.UpdateTag) {
			_ = c.Write("success")
			return
		}

		if err := ApplyServer(req, pluginAddr); err != nil {
			_ = c.Write(err.Error())
			return
		}
		// F：应用成功后持久化原始请求，供离线启动回放。
		CacheSave(req.Key, "server", req)
		callback(req.Key, req.UpdateTag)
		_ = c.Write("success")
	})
}

// applyPluginAddr 把所有 HTTP 插件的 Addr 改写为 pluginAddr。
// 先拷贝切片再改：ApplyServer 的 req 是按值传入的，但 HTTPPlugins 是切片，
// 直接改元素会污染调用方的 req，导致 CacheSave 把本机代理端口写进离线缓存。
func applyPluginAddr(cfg *v1.ServerConfig, pluginAddr string) {
	if pluginAddr == "" || len(cfg.HTTPPlugins) == 0 {
		return
	}
	hooks := make([]v1.HTTPPluginOptions, len(cfg.HTTPPlugins))
	copy(hooks, cfg.HTTPPlugins)
	for i := range hooks {
		hooks[i].Addr = pluginAddr
	}
	cfg.HTTPPlugins = hooks
}

// ApplyServer 构建并启动节点 frps（推送与离线回放共用）。
func ApplyServer(req ServerConfig, pluginAddr string) error {
	service.Del(req.Key)
	time.Sleep(time.Second)
	applyPluginAddr(&req.ServerConfig, pluginAddr)
	// G 加固：frps 自动生成 SSH 主机密钥时不会创建父目录，新节点首启 data/ 不存在
	// 会导致 NewService 失败（且 frp 错误路径不释放已建监听，端口被僵尸占用）。
	// 这里预先确保密钥父目录存在。
	if p := req.ServerConfig.SSHTunnelGateway.AutoGenPrivateKeyPath; p != "" {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
	}
	// 自定义404页面：启动frps前把平台下发的HTML写盘（frps每次请求重读文件）。
	if p := req.ServerConfig.Custom404Page; p != "" && req.Custom404Content != "" {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, []byte(req.Custom404Content), 0o644); err != nil {
			return err
		}
	} else if req.ServerConfig.Custom404Page == "" {
		// 禁用时清理残留文件（尽力而为，路径未设置即不会被读取）。
		_ = os.Remove(filepath.Join("data", "custom_404.html"))
	}
	svc, err := frps.NewService(req.ServerConfig)
	if err != nil {
		return err
	}
	if err := svc.Start(); err != nil {
		return err
	}
	if err := service.Set(req.Key, svc); err != nil {
		svc.Stop()
		return err
	}
	return nil
}
