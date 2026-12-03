package cache

import (
	"path/filepath"
	"testing"
	"time"

	"server/global"
	"server/pkg/memory"
)

// TestClientRunningRoundTrip D2：运行态上报存取、新鲜度与断连清理。
func TestClientRunningRoundTrip(t *testing.T) {
	global.Cache = memory.NewMemory(filepath.Join(t.TempDir(), "cache.db"), time.Hour)

	if _, fresh := GetClientRunning("c1"); fresh {
		t.Fatal("未上报不应有新鲜运行态")
	}

	SetClientRunning("c1", map[string]bool{"t1": true, "t2": false})
	m, fresh := GetClientRunning("c1")
	if !fresh {
		t.Fatal("刚上报应为新鲜")
	}
	if !m["t1"] || m["t2"] {
		t.Fatalf("运行态不符: %v", m)
	}

	// 覆盖上报。
	SetClientRunning("c1", map[string]bool{"t1": false})
	m, _ = GetClientRunning("c1")
	if m["t1"] {
		t.Fatal("覆盖后 t1 应为 false")
	}
	if _, ok := m["t2"]; ok {
		t.Fatal("覆盖上报应替换整份快照，t2 不应残留")
	}

	DelClientRunning("c1")
	if _, fresh := GetClientRunning("c1"); fresh {
		t.Fatal("断连清理后不应有运行态")
	}
}