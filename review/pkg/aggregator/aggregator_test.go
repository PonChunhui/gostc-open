package aggregator

import (
	"testing"
	"time"
)

// newTestAgg 注入手动时钟，便于精确验证窗口边界。
func newTestAgg(window time.Duration) (a *Aggregator, got *[]Hit, now *time.Time) {
	t0 := time.Unix(1730000000, 0)
	var hits []Hit
	a = New(window, func(h Hit) { hits = append(hits, h) })
	a.now = func() time.Time { return t0 }
	return a, &hits, &t0
}

func hit(domain, keyword, snippet string, ts int64) Hit {
	return Hit{
		Domain: domain, Keyword: keyword, Snippet: snippet,
		Direction: "req", Method: "GET", Path: "/x",
		RemoteAddr: "1.2.3.4:5678", GatewayId: "gw-1", Ts: ts,
	}
}

func TestWindowAggregation(t *testing.T) {
	a, got, now := newTestAgg(60 * time.Second)
	base := now.Unix()
	a.Add(hit("a.example.com", "k1", "first", base))
	*now = now.Add(30 * time.Second)
	a.Add(hit("a.example.com", "k1", "second", base+30))
	*now = now.Add(29 * time.Second) // t0+59s，仍在窗口内
	a.Add(hit("a.example.com", "k1", "third", base+59))

	if len(*got) != 0 {
		t.Fatalf("窗口内不应上报，got %d 条", len(*got))
	}
	*now = now.Add(1 * time.Second) // t0+60s，窗口到期
	a.flushExpired(*now)
	if len(*got) != 1 {
		t.Fatalf("窗口末应上报一次，got %d 条", len(*got))
	}
	h := (*got)[0]
	if h.Count != 3 {
		t.Fatalf("count 应为 3，got %d", h.Count)
	}
	if h.Snippet != "first" || h.Ts != base {
		t.Fatalf("证据字段应取首次命中，got snippet=%q ts=%d", h.Snippet, h.Ts)
	}
	if h.Domain != "a.example.com" || h.Keyword != "k1" {
		t.Fatalf("聚合键错误: %+v", h)
	}
}

func TestSeparateKeys(t *testing.T) {
	a, got, now := newTestAgg(60 * time.Second)
	base := now.Unix()
	a.Add(hit("a.example.com", "k1", "s1", base))
	a.Add(hit("b.example.com", "k1", "s2", base)) // 不同 domain
	a.Add(hit("a.example.com", "k2", "s3", base)) // 不同 keyword
	a.Add(hit("a.example.com", "k1", "s4", base)) // 同键累加

	*now = now.Add(60 * time.Second)
	a.flushExpired(*now)
	if len(*got) != 3 {
		t.Fatalf("应聚合为 3 个键，got %d", len(*got))
	}
	counts := map[string]int{}
	for _, h := range *got {
		counts[h.Domain+"|"+h.Keyword] = h.Count
	}
	if counts["a.example.com|k1"] != 2 || counts["b.example.com|k1"] != 1 || counts["a.example.com|k2"] != 1 {
		t.Fatalf("各键计数错误: %v", counts)
	}
}

func TestNewWindowAfterExpiry(t *testing.T) {
	a, got, now := newTestAgg(60 * time.Second)
	base := now.Unix()
	a.Add(hit("a.example.com", "k1", "w1", base))

	*now = now.Add(61 * time.Second) // 旧窗口已到期但未被 ticker 结算
	a.Add(hit("a.example.com", "k1", "w2", base+61))
	if len(*got) != 1 || (*got)[0].Count != 1 || (*got)[0].Snippet != "w1" {
		t.Fatalf("到期旧窗口应先结算一次，got %+v", *got)
	}

	*now = now.Add(59 * time.Second) // 新窗口 t0+61 ~ t0+121
	a.flushExpired(*now)
	if len(*got) != 1 {
		t.Fatalf("新窗口未到期不应上报，got %d", len(*got))
	}
	*now = now.Add(1 * time.Second)
	a.flushExpired(*now)
	if len(*got) != 2 || (*got)[1].Count != 1 || (*got)[1].Snippet != "w2" {
		t.Fatalf("新窗口末应上报第二次，got %+v", *got)
	}
}

func TestFlushAll(t *testing.T) {
	a, got, now := newTestAgg(60 * time.Second)
	a.Add(hit("a.example.com", "k1", "s", now.Unix()))
	a.Add(hit("a.example.com", "k1", "s", now.Unix()))
	a.FlushAll()
	if len(*got) != 1 || (*got)[0].Count != 2 {
		t.Fatalf("FlushAll 应结算未到期窗口，got %+v", *got)
	}
	a.FlushAll()
	if len(*got) != 1 {
		t.Fatalf("FlushAll 后表应为空，got %d", len(*got))
	}
}

func TestAddCountAlwaysOnePerWindowEntry(t *testing.T) {
	a, got, now := newTestAgg(60 * time.Second)
	h := hit("a.example.com", "k1", "s", now.Unix())
	h.Count = 99 // Add 按单次命中计，忽略外部 Count
	a.Add(h)
	a.FlushAll()
	if len(*got) != 1 || (*got)[0].Count != 1 {
		t.Fatalf("新窗口 count 应为 1，got %+v", *got)
	}
}
