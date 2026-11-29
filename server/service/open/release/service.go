package service

import (
	"errors"
	"fmt"
	"strings"

	"server/model"
	"server/repository"
	"server/repository/cache"
	clientversion "server/service/admin/client_version"
	downloadcfg "server/service/admin/system_config"
)

type service struct{}

var Service = &service{}

// ManifestItem 发布清单条目：一个安装包附件及其下载页/客户端版本元数据。
type ManifestItem struct {
	Name     string `json:"name" binding:"required"` // 附件文件名（下载配置按 name 匹配）
	Url      string `json:"url" binding:"required"`  // 下载直链（https）
	Size     int64  `json:"size"`                    // 字节大小
	Sha256   string `json:"sha256"`                  // 文件 SHA256（hex）；客户端版本条目必填
	Desc     string `json:"desc"`                    // 安装包说明（空则保留已有/下载页自动生成）
	CvEnable bool   `json:"cvEnable"`                // 是否登记客户端版本（自动更新）
	Platform string `json:"platform"`                // windows/linux/darwin（cvEnable 时必填）
	Arch     string `json:"arch"`                    // amd64/arm64/...（cvEnable 时必填）
}

// Manifest 发布清单：CI 发布 job 上报，服务端据此 upsert 下载配置与客户端版本。
type Manifest struct {
	Tag         string         `json:"tag" binding:"required"`
	Version     string         `json:"version" binding:"required"` // 如 v2.0.13
	Channel     string         `json:"channel"`                    // stable/beta，默认 stable
	ReleaseNote string         `json:"releaseNote"`
	Items       []ManifestItem `json:"items" binding:"required"`
}

type PublishResult struct {
	DownloadTotal  int `json:"downloadTotal"`  // 合并后下载配置条目总数
	VersionCreated int `json:"versionCreated"` // 新建客户端版本数
	VersionUpdated int `json:"versionUpdated"` // 更新客户端版本数
}

type PreviewResult struct {
	DownloadAdd    []string `json:"downloadAdd"`
	DownloadUpdate []string `json:"downloadUpdate"`
	VersionCreate  []string `json:"versionCreate"`
	VersionUpdate  []string `json:"versionUpdate"`
}

func validPlatform(p string) bool {
	return p == "windows" || p == "linux" || p == "darwin"
}

func isHexSha256(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, r := range s {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
			return false
		}
	}
	return true
}

// normalizeManifest 校验并规范化清单（channel 默认值、releaseNote 截断）。
func normalizeManifest(req *Manifest) error {
	if strings.TrimSpace(req.Tag) == "" {
		return errors.New("缺少tag")
	}
	if strings.TrimSpace(req.Version) == "" {
		return errors.New("缺少version")
	}
	if req.Channel == "" {
		req.Channel = model.CLIENT_VERSION_CHANNEL_STABLE
	}
	if req.Channel != model.CLIENT_VERSION_CHANNEL_STABLE && req.Channel != model.CLIENT_VERSION_CHANNEL_BETA {
		return errors.New("通道无效")
	}
	if len(req.Items) == 0 {
		return errors.New("清单为空")
	}
	seen := map[string]bool{}
	for i := range req.Items {
		item := &req.Items[i]
		item.Name = strings.TrimSpace(item.Name)
		if item.Name == "" {
			return errors.New("文件名不能为空")
		}
		if seen[item.Name] {
			return fmt.Errorf("文件名重复: %s", item.Name)
		}
		seen[item.Name] = true
		if !strings.HasPrefix(item.Url, "https://") {
			return fmt.Errorf("%s: 下载地址需以 https:// 开头", item.Name)
		}
		if item.Size < 0 {
			return fmt.Errorf("%s: 文件大小不能为负数", item.Name)
		}
		if item.Sha256 != "" && !isHexSha256(item.Sha256) {
			return fmt.Errorf("%s: SHA256格式错误", item.Name)
		}
		if item.CvEnable {
			if !validPlatform(item.Platform) {
				return fmt.Errorf("%s: 客户端版本需指定平台 windows/linux/darwin", item.Name)
			}
			if strings.TrimSpace(item.Arch) == "" {
				return fmt.Errorf("%s: 客户端版本需指定架构", item.Name)
			}
			if item.Sha256 == "" {
				return fmt.Errorf("%s: 客户端版本必须提供SHA256（客户端强制校验）", item.Name)
			}
		}
	}
	if note := []rune(req.ReleaseNote); len(note) > 1000 {
		req.ReleaseNote = string(note[:1000])
	}
	return nil
}

// mergeDownloadItems 按 name upsert 下载配置，保留未匹配的手工条目。
func mergeDownloadItems(existing []model.DownloadItem, items []ManifestItem) []model.DownloadItem {
	out := make([]model.DownloadItem, len(existing))
	copy(out, existing)
	idx := make(map[string]int, len(out))
	for i, it := range out {
		idx[it.Name] = i
	}
	for _, m := range items {
		if i, ok := idx[m.Name]; ok {
			out[i].Url = m.Url
			out[i].Size = m.Size
			if m.Desc != "" {
				out[i].Desc = m.Desc
			}
		} else {
			idx[m.Name] = len(out)
			out = append(out, model.DownloadItem{Name: m.Name, Url: m.Url, Size: m.Size, Desc: m.Desc})
		}
	}
	return out
}

func cvKey(version, platform, arch, channel string) string {
	return version + "/" + platform + "/" + arch + "/" + channel
}

// Preview 只读预演：返回将新增/更新的下载条目与客户端版本。
func (s *service) Preview(req Manifest) (*PreviewResult, error) {
	if err := normalizeManifest(&req); err != nil {
		return nil, err
	}
	var cur model.SystemConfigDownload
	cache.GetSystemConfigDownload(&cur)
	existing := map[string]bool{}
	for _, it := range cur.List {
		existing[it.Name] = true
	}
	result := &PreviewResult{
		DownloadAdd:    []string{},
		DownloadUpdate: []string{},
		VersionCreate:  []string{},
		VersionUpdate:  []string{},
	}
	db, _, _ := repository.Get("")
	for _, item := range req.Items {
		if existing[item.Name] {
			result.DownloadUpdate = append(result.DownloadUpdate, item.Name)
		} else {
			result.DownloadAdd = append(result.DownloadAdd, item.Name)
		}
		if !item.CvEnable {
			continue
		}
		key := cvKey(req.Version, item.Platform, item.Arch, req.Channel)
		_, err := db.SystemClientVersion.Where(
			db.SystemClientVersion.Version.Eq(req.Version),
			db.SystemClientVersion.Platform.Eq(item.Platform),
			db.SystemClientVersion.Arch.Eq(item.Arch),
			db.SystemClientVersion.Channel.Eq(req.Channel),
		).First()
		if err == nil {
			result.VersionUpdate = append(result.VersionUpdate, key)
		} else {
			result.VersionCreate = append(result.VersionCreate, key)
		}
	}
	return result, nil
}

// Publish 按清单落库：下载配置整表合并保存 + 客户端版本按 version+platform+arch+channel upsert。
// 幂等：重复上报同一清单结果一致；部分失败可修复后重报。
func (s *service) Publish(req Manifest) (*PublishResult, error) {
	if err := normalizeManifest(&req); err != nil {
		return nil, err
	}
	var cur model.SystemConfigDownload
	cache.GetSystemConfigDownload(&cur)
	merged := mergeDownloadItems(cur.List, req.Items)
	if err := downloadcfg.Service.Download(downloadcfg.DownloadReq{List: merged}); err != nil {
		return nil, err
	}
	result := &PublishResult{DownloadTotal: len(merged)}
	db, _, _ := repository.Get("")
	for _, item := range req.Items {
		if !item.CvEnable {
			continue
		}
		vr := clientversion.VersionReq{
			Version:     req.Version,
			Platform:    item.Platform,
			Arch:        item.Arch,
			DownloadURL: item.Url,
			Sha256:      item.Sha256,
			Channel:     req.Channel,
			GrayPercent: 100,
			Enable:      1,
			ReleaseNote: req.ReleaseNote,
		}
		v, err := db.SystemClientVersion.Where(
			db.SystemClientVersion.Version.Eq(req.Version),
			db.SystemClientVersion.Platform.Eq(item.Platform),
			db.SystemClientVersion.Arch.Eq(item.Arch),
			db.SystemClientVersion.Channel.Eq(req.Channel),
		).First()
		if err == nil && v != nil {
			vr.Code = v.Code
			if err := clientversion.Service.Update(vr); err != nil {
				return result, fmt.Errorf("%s: %w", item.Name, err)
			}
			result.VersionUpdated++
		} else {
			if err := clientversion.Service.Create(vr); err != nil {
				return result, fmt.Errorf("%s: %w", item.Name, err)
			}
			result.VersionCreated++
		}
	}
	return result, nil
}
