package event

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"gostc-sub/internal/common"
)

// marshalAddressable 以可寻址指针序列化请求。
// 事件结构内嵌 v1 配置，其 BandwidthQuantity.MarshalJSON 为指针接收者：
// 直接 marshal 值会退化成 {}（不可寻址），回放时 UnmarshalJSON 期望字符串而报错。
// 经指针序列化与平台推送的 JSON 形态一致，保证回放与首次应用走同一解析路径。
func marshalAddressable(req any) ([]byte, error) {
	v := reflect.ValueOf(req)
	if !v.IsValid() {
		return json.Marshal(req)
	}
	if v.Kind() == reflect.Ptr {
		return json.Marshal(req)
	}
	p := reflect.New(v.Type())
	p.Elem().Set(v)
	return json.Marshal(p.Interface())
}

// F：离线配置缓存。配置应用成功后把原始请求持久化到 data/frpc-cache/<key>.json，
// 下次启动即使连不上平台也回放缓存，隧道自愈不依赖平台可达性。
// 平台恢复连接后以期望态对账（C2/C6）为准：补推缺失、清理多余。

type cacheEntry struct {
	// Entries 同一 key 下多种配置类型共存，
	// 避免单 kind 单文件相互覆盖导致回放丢配置。
	Entries map[string]json.RawMessage `json:"entries"`
	// 兼容旧版单 kind 文件。
	Kind string          `json:"kind,omitempty"`
	Req  json.RawMessage `json:"req,omitempty"`
}

// cacheKindsOrder 回放顺序：配置先于依赖它的衍生配置。
var cacheKindsOrder = []string{"host", "forward", "tunnel", "proxy", "p2p", "custom_cfg", "server"}

func cacheDir() string {
	return filepath.Join("data", "frpc-cache")
}

// cachePath 校验 key 合法性，防止路径穿越；非法 key 返回空串。
func cachePath(key string) string {
	if key == "" || strings.ContainsAny(key, "/\\") || strings.Contains(key, "..") {
		return ""
	}
	return filepath.Join(cacheDir(), key+".json")
}

// CacheSave 应用成功后落盘（tmp+rename 原子写）。失败仅记日志，不影响主流程。
func CacheSave(key, kind string, req any) {
	path := cachePath(key)
	if path == "" {
		return
	}
	raw, err := marshalAddressable(req)
	if err != nil {
		return
	}
	entry := cacheEntry{Entries: map[string]json.RawMessage{}}
	if old, err := os.ReadFile(path); err == nil {
		var prev cacheEntry
		if json.Unmarshal(old, &prev) == nil {
			if prev.Entries != nil {
				entry.Entries = prev.Entries
			} else if prev.Kind != "" && len(prev.Req) > 0 {
				entry.Entries[prev.Kind] = prev.Req
			}
		}
	}
	entry.Entries[kind] = raw
	data, err := json.Marshal(entry)
	if err != nil {
		return
	}
	if err := os.MkdirAll(cacheDir(), 0o755); err != nil {
		common.Logger.AddLog("client", key+" 离线缓存目录创建失败: "+err.Error())
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		common.Logger.AddLog("client", key+" 离线缓存写入失败: "+err.Error())
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		common.Logger.AddLog("client", key+" 离线缓存落盘失败: "+err.Error())
		_ = os.Remove(tmp)
	}
}

// CacheDelete 隧道删除时同步清理缓存。
func CacheDelete(key string) {
	path := cachePath(key)
	if path == "" {
		return
	}
	_ = os.Remove(path)
}

// CacheLoadAll 读取全部缓存条目（key→entry）；损坏条目跳过并清理。
func CacheLoadAll() map[string]cacheEntry {
	result := make(map[string]cacheEntry)
	entries, err := os.ReadDir(cacheDir())
	if err != nil {
		return result
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		key := strings.TrimSuffix(e.Name(), ".json")
		path := cachePath(key)
		if path == "" {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var entry cacheEntry
		if err := json.Unmarshal(data, &entry); err != nil {
			_ = os.Remove(path)
			continue
		}
		if entry.Entries == nil {
			entry.Entries = map[string]json.RawMessage{}
			if entry.Kind != "" && len(entry.Req) > 0 {
				entry.Entries[entry.Kind] = entry.Req
			}
		}
		if len(entry.Entries) == 0 {
			_ = os.Remove(path)
			continue
		}
		result[key] = entry
	}
	return result
}

// ReplayEntry 回放单条缓存（调用方须持有该 key 的 keylock）。
// httpUrl 仅 server（节点 frps）类型需要；返回应用的 UpdateTag。
func ReplayEntry(kind string, raw json.RawMessage, httpUrl string) (updateTag string, err error) {
	switch kind {
	case "host":
		var req HostConfig
		if err := json.Unmarshal(raw, &req); err != nil {
			return "", err
		}
		return req.UpdateTag, ApplyHost(req)
	case "forward":
		var req ForwardConfig
		if err := json.Unmarshal(raw, &req); err != nil {
			return "", err
		}
		return req.UpdateTag, ApplyForward(req)
	case "tunnel":
		var req TunnelConfig
		if err := json.Unmarshal(raw, &req); err != nil {
			return "", err
		}
		return req.UpdateTag, ApplyTunnel(req)
	case "proxy":
		var req ProxyConfig
		if err := json.Unmarshal(raw, &req); err != nil {
			return "", err
		}
		return req.UpdateTag, ApplyProxy(req)
	case "p2p":
		var req P2PConfig
		if err := json.Unmarshal(raw, &req); err != nil {
			return "", err
		}
		return req.UpdateTag, ApplyP2P(req)
	case "custom_cfg":
		var req CustomCfgConfig
		if err := json.Unmarshal(raw, &req); err != nil {
			return "", err
		}
		return req.UpdateTag, ApplyCustomCfg(req)
	case "server":
		var req ServerConfig
		if err := json.Unmarshal(raw, &req); err != nil {
			return "", err
		}
		return req.UpdateTag, ApplyServer(req, httpUrl)
	default:
		return "", fmt.Errorf("未知缓存类型: %s", kind)
	}
}

// ReplayAll 按固定顺序回放同一 key 下的全部配置类型。
// skip 返回 true 的类型跳过（如客户端跳过节点侧 server）。
// 返回主配置的 UpdateTag（供期望态对账）；无主配置时返回最后一个成功 tag。
func ReplayAll(entry cacheEntry, httpUrl string, skip func(kind string) bool) (updateTag string, err error) {
	for _, kind := range cacheKindsOrder {
		raw, ok := entry.Entries[kind]
		if !ok || (skip != nil && skip(kind)) {
			continue
		}
		tag, e := ReplayEntry(kind, raw, httpUrl)
		if e != nil {
			return updateTag, e
		}
		updateTag = tag
	}
	return updateTag, nil
}
