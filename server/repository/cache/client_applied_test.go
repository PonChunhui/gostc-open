package cache

import (
	"path/filepath"
	"testing"
	"time"

	"server/global"
	"server/pkg/memory"
)

func setupAppliedCache(t *testing.T) {
	t.Helper()
	global.Cache = memory.NewMemory(filepath.Join(t.TempDir(), "cache.db"), time.Hour)
}

func TestClientAppliedRoundTrip(t *testing.T) {
	setupAppliedCache(t)
	SetClientApplied("c1", map[string]string{"h1": "tagA", "f1": "tagB"})
	tags, ok := GetClientApplied("c1")
	if !ok {
		t.Fatal("新鲜上报应可读取")
	}
	if tags["h1"] != "tagA" || tags["f1"] != "tagB" {
		t.Fatalf("应用态内容不符: %v", tags)
	}
	if _, ok := GetClientApplied("missing"); ok {
		t.Fatal("未上报客户端不应返回应用态")
	}
}

func TestClientAppliedDrift(t *testing.T) {
	setupAppliedCache(t)
	SetClientApplied("c1", map[string]string{})
	if n := BumpClientDrift("c1"); n != 1 {
		t.Fatalf("首次漂移应为 1，got %d", n)
	}
	if n := BumpClientDrift("c1"); n != 2 {
		t.Fatalf("第二次漂移应为 2，got %d", n)
	}
	ResetClientDrift("c1")
	if n := BumpClientDrift("c1"); n != 1 {
		t.Fatalf("清零后漂移应重新从 1 计，got %d", n)
	}
	// 上报刷新不得重置漂移计数（否则持续漂移永远到不了告警阈值）。
	BumpClientDrift("c1") // 2
	SetClientApplied("c1", map[string]string{"x": "y"})
	if n := BumpClientDrift("c1"); n != 3 {
		t.Fatalf("上报应保留漂移计数，got %d", n)
	}
}

func TestClientAppliedDel(t *testing.T) {
	setupAppliedCache(t)
	SetClientApplied("c1", map[string]string{"h1": "t"})
	DelClientApplied("c1")
	if _, ok := GetClientApplied("c1"); ok {
		t.Fatal("断连清理后不应再有应用态")
	}
}
