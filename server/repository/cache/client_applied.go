package cache

import (
	"server/global"
	"sync"
	"time"

	"github.com/patrickmn/go-cache"
)

// C2：客户端应用态上报。客户端周期上报 key→UpdateTag 摘要，服务端据此做期望态比对，
// 覆盖"推送被 checkUpdate 拒绝/停止再启动死态/离线删除残留"等一切静默漂移。
// go-cache 无前缀枚举能力，故用单个 JSON 映射键 + 互斥锁承载（与 push_reconcile 同构）。
const client_applied_key = "client:applied:map"

// clientAppliedTTL 上报新鲜度窗口：超过该时长未收到上报视为陈旧，不参与期望态比对。
const clientAppliedTTL = 180 * time.Second

// ClientApplied 单个客户端的应用态快照。
type ClientApplied struct {
	Tags      map[string]string `json:"tags"`      // key→已应用 UpdateTag
	UpdatedAt int64             `json:"updatedAt"` // 最近上报时间（Unix 秒）
	Drift     int               `json:"drift"`     // 连续期望态不一致轮数（用于告警判定）
}

var clientAppliedMu sync.Mutex

func loadClientApplied() map[string]ClientApplied {
	var m map[string]ClientApplied
	_ = global.Cache.GetStruct(client_applied_key, &m)
	if m == nil {
		m = make(map[string]ClientApplied)
	}
	return m
}

func saveClientApplied(m map[string]ClientApplied) {
	if len(m) == 0 {
		global.Cache.Del(client_applied_key)
		return
	}
	global.Cache.SetStruct(client_applied_key, m, cache.NoExpiration)
}

// SetClientApplied 记录一次应用态上报（保留既有 Drift 计数）。
func SetClientApplied(code string, tags map[string]string) {
	if code == "" {
		return
	}
	clientAppliedMu.Lock()
	defer clientAppliedMu.Unlock()
	m := loadClientApplied()
	prev := m[code]
	if tags == nil {
		tags = make(map[string]string)
	}
	m[code] = ClientApplied{Tags: tags, UpdatedAt: time.Now().Unix(), Drift: prev.Drift}
	saveClientApplied(m)
}

// GetClientApplied 返回新鲜的应用态快照；陈旧或不存在返回 false。
func GetClientApplied(code string) (map[string]string, bool) {
	clientAppliedMu.Lock()
	defer clientAppliedMu.Unlock()
	m := loadClientApplied()
	a, ok := m[code]
	if !ok || time.Now().Unix()-a.UpdatedAt > int64(clientAppliedTTL/time.Second) {
		return nil, false
	}
	return a.Tags, true
}

// ListClientApplied 返回全部应用态快照（含陈旧项，由调用方按新鲜度过滤）。
func ListClientApplied() map[string]ClientApplied {
	clientAppliedMu.Lock()
	defer clientAppliedMu.Unlock()
	return loadClientApplied()
}

// DelClientApplied 客户端断连/注销时清理应用态。
func DelClientApplied(code string) {
	clientAppliedMu.Lock()
	defer clientAppliedMu.Unlock()
	m := loadClientApplied()
	delete(m, code)
	saveClientApplied(m)
}

// BumpClientDrift 累加连续不一致轮数，返回累加后的值。
func BumpClientDrift(code string) int {
	clientAppliedMu.Lock()
	defer clientAppliedMu.Unlock()
	m := loadClientApplied()
	a := m[code]
	a.Drift++
	m[code] = a
	saveClientApplied(m)
	return a.Drift
}

// ResetClientDrift 期望态一致时清零不一致计数。
func ResetClientDrift(code string) {
	clientAppliedMu.Lock()
	defer clientAppliedMu.Unlock()
	m := loadClientApplied()
	if a, ok := m[code]; ok && a.Drift != 0 {
		a.Drift = 0
		m[code] = a
		saveClientApplied(m)
	}
}
