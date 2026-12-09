package engine

import (
	"strconv"
	"testing"
	"time"
)

// TestTunnelTagFormat C3：隧道 tag = 隧道版本#节点版本（UnixNano 字符串），与推送/对账同源。
func TestTunnelTagFormat(t *testing.T) {
	a := time.Unix(1700000000, 123456789)
	b := time.Unix(1700000000, 987654321)
	want := strconv.FormatInt(a.UnixNano(), 10) + "#" + strconv.FormatInt(b.UnixNano(), 10)
	if got := tunnelTag(a, b); got != want {
		t.Fatalf("tunnelTag 格式不符: got %q want %q", got, want)
	}
	if got := singleTag(a); got != strconv.FormatInt(a.UnixNano(), 10) {
		t.Fatalf("singleTag 格式不符: got %q", got)
	}
}

// TestTunnelTagMonotonic C3/F5：同秒内更晚的版本产生更大 tag（字符串等长时字典序=数值序）。
func TestTunnelTagMonotonic(t *testing.T) {
	node := time.Unix(1700000000, 0)
	early := time.Unix(1700000000, 1000000)   // 同秒，较早
	late := time.Unix(1700000000, 2000000)    // 同秒，较晚
	t1 := tunnelTag(early, node)
	t2 := tunnelTag(late, node)
	if t1 == t2 {
		t.Fatal("同秒双更新 tag 不应相同（B4）")
	}
	if !(t2 > t1) {
		t.Fatalf("tag 应单调递增: t1=%q t2=%q", t1, t2)
	}
}