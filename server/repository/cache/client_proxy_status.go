package cache

import (
	"server/global"
	"sync"
	"time"

	"github.com/patrickmn/go-cache"
)

// A：客户端代理级工作状态上报。客户端周期上报 key→代理状态列表
// （frp WorkingStatus 投影：phase/err/remoteAddr），用于细化隧道健康判定：
// running 标志只说明 frpc 实例存活，代理可能处于 start error / check failed。
// 与 client_running 同构：单 JSON 映射键 + 互斥锁。
const client_proxy_status_key = "client:proxy:status:map"

// clientProxyStatusTTL 新鲜度窗口：超过该时长未收到上报视为陈旧，不参与健康判定。
const clientProxyStatusTTL = 180 * time.Second

// ProxyStatus 单个代理的工作状态。
type ProxyStatus struct {
	Name       string `json:"name"`
	Type       string `json:"type"`
	Phase      string `json:"phase"`
	Err        string `json:"err,omitempty"`
	RemoteAddr string `json:"remoteAddr,omitempty"`
}

// ClientProxyStatus 单个客户端的代理状态快照。
type ClientProxyStatus struct {
	Status    map[string][]ProxyStatus `json:"status"`    // key→代理状态列表
	UpdatedAt int64                    `json:"updatedAt"` // 最近上报时间（Unix 秒）
}

var clientProxyStatusMu sync.Mutex

func loadClientProxyStatus() map[string]ClientProxyStatus {
	var m map[string]ClientProxyStatus
	_ = global.Cache.GetStruct(client_proxy_status_key, &m)
	if m == nil {
		m = make(map[string]ClientProxyStatus)
	}
	return m
}

func saveClientProxyStatus(m map[string]ClientProxyStatus) {
	if len(m) == 0 {
		global.Cache.Del(client_proxy_status_key)
		return
	}
	global.Cache.SetStruct(client_proxy_status_key, m, cache.NoExpiration)
}

// SetClientProxyStatus 记录一次代理状态上报。
func SetClientProxyStatus(code string, status map[string][]ProxyStatus) {
	if code == "" {
		return
	}
	clientProxyStatusMu.Lock()
	defer clientProxyStatusMu.Unlock()
	m := loadClientProxyStatus()
	if status == nil {
		status = make(map[string][]ProxyStatus)
	}
	m[code] = ClientProxyStatus{Status: status, UpdatedAt: time.Now().Unix()}
	saveClientProxyStatus(m)
}

// GetClientProxyStatus 返回新鲜的代理状态快照；陈旧或不存在返回 false。
func GetClientProxyStatus(code string) (map[string][]ProxyStatus, bool) {
	clientProxyStatusMu.Lock()
	defer clientProxyStatusMu.Unlock()
	m := loadClientProxyStatus()
	r, ok := m[code]
	if !ok || time.Now().Unix()-r.UpdatedAt > int64(clientProxyStatusTTL/time.Second) {
		return nil, false
	}
	return r.Status, true
}

// DelClientProxyStatus 客户端断连/注销时清理代理状态。
func DelClientProxyStatus(code string) {
	clientProxyStatusMu.Lock()
	defer clientProxyStatusMu.Unlock()
	m := loadClientProxyStatus()
	delete(m, code)
	saveClientProxyStatus(m)
}
