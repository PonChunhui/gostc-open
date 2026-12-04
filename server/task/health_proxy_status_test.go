package task

import (
	"testing"
	"time"

	"server/model"
	cache2 "server/repository/cache"
)

// TestProbeOneProxyStatusRefinesHealth A：proxy/tunnel/p2p 的健康判定在 D2 运行态之上
// 再用代理级工作状态细化——实例 running 但代理 start error 时应判异常并保留具体错误。
func TestProbeOneProxyStatusRefinesHealth(t *testing.T) {
	cases := []struct {
		name       string
		running    bool
		hasStatus  bool
		phase      string
		err        string
		wantStatus int
		wantReg    int
		wantErr    string
	}{
		{"实例运行且代理running", true, true, "running", "", model.TUNNEL_HEALTH_HEALTHY, 1, ""},
		{"实例运行但代理start error", true, true, "start error", "port unavailable", model.TUNNEL_HEALTH_ABNORMAL, 2, "port unavailable"},
		{"实例运行但代理check failed无错误详情", true, true, "check failed", "", model.TUNNEL_HEALTH_ABNORMAL, 2, "代理状态异常: check failed"},
		{"实例运行无状态上报沿用D2", true, false, "", "", model.TUNNEL_HEALTH_HEALTHY, 1, ""},
		{"实例未运行但状态running以状态为准", false, true, "running", "", model.TUNNEL_HEALTH_HEALTHY, 1, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := openPhase1DB(t, &model.GostTunnelHealth{}, &model.SystemAlertRule{})
			cache2.SetClientOnline("c1", true, time.Minute)
			cache2.SetClientRunning("c1", map[string]bool{"t1": tc.running})
			if tc.hasStatus {
				cache2.SetClientProxyStatus("c1", map[string][]cache2.ProxyStatus{
					"t1": {{Name: "p1", Type: "socks5", Phase: tc.phase, Err: tc.err}},
				})
			}
			it := probeItem{Code: "t1", Type: model.TUNNEL_HEALTH_TYPE_PROXY, UserCode: "u1", ClientCode: "c1", NodeCode: "n1"}
			probeOne(db, it, nil, time.Second)

			h := cache2.GetTunnelHealth("t1")
			if h.HealthStatus != tc.wantStatus {
				t.Fatalf("健康状态=%d want %d (err=%s)", h.HealthStatus, tc.wantStatus, h.LastError)
			}
			if h.TunnelRegistered != tc.wantReg {
				t.Fatalf("注册态=%d want %d", h.TunnelRegistered, tc.wantReg)
			}
			if h.LastError != tc.wantErr {
				t.Fatalf("错误详情=%q want %q", h.LastError, tc.wantErr)
			}
			if got := cache2.GetTunnelRegistered("t1"); got != (tc.wantReg == 1) {
				t.Fatalf("注册态缓存=%v want %v", got, tc.wantReg == 1)
			}
		})
	}
}
