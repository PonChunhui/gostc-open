package service

import (
	"errors"
	"go.uber.org/zap"
	"server/model"
	"server/repository"
	"server/repository/cache"
	"server/repository/query"
	"strings"
)

type DownloadReq struct {
	List []model.DownloadItem `json:"list"`
}

func (service *service) Download(req DownloadReq) error {
	for _, item := range req.List {
		if strings.TrimSpace(item.Name) == "" {
			return errors.New("文件名不能为空")
		}
		if item.Url != "" && !strings.HasPrefix(item.Url, "http://") && !strings.HasPrefix(item.Url, "https://") {
			return errors.New("外链需以 http:// 或 https:// 开头")
		}
		if item.Size < 0 {
			return errors.New("文件大小不能为负数")
		}
	}
	db, _, log := repository.Get("")
	return db.Transaction(func(tx *query.Query) error {
		_, _ = tx.SystemConfig.Where(tx.SystemConfig.Kind.Eq(model.SYSTEM_CONFIG_KIND_DOWNLOAD)).Delete()
		if err := tx.SystemConfig.Create(model.GenerateSystemConfigDownload(req.List)...); err != nil {
			log.Error("修改客户端下载配置失败", zap.Error(err))
			return errors.New("操作失败")
		}
		cache.SetSystemConfigDownload(model.SystemConfigDownload{List: req.List})
		return nil
	})
}
