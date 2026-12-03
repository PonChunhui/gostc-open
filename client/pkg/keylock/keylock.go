// Package keylock 提供 per-key 互斥锁，用于串行化同一隧道 key 的并发变更。
// frp-package 全局注册表的 Del/Set 非原子，且 Service.Stop 不幂等
// （二次 Stop 会 close 已关闭的 stopChan 导致 panic），因此所有修改同一 key
// 的路径（配置应用、删除、客户端/节点 Stop）必须持有同一把锁（B2 短期方案）。
package keylock

import "sync"

var locks sync.Map // key -> *sync.Mutex

// Get 返回指定 key 的互斥锁，不存在则创建。
// 锁不回收：数量以隧道 key 总数为界，内存可控；回收会引入"持锁期间锁被替换"的竞态。
func Get(key string) *sync.Mutex {
	v, _ := locks.LoadOrStore(key, &sync.Mutex{})
	return v.(*sync.Mutex)
}
