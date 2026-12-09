package cache

import (
	"server/global"
	"sync"
	"time"

	"github.com/patrickmn/go-cache"
)

// D2：客户端运行态上报。客户端周期上报 key→frpc 实例是否真实运行（frpcmgr 监管态），
// 作为 proxy/tunnel/p2p 健康判定的 ground truth——这些类型面板侧无法直接探测，
// 此前仅依赖脆弱的 frps 注册事件缓存，frpc 进程死亡后面板永远显示健康。
// 与 client_applied 同构：单 JSON 映射键 + 互斥锁。
const client_running_key = "client:running:map"

// clientRunningTTL 运行态新鲜度窗口：超过该时长未收到上报视为陈旧，不参与健康判定。
const clientRunningTTL = 180 * time.Second

// ClientRunning 单个客户端的运行态快照。
type ClientRunning struct {
	Running   map[string]bool `json:"running"`   // key→frpc 实例是否运行
	UpdatedAt int64           `json:"updatedAt"` // 最近上报时间（Unix 秒）
}

var clientRunningMu sync.Mutex

func loadClientRunning() map[string]ClientRunning {
	var m map[string]ClientRunning
	_ = global.Cache.GetStruct(client_running_key, &m)
	if m == nil {
		m = make(map[string]ClientRunning)
	}
	return m
}

func saveClientRunning(m map[string]ClientRunning) {
	if len(m) == 0 {
		global.Cache.Del(client_running_key)
		return
	}
	global.Cache.SetStruct(client_running_key, m, cache.NoExpiration)
}

// SetClientRunning 记录一次运行态上报。
func SetClientRunning(code string, running map[string]bool) {
	if code == "" {
		return
	}
	clientRunningMu.Lock()
	defer clientRunningMu.Unlock()
	m := loadClientRunning()
	if running == nil {
		running = make(map[string]bool)
	}
	m[code] = ClientRunning{Running: running, UpdatedAt: time.Now().Unix()}
	saveClientRunning(m)
}

// GetClientRunning 返回新鲜的运行态快照；陈旧或不存在返回 false。
func GetClientRunning(code string) (map[string]bool, bool) {
	clientRunningMu.Lock()
	defer clientRunningMu.Unlock()
	m := loadClientRunning()
	r, ok := m[code]
	if !ok || time.Now().Unix()-r.UpdatedAt > int64(clientRunningTTL/time.Second) {
		return nil, false
	}
	return r.Running, true
}

// DelClientRunning 客户端断连/注销时清理运行态。
func DelClientRunning(code string) {
	clientRunningMu.Lock()
	defer clientRunningMu.Unlock()
	m := loadClientRunning()
	delete(m, code)
	saveClientRunning(m)
}