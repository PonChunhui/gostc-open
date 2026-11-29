package service

import (
	"os"
	"path/filepath"
	"server/global"
	"server/model"
	"server/repository/cache"
	"sort"
	"time"
)

type ListItem struct {
	Name      string `json:"name"`
	Url       string `json:"url"` // 外链URL（非空则下载页直跳外部存储，空则走本地中转）
	Size      int64  `json:"size"`
	Desc      string `json:"desc"` // 自定义安装包说明（可空，空则前端按文件名自动生成）
	UpdatedAt string `json:"updatedAt"`
}

// Dir 客户端安装包存放目录（程序所在目录下的 downloads）
func Dir() string {
	return filepath.Join(global.BASE_PATH, "downloads")
}

func (service *service) List() []ListItem {
	var cfg model.SystemConfigDownload
	cache.GetSystemConfigDownload(&cfg)
	configured := make(map[string]model.DownloadItem)
	for _, item := range cfg.List {
		if item.Name == "" {
			continue
		}
		configured[item.Name] = item
	}

	list := make([]ListItem, 0)
	// 1. 已配外链的条目（直链，按 Name 去重）
	for name, item := range configured {
		if item.Url == "" {
			continue
		}
		list = append(list, ListItem{
			Name: name,
			Url:  item.Url,
			Size: item.Size,
			Desc: item.Desc,
		})
	}
	// 2. 本地目录中未被外链覆盖的文件（本地下载兜底）
	entries, err := os.ReadDir(Dir())
	if err == nil {
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			info, err := entry.Info()
			if err != nil {
				continue
			}
			name := entry.Name()
			desc := ""
			if item, ok := configured[name]; ok {
				if item.Url != "" {
					continue
				}
				desc = item.Desc
			}
			list = append(list, ListItem{
				Name:      name,
				Size:      info.Size(),
				Desc:      desc,
				UpdatedAt: info.ModTime().Format(time.DateTime),
			})
		}
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].Name < list[j].Name
	})
	return list
}
