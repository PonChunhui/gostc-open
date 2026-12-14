package pluginproxy

import (
	"crypto/sha256"
	"encoding/json"
	"sync"
	"time"
)

// cacheKey 缓存键。id 为身份哈希（SHA-256），proxy 仅 NewProxy/NewUserConn 使用。
type cacheKey struct {
	op    string
	id    [sha256.Size]byte
	proxy string
}

// cacheEntry 一次面板成功决策的本地快照。
//
// mutation 仅 NewProxy 使用：面板返回内容相对请求内容的顶层差异字段
// （已排除 metas/user/password/run_id 等敏感键），回放时合并到当前请求上，
// 既保留客户端的新配置，又保留面板改写的字段（当前为 bandwidth_limit）。
type cacheEntry struct {
	allow    bool
	mutation map[string]json.RawMessage
	expireAt time.Time
	storedAt time.Time
}

// ttlCache 有界、绝对过期的内存缓存。命中不续期，避免反复重连无限延长降级窗口。
type ttlCache struct {
	mu  sync.Mutex
	m   map[cacheKey]cacheEntry
	max int
}

func newTTLCache(max int) *ttlCache {
	if max <= 0 {
		max = 5000
	}
	return &ttlCache{m: make(map[cacheKey]cacheEntry), max: max}
}

// get 读取未过期条目；过期条目顺手删除。
func (c *ttlCache) get(k cacheKey, now time.Time) (cacheEntry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[k]
	if !ok {
		return cacheEntry{}, false
	}
	if !now.Before(e.expireAt) {
		delete(c.m, k)
		return cacheEntry{}, false
	}
	return e, true
}

// put 写入条目。expireAt 由 ttl 计算（绝对过期），超上限时先清过期再淘汰最旧。
func (c *ttlCache) put(k cacheKey, e cacheEntry, ttl time.Duration, now time.Time) {
	if ttl <= 0 {
		ttl = 10 * time.Minute
	}
	e.expireAt = now.Add(ttl)
	e.storedAt = now
	c.mu.Lock()
	defer c.mu.Unlock()
	c.m[k] = e
	if len(c.m) <= c.max {
		return
	}
	for key, item := range c.m {
		if !now.Before(item.expireAt) {
			delete(c.m, key)
		}
	}
	for len(c.m) > c.max {
		var oldestKey cacheKey
		var oldest time.Time
		first := true
		for key, item := range c.m {
			if first || item.storedAt.Before(oldest) {
				oldestKey, oldest, first = key, item.storedAt, false
			}
		}
		delete(c.m, oldestKey)
	}
}

// invalidate 删除某个身份下的全部条目（封禁/到期/超量时使用）。
func (c *ttlCache) invalidate(id [sha256.Size]byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for key := range c.m {
		if key.id == id {
			delete(c.m, key)
		}
	}
}

// deleteProxy 删除某个代理相关的条目（CloseProxy 成功后调用）。
func (c *ttlCache) deleteProxy(id [sha256.Size]byte, proxy string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for key := range c.m {
		if key.id != id || key.proxy != proxy {
			continue
		}
		switch key.op {
		case "NewProxy", "NewUserConn", "CloseProxy":
			delete(c.m, key)
		}
	}
}

func (c *ttlCache) len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.m)
}
