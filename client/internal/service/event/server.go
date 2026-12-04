package event

import (
	service "github.com/fatedier/frp/package"
	"github.com/fatedier/frp/package/frps"
	"github.com/lesismal/arpc"
	"gostc-sub/pkg/keylock"
	"time"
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
