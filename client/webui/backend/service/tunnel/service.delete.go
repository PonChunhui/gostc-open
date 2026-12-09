package service

import (
	service2 "gostc-sub/internal/service"
	"gostc-sub/webui/backend/global"
)

type DeleteReq struct {
	Key string `binding:"required" json:"key"`
}

func (*service) Delete(req DeleteReq) error {
	if err := global.TunnelFS.Delete(req.Key); err != nil {
		return err
	}
	tunnel, ok := global.TunnelMap.Load(req.Key)
	if ok {
		tunnel.(service2.Service).Stop()
		// A2：删除时同步移除实例，避免重建同 key 时复用旧配置/状态
		global.TunnelMap.Delete(req.Key)
	}
	return nil
}
