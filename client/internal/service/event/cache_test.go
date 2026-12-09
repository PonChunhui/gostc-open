package event

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	v1 "github.com/fatedier/frp/pkg/config/v1"
)

// TestCacheSaveLoadDelete F：缓存写入→读取→删除闭环与路径安全。
func TestCacheSaveLoadDelete(t *testing.T) {
	t.Chdir(t.TempDir())

	req := TunnelConfig{Key: "tunnel-key", UpdateTag: "tag1", BaseCfg: v1.ClientCommonConfig{ServerAddr: "127.0.0.1", ServerPort: 7000}}
	CacheSave(req.Key, "tunnel", req)
	all := CacheLoadAll()
	entry, ok := all["tunnel-key"]
	if !ok || entry.Entries["tunnel"] == nil {
		t.Fatalf("expected tunnel entry, got %+v", all)
	}
	var back TunnelConfig
	if err := json.Unmarshal(entry.Entries["tunnel"], &back); err != nil {
		t.Fatalf("roundtrip unmarshal: %v", err)
	}
	if back.UpdateTag != "tag1" || back.BaseCfg.ServerPort != 7000 {
		t.Fatalf("roundtrip mismatch: %+v", back)
	}

	CacheDelete("tunnel-key")
	if _, ok := CacheLoadAll()["tunnel-key"]; ok {
		t.Fatal("entry should be deleted")
	}
}

// TestCacheSaveSkipsUnsafeKeys 防止 key 越权写文件（非法 key 静默跳过）。
func TestCacheSaveSkipsUnsafeKeys(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, key := range []string{"", "../evil", "a/b", `a\b`, ".."} {
		CacheSave(key, "tunnel", TunnelConfig{})
	}
	if len(CacheLoadAll()) != 0 {
		t.Fatal("unsafe keys must not produce cache entries")
	}
	if _, err := os.Stat(filepath.Join("..", "evil.json")); !os.IsNotExist(err) {
		t.Fatal("path traversal file must not exist")
	}
}

// TestCacheLoadAllSkipsCorrupt 损坏条目跳过并删除，不影响其他隧道回放。
func TestCacheLoadAllSkipsCorrupt(t *testing.T) {
	t.Chdir(t.TempDir())
	CacheSave("good", "proxy", ProxyConfig{Key: "good", UpdateTag: "t"})
	dir := cacheDir()
	if err := os.WriteFile(filepath.Join(dir, "bad.json"), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	all := CacheLoadAll()
	if _, ok := all["good"]; !ok {
		t.Fatal("good entry lost")
	}
	if _, ok := all["bad"]; ok {
		t.Fatal("corrupt entry should be skipped")
	}
	if _, err := os.Stat(filepath.Join(dir, "bad.json")); !os.IsNotExist(err) {
		t.Fatal("corrupt file should be removed")
	}
}

// TestReplayEntryUnknownKind 未知类型报错而非静默。
func TestReplayEntryUnknownKind(t *testing.T) {
	if _, err := ReplayEntry("bogus", json.RawMessage(`{}`), ""); err == nil {
		t.Fatal("expected error for unknown kind")
	}
}

// TestCacheMultiKindCoexist 同一 key 多类型共存不互相覆盖（server 与 custom_cfg）。
func TestCacheMultiKindCoexist(t *testing.T) {
	t.Chdir(t.TempDir())
	CacheSave("dev", "server", map[string]any{"key": "dev", "updateTag": "cfg"})
	CacheSave("dev", "custom_cfg", map[string]any{"key": "dev", "updateTag": "custom"})
	entry, ok := CacheLoadAll()["dev"]
	if !ok {
		t.Fatal("entry missing")
	}
	if entry.Entries["server"] == nil || entry.Entries["custom_cfg"] == nil {
		t.Fatalf("both kinds must coexist, got %+v", entry.Entries)
	}
}

// TestCacheRoundtripWithBandwidth 限速字段（指针接收者 MarshalJSON）往返不丢失。
func TestCacheRoundtripWithBandwidth(t *testing.T) {
	t.Chdir(t.TempDir())
	req := TunnelConfig{
		Key:       "bw",
		UpdateTag: "t",
		STCP: STCPProxyConfig{
			STCPProxyConfig: v1.STCPProxyConfig{ProxyBaseConfig: v1.ProxyBaseConfig{Name: "s1", Type: "stcp"}},
			Transport:       ProxyTransport{BandwidthLimit: "1MB"},
		},
	}
	CacheSave(req.Key, "tunnel", req)
	entry, ok := CacheLoadAll()["bw"]
	if !ok {
		t.Fatal("entry missing")
	}
	var back TunnelConfig
	if err := json.Unmarshal(entry.Entries["tunnel"], &back); err != nil {
		t.Fatalf("roundtrip with bandwidth: %v", err)
	}
	if back.STCP.Transport.BandwidthLimit != "1MB" || back.STCP.ProxyBaseConfig.Name != "s1" {
		t.Fatalf("roundtrip lost fields: %+v", back.STCP)
	}
}
