package pluginproxy

import (
	"testing"
	"time"
)

func TestTTLCacheAbsoluteExpiry(t *testing.T) {
	clock := time.Unix(1_700_000_000, 0)
	c := newTTLCache(10)
	k := cacheKey{op: opLogin, id: [32]byte{1}}
	c.put(k, cacheEntry{allow: true}, time.Minute, clock)

	// 命中不续期：接近过期时再读，仍按首次写入时间过期。
	if _, ok := c.get(k, clock.Add(30*time.Second)); !ok {
		t.Fatal("entry should be alive")
	}
	if _, ok := c.get(k, clock.Add(59*time.Second)); !ok {
		t.Fatal("entry should be alive before expiry")
	}
	if _, ok := c.get(k, clock.Add(2*time.Minute)); ok {
		t.Fatal("entry should expire absolutely")
	}
}

func TestTTLCacheMaxEntries(t *testing.T) {
	clock := time.Unix(1_700_000_000, 0)
	c := newTTLCache(2)
	for i := 0; i < 2; i++ {
		c.put(cacheKey{op: opLogin, id: [32]byte{byte(i)}}, cacheEntry{allow: true}, time.Hour, clock.Add(time.Duration(i)*time.Second))
	}
	if c.len() != 2 {
		t.Fatalf("len = %d, want 2", c.len())
	}
	c.put(cacheKey{op: opLogin, id: [32]byte{9}}, cacheEntry{allow: true}, time.Hour, clock.Add(3*time.Second))
	if c.len() != 2 {
		t.Fatalf("len = %d, want cap 2", c.len())
	}
	if _, ok := c.get(cacheKey{op: opLogin, id: [32]byte{0}}, clock.Add(3*time.Second)); ok {
		t.Fatal("oldest entry should be evicted")
	}
	if _, ok := c.get(cacheKey{op: opLogin, id: [32]byte{9}}, clock.Add(3*time.Second)); !ok {
		t.Fatal("newest entry should be kept")
	}
}

func TestInvalidateByID(t *testing.T) {
	clock := time.Unix(1_700_000_000, 0)
	c := newTTLCache(10)
	id := [32]byte{7}
	other := [32]byte{8}
	c.put(cacheKey{op: opLogin, id: id}, cacheEntry{allow: true}, time.Hour, clock)
	c.put(cacheKey{op: opNewProxy, id: id, proxy: "t1_proxy"}, cacheEntry{allow: true}, time.Hour, clock)
	c.put(cacheKey{op: opLogin, id: other}, cacheEntry{allow: true}, time.Hour, clock)

	c.invalidate(id)
	if _, ok := c.get(cacheKey{op: opLogin, id: id}, clock); ok {
		t.Fatal("login entry should be invalidated")
	}
	if _, ok := c.get(cacheKey{op: opNewProxy, id: id, proxy: "t1_proxy"}, clock); ok {
		t.Fatal("newproxy entry should be invalidated")
	}
	if _, ok := c.get(cacheKey{op: opLogin, id: other}, clock); !ok {
		t.Fatal("other identity must be kept")
	}
}

func TestDeleteProxy(t *testing.T) {
	clock := time.Unix(1_700_000_000, 0)
	c := newTTLCache(10)
	id := [32]byte{7}
	c.put(cacheKey{op: opNewProxy, id: id, proxy: "t1_tcp"}, cacheEntry{allow: true}, time.Hour, clock)
	c.put(cacheKey{op: opNewUserConn, id: id, proxy: "t1_tcp"}, cacheEntry{allow: true}, time.Hour, clock)
	c.put(cacheKey{op: opLogin, id: id}, cacheEntry{allow: true}, time.Hour, clock)

	c.deleteProxy(id, "t1_tcp")
	if _, ok := c.get(cacheKey{op: opNewProxy, id: id, proxy: "t1_tcp"}, clock); ok {
		t.Fatal("NewProxy entry should be deleted")
	}
	if _, ok := c.get(cacheKey{op: opNewUserConn, id: id, proxy: "t1_tcp"}, clock); ok {
		t.Fatal("NewUserConn entry should be deleted")
	}
	if _, ok := c.get(cacheKey{op: opLogin, id: id}, clock); !ok {
		t.Fatal("login entry must be kept")
	}
}
