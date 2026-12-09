package cache

import (
	"path/filepath"
	"testing"
	"time"

	"server/global"
	"server/pkg/memory"
)

// TestClientOsRoundTrip 客户端操作系统上报存取：未上报为空、覆盖更新、与版本互不干扰。
func TestClientOsRoundTrip(t *testing.T) {
	global.Cache = memory.NewMemory(filepath.Join(t.TempDir(), "cache.db"), time.Hour)

	if got := GetClientOs("c1"); got != "" {
		t.Fatalf("未上报应为空, got %q", got)
	}

	SetClientOs("c1", "windows")
	if got := GetClientOs("c1"); got != "windows" {
		t.Fatalf("round-trip 不符, got %q", got)
	}

	// 覆盖上报（客户端换系统重连）。
	SetClientOs("c1", "linux")
	if got := GetClientOs("c1"); got != "linux" {
		t.Fatalf("覆盖后应为 linux, got %q", got)
	}

	// 与版本缓存互不干扰。
	SetClientVersion("c1", "v2.0.13")
	if got := GetClientOs("c1"); got != "linux" {
		t.Fatalf("写版本不应影响 os, got %q", got)
	}
	if got := GetClientVersion("c1"); got != "v2.0.13" {
		t.Fatalf("版本 round-trip 不符, got %q", got)
	}

	// 不同客户端互不干扰。
	SetClientOs("c2", "darwin")
	if got := GetClientOs("c1"); got != "linux" {
		t.Fatalf("c2 不应影响 c1, got %q", got)
	}
	if got := GetClientOs("c2"); got != "darwin" {
		t.Fatalf("c2 round-trip 不符, got %q", got)
	}
}
