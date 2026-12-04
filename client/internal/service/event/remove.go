package event

import (
	service "github.com/fatedier/frp/package"
	"github.com/lesismal/arpc"
	"gostc-sub/internal/service/frpcmgr"
	"gostc-sub/pkg/keylock"
)

func RemoveHandle(client *arpc.Client, callback func(key string)) {
	client.Handler.Handle("remove_config", func(c *arpc.Context) {
		var req string
		if err := c.Bind(&req); err != nil {
			_ = c.Write(err.Error())
			return
		}
		// B2：与配置应用路径共用同一把 key 锁，避免 Del 与 Del/Set 并发
		mu := keylock.Get(req)
		mu.Lock()
		// 结构化隧道由 frpcmgr 自管；custom_cfg/节点 frps 仍在 wrapper 注册表。两者均幂等。
		frpcmgr.Remove(req)
		service.Del(req)
		// F：隧道删除同步清理离线缓存，避免下次启动回放已删除的隧道。
		CacheDelete(req)
		callback(req)
		mu.Unlock()
		_ = c.Write("success")
	})
}
