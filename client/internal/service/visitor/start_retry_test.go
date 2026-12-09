package service

import (
	"testing"

	"gostc-sub/internal/common"
	service2 "gostc-sub/internal/service"
)

// D4 回归：首轮 run 快速失败后，State 必须已置位、重试循环保持存活。
// 旧实现在 sleep 2s 后才置 State，首轮快速失败时循环因 State=false 直接退出，
// visitor 永不重试；且命名返回值 err 被 goroutine 并发写（数据竞态）。
// 面板地址指向本机未监听端口，loadConfig 立即失败，可稳定复现首轮失败路径。
func TestTunnelStartKeepsRetryingAfterFirstFailure(t *testing.T) {
	svc := NewTunnel(common.NewGenerateUrl(false, "127.0.0.1:1"), "test-d4-tunnel", "127.0.0.1", 19999)
	err := svc.Start()
	if err == nil {
		t.Fatal("面板不可达时首轮启动应返回错误")
	}
	if !service2.State.Get(svc.key) {
		t.Fatal("首轮失败后 State 必须保持 true，重试循环才能存活")
	}
	svc.Stop()
	if service2.State.Get(svc.key) {
		t.Fatal("Stop 后 State 必须为 false")
	}
}

func TestP2PStartKeepsRetryingAfterFirstFailure(t *testing.T) {
	svc := NewP2P(common.NewGenerateUrl(false, "127.0.0.1:1"), "test-d4-p2p", "127.0.0.1", 19998)
	err := svc.Start()
	if err == nil {
		t.Fatal("面板不可达时首轮启动应返回错误")
	}
	if !service2.State.Get(svc.key) {
		t.Fatal("首轮失败后 State 必须保持 true，重试循环才能存活")
	}
	svc.Stop()
	if service2.State.Get(svc.key) {
		t.Fatal("Stop 后 State 必须为 false")
	}
}
