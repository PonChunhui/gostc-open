package service

import (
	"path/filepath"
	"testing"
	"time"

	"server/global"
	"server/pkg/memory"
)

// TestLoginSshTunnelBypass G：SSH 网关虚拟客户端无客户端级 metas，
// 准入由 frps 核心 token 校验 + NewProxy 插件保证，Login 对 ssh-tunnel 放行。
func TestLoginSshTunnelBypass(t *testing.T) {
	s := &service{}
	var req LoginReq
	req.Content.ClientSpec.Type = "ssh-tunnel"
	if _, err := s.Login(req); err != nil {
		t.Fatalf("ssh-tunnel 登录应放行（核心 token 已把关），got %v", err)
	}
}

// TestLoginNormalRequiresMetas 普通客户端仍走 metas 凭据校验：无凭据拒绝。
func TestLoginNormalRequiresMetas(t *testing.T) {
	global.Cache = memory.NewMemory(filepath.Join(t.TempDir(), "cache.db"), time.Hour)
	s := &service{}
	var req LoginReq
	req.Content.ClientSpec.Type = ""
	if _, err := s.Login(req); err == nil {
		t.Fatal("普通客户端无 metas 凭据应拒绝")
	}
}
