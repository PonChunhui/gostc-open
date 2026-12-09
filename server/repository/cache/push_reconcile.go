package cache

import (
	"server/global"
	"sync"
	"time"

	"github.com/patrickmn/go-cache"
)

// 一期 FR4：推送对账队列。配置推送在引擎离线（cmd 层静默 return）或重试耗尽时入队，
// 由对账任务（server/task/reconcile.go）周期重推，避免配置丢失静默不可见。
// go-cache 无前缀枚举能力，故用单个 JSON 列表键 + 互斥锁承载整个队列。
const push_pending_key = "push:pending:list"

// PushPending 待对账推送项。Kind 为 "client"（全量重推客户端配置）或 "node"（重推 frps+网关路由）。
type PushPending struct {
	Kind      string `json:"kind"`
	Code      string `json:"code"`
	FirstFail int64  `json:"first_fail"`
	Attempts  int    `json:"attempts"`
	Alerted   bool   `json:"alerted"`
}

var pushPendingMu sync.Mutex

func loadPushPending() []PushPending {
	var list []PushPending
	_ = global.Cache.GetStruct(push_pending_key, &list)
	return list
}

func savePushPending(list []PushPending) {
	if len(list) == 0 {
		global.Cache.Del(push_pending_key)
		return
	}
	global.Cache.SetStruct(push_pending_key, list, cache.NoExpiration)
}

// EnqueuePush 标记一个推送待对账（幂等：同 kind+code 已存在则不重复入队）。
func EnqueuePush(kind, code string) {
	if kind == "" || code == "" {
		return
	}
	pushPendingMu.Lock()
	defer pushPendingMu.Unlock()
	list := loadPushPending()
	for _, p := range list {
		if p.Kind == kind && p.Code == code {
			return
		}
	}
	list = append(list, PushPending{Kind: kind, Code: code, FirstFail: time.Now().Unix()})
	savePushPending(list)
}

// ListPushPending 返回待对账项快照。
func ListPushPending() []PushPending {
	pushPendingMu.Lock()
	defer pushPendingMu.Unlock()
	return loadPushPending()
}

// RemovePushPending 对账成功（引擎就绪并已重推）后移除。
func RemovePushPending(kind, code string) {
	pushPendingMu.Lock()
	defer pushPendingMu.Unlock()
	list := loadPushPending()
	out := list[:0]
	for _, p := range list {
		if p.Kind == kind && p.Code == code {
			continue
		}
		out = append(out, p)
	}
	savePushPending(out)
}

// BumpPushAttempts 对账时引擎仍未就绪则累加尝试次数，返回更新后的项（用于告警判定）。
func BumpPushAttempts(kind, code string) PushPending {
	pushPendingMu.Lock()
	defer pushPendingMu.Unlock()
	list := loadPushPending()
	var result PushPending
	for i := range list {
		if list[i].Kind == kind && list[i].Code == code {
			list[i].Attempts++
			result = list[i]
		}
	}
	savePushPending(list)
	return result
}

// MarkPushAlerted 标记已发 push_failed 告警，避免每个对账周期重复告警。
func MarkPushAlerted(kind, code string) {
	pushPendingMu.Lock()
	defer pushPendingMu.Unlock()
	list := loadPushPending()
	for i := range list {
		if list[i].Kind == kind && list[i].Code == code {
			list[i].Alerted = true
		}
	}
	savePushPending(list)
}
