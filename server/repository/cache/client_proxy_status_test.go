package cache

import (
	"path/filepath"
	"testing"
	"time"

	"server/global"
	"server/pkg/memory"
)

// TestClientProxyStatusRoundTrip A：代理状态上报存取、覆盖、新鲜度与断连清理。
func TestClientProxyStatusRoundTrip(t *testing.T) {
	global.Cache = memory.NewMemory(filepath.Join(t.TempDir(), "cache.db"), time.Hour)

	if _, fresh := GetClientProxyStatus("c1"); fresh {
		t.Fatal("未上报不应有新鲜代理状态")
	}

	SetClientProxyStatus("c1", map[string][]ProxyStatus{
		"t1": {{Name: "p1", Type: "tcp", Phase: "running"}},
		"t2": {{Name: "p2", Type: "stcp", Phase: "start error", Err: "port unavailable"}},
	})
	m, fresh := GetClientProxyStatus("c1")
	if !fresh {
		t.Fatal("刚上报应为新鲜")
	}
	if len(m["t1"]) != 1 || m["t1"][0].Phase != "running" {
		t.Fatalf("t1 状态不符: %v", m["t1"])
	}
	if m["t2"][0].Err != "port unavailable" {
		t.Fatalf("t2 错误应保留: %v", m["t2"])
	}

	// 覆盖上报应替换整份快照。
	SetClientProxyStatus("c1", map[string][]ProxyStatus{
		"t1": {{Name: "p1", Type: "tcp", Phase: "check failed"}},
	})
	m, _ = GetClientProxyStatus("c1")
	if m["t1"][0].Phase != "check failed" {
		t.Fatal("覆盖后 t1 应为 check failed")
	}
	if _, ok := m["t2"]; ok {
		t.Fatal("覆盖上报应替换整份快照，t2 不应残留")
	}

	DelClientProxyStatus("c1")
	if _, fresh := GetClientProxyStatus("c1"); fresh {
		t.Fatal("断连清理后不应有代理状态")
	}
}
