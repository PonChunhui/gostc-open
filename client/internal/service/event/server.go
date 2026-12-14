package event

import (
	"os"
	"path/filepath"
	"time"

	service "github.com/fatedier/frp/package"
	"github.com/fatedier/frp/package/frps"
	"github.com/lesismal/arpc"
	"gostc-sub/pkg/keylock"
)

func ServerHandle(client *arpc.Client, httpUrl string, callback func(key, updateTag string), checkUpdate func(key, updateTag string) bool) {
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

		if err := ApplyServer(req, httpUrl); err != nil {
			_ = c.Write(err.Error())
			return
		}
		// F：应用成功后持久化原始请求，供离线启动回放。
		CacheSave(req.Key, "server", req)
		callback(req.Key, req.UpdateTag)
		_ = c.Write("success")
	})
}

// ApplyServer 构建并启动节点 frps（推送与离线回放共用）。
func ApplyServer(req ServerConfig, httpUrl string) error {
	service.Del(req.Key)
	time.Sleep(time.Second)
	for i := 0; i < len(req.ServerConfig.HTTPPlugins); i++ {
		req.ServerConfig.HTTPPlugins[i].Addr = httpUrl
	}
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
