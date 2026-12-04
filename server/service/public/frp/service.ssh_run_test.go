package service

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
	"server/global"
	"server/model"
	"server/pkg/memory"
	cache2 "server/repository/cache"
	"server/repository/query"
)

// setupSshRunCache 准备隧道 t1 的授权与缓存信息（有效期充足、无配额限制）。
// NewProxy 会经 user_group.Load 查库，故建空 sqlite（无用户→不限制）。
func setupSshRunCache(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "t.db")), &gorm.Config{NamingStrategy: schema.NamingStrategy{SingularTable: true}})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.SystemUser{}, &model.SystemUserGroup{}, &model.SystemUserQuota{}); err != nil {
		t.Fatal(err)
	}
	query.SetDefault(db)
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	global.Logger = zap.NewNop()
	global.Cache = memory.NewMemory(filepath.Join(dir, "cache.db"), time.Hour)
	cache2.SetGostAuth("tu", "tp", "t1")
	cache2.SetTunnelInfo(cache2.TunnelInfo{
		Code:        "t1",
		Type:        model.GOST_TUNNEL_TYPE_FORWARD,
		ClientCode:  "c1",
		UserCode:    "u1",
		NodeCode:    "n1",
		ChargingTye: model.GOST_CONFIG_CHARGING_ONLY_ONCE,
		ExpAt:       time.Now().Add(time.Hour).Unix(),
	})
}

// TestSshRunFallback SSH 虚拟客户端（无客户端级 metas）：
// NewProxy 凭据校验通过后记录 runId→隧道映射，NewUserConn/NewWorkConn 据此放行。
func TestSshRunFallback(t *testing.T) {
	setupSshRunCache(t)
	s := &service{}

	// NewProxy：代理级 metas 携带凭据，客户端级 metas 为空（SSH 形态）
	var np NewProxyReq
	np.Content.ProxyName = "t1_ssh"
	np.Content.ProxyType = "tcp"
	np.Content.User.RunId = "run-ssh-1"
	np.Content.Metas = map[string]string{"user": "tu", "password": "tp"}
	if _, err := s.NewProxy(np); err != nil {
		t.Fatalf("NewProxy 应通过: %v", err)
	}
	if got := cache2.GetSshRunTunnel("run-ssh-1"); got != "t1" {
		t.Fatalf("会话映射应记录 t1, got %q", got)
	}

	// NewUserConn：空客户端 metas + 已记录 runId + 前缀匹配 → 放行
	var nuc NewUserConnReq
	nuc.Content.ProxyName = "t1_ssh"
	nuc.Content.ProxyType = "tcp"
	nuc.Content.User.RunId = "run-ssh-1"
	nuc.Content.RemoteAddr = "127.0.0.1:5000"
	if _, err := s.NewUserConn(nuc); err != nil {
		t.Fatalf("SSH 会话用户连接应放行: %v", err)
	}

	// NewWorkConn：空客户端 metas + 已记录 runId → 放行
	var nwc NewWorkConnReq
	nwc.Content.User.RunId = "run-ssh-1"
	if _, err := s.NewWorkConn(nwc); err != nil {
		t.Fatalf("SSH 会话工作连接应放行: %v", err)
	}

	// 前缀不匹配 → 拒绝
	nuc.Content.ProxyName = "t2_ssh"
	if _, err := s.NewUserConn(nuc); err == nil {
		t.Fatal("代理名前缀与会话隧道不一致应拒绝")
	}

	// 未知 runId → 拒绝
	nuc.Content.ProxyName = "t1_ssh"
	nuc.Content.User.RunId = "run-unknown"
	if _, err := s.NewUserConn(nuc); err == nil {
		t.Fatal("未知 runId 应拒绝")
	}
	nwc.Content.User.RunId = "run-unknown"
	if _, err := s.NewWorkConn(nwc); err == nil {
		t.Fatal("未知 runId 工作连接应拒绝")
	}
}

// TestSshRunFallbackDoesNotWeakenNormalAuth 携带错误 metas 的普通客户端不走回退。
func TestSshRunFallbackDoesNotWeakenNormalAuth(t *testing.T) {
	setupSshRunCache(t)
	s := &service{}
	cache2.SetSshRunTunnel("run-ssh-1", "t1")

	var nuc NewUserConnReq
	nuc.Content.ProxyName = "t1_ssh"
	nuc.Content.User.RunId = "run-ssh-1"
	nuc.Content.User.Metas.User = "wrong"
	nuc.Content.User.Metas.Password = "wrong"
	nuc.Content.RemoteAddr = "127.0.0.1:5000"
	if _, err := s.NewUserConn(nuc); err == nil {
		t.Fatal("错误 metas 不应借道 SSH 回退放行")
	}

	var nwc NewWorkConnReq
	nwc.Content.User.RunId = "run-ssh-1"
	nwc.Content.User.Metas.User = "wrong"
	nwc.Content.User.Metas.Password = "wrong"
	if _, err := s.NewWorkConn(nwc); err == nil {
		t.Fatal("错误 metas 工作连接不应借道 SSH 回退放行")
	}
}
