package event

import (
	"errors"
	service "github.com/fatedier/frp/package"
	"github.com/fatedier/frp/package/frpc"
	"github.com/fatedier/frp/package/frps"
	v1 "github.com/fatedier/frp/pkg/config/v1"
	"github.com/lesismal/arpc"
	"gostc-sub/pkg/keylock"
	"time"
)

func CustomCfgHandle(client *arpc.Client, callback func(key, updateTag string), checkUpdate func(key, updateTag string) bool) {
	client.Handler.Handle("custom_cfg_config", func(c *arpc.Context) {
		var req CustomCfgConfig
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

		if err := ApplyCustomCfg(req); err != nil {
			// 配置隧道增强期2：应用层失败（多为配置本身错误，永久性）加前缀，
			// 服务端据此分类为不可重试——落库归因+一次性告警，不再无限重试/对账重推。
			// 旧服务端仅把前缀当普通错误文本，行为不劣化。
			_ = c.Write("apply_error: " + err.Error())
			return
		}
		// F：应用成功后持久化原始请求，供离线启动回放。
		CacheSave(req.Key, "custom_cfg", req)
		callback(req.Key, req.UpdateTag)
		_ = c.Write("success")
	})
}

// ApplyCustomCfg 应用自定义 frpc/frps 配置（推送与离线回放共用）。
func ApplyCustomCfg(req CustomCfgConfig) error {
	service.Del(req.Key)
	time.Sleep(time.Second)
	var svc service.Service
	var err error
	switch req.Type {
	case "frps":
		svc, err = frps.NewService(v1.ServerConfig{}, frps.FromBytes([]byte(req.Content)))
		if err != nil {
			return err
		}
	case "frpc":
		svc, err = frpc.NewService(v1.ClientCommonConfig{}, nil, nil, frpc.FromBytes([]byte(req.Content)))
		if err != nil {
			return err
		}
	default:
		return errors.New("unknown type")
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
