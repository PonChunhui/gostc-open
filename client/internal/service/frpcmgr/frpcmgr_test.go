package frpcmgr

import (
	"sync"
	"testing"
	"time"

	v1 "github.com/fatedier/frp/pkg/config/v1"
)

// loopbackCfg 指向本机未监听端口（连接立即被拒），LoginFailExit 控制 Run 是否快退。
func loopbackCfg(loginFailExit bool) Config {
	return Config{Common: v1.ClientCommonConfig{
		ServerAddr:    "127.0.0.1",
		ServerPort:    1,
		LoginFailExit: &loginFailExit,
	}}
}

// TestApplyPreValidateKeepsOld B1：非法配置在拆旧之前被校验拒绝，旧隧道完全不受影响。
func TestApplyPreValidateKeepsOld(t *testing.T) {
	key := "prevalidate-test"
	defer Remove(key)

	if err := Apply(key, loopbackCfg(false)); err != nil {
		t.Fatalf("合法配置应启动成功: %v", err)
	}
	if !Has(key) {
		t.Fatal("启动后应为运行态")
	}

	bad := loopbackCfg(false)
	bad.Common.Auth.Method = "bogus-method" // BuildClientAuth 失败 → buildService 失败
	if err := Apply(key, bad); err == nil {
		t.Fatal("非法配置应返回错误")
	}
	if !Has(key) {
		t.Fatal("非法配置被拒后旧隧道必须仍在运行（B1 先校验后拆旧）")
	}
}

// TestApplyRollbackOnFastFail B1：Run 致命快退时回滚到上一份成功配置，隧道不死亡。
func TestApplyRollbackOnFastFail(t *testing.T) {
	key := "rollback-test"
	defer Remove(key)

	if err := Apply(key, loopbackCfg(false)); err != nil {
		t.Fatalf("首份配置应启动成功: %v", err)
	}
	// LoginFailExit=true + 拒绝连接 → Run 在观察窗内快退
	if err := Apply(key, loopbackCfg(true)); err == nil {
		t.Fatal("快退配置应返回错误")
	}
	if !Has(key) {
		t.Fatal("快退后应回滚到上一份成功配置并保持运行（B1 回滚）")
	}
}

// TestConcurrentApplyRemoveNoPanic B2：同 key 并发 Apply/Remove 无 panic（每 key 锁 + 代际标记）。
func TestConcurrentApplyRemoveNoPanic(t *testing.T) {
	key := "concurrent-test"
	defer Remove(key)

	cfg := loopbackCfg(true) // 快退，避免每次 Apply 等待 1s 观察窗
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if i%2 == 0 {
				_ = Apply(key, cfg)
			} else {
				Remove(key)
			}
		}(i)
	}
	wg.Wait()
}

// TestRemoveAndStopAll 基本生命周期：Remove 幂等、StopAll 清空、Has/Keys 一致。
func TestRemoveAndStopAll(t *testing.T) {
	k1, k2 := "stopall-1", "stopall-2"
	if err := Apply(k1, loopbackCfg(false)); err != nil {
		t.Fatalf("apply k1: %v", err)
	}
	if err := Apply(k2, loopbackCfg(false)); err != nil {
		t.Fatalf("apply k2: %v", err)
	}
	if !Has(k1) || !Has(k2) {
		t.Fatal("两个实例都应在运行")
	}
	Remove(k1)
	Remove(k1) // 幂等
	if Has(k1) {
		t.Fatal("Remove 后不应运行")
	}
	StopAll()
	if Has(k2) {
		t.Fatal("StopAll 后不应运行")
	}
	if len(Keys()) != 0 {
		t.Fatalf("StopAll 后应无实例, got %v", Keys())
	}
}

// TestNextBackoff B3：退避翻倍且不超过上限。
func TestNextBackoff(t *testing.T) {
	b := time.Second
	seen := map[time.Duration]bool{}
	for i := 0; i < 20; i++ {
		b = nextBackoff(b)
		seen[b] = true
		if b > maxBackoff {
			t.Fatalf("退避超过上限: %v", b)
		}
	}
	if !seen[maxBackoff] {
		t.Fatal("退避应达到上限")
	}
}

func svcPtr(t *testing.T, key string) any {
	t.Helper()
	inst := getInst(key)
	inst.mu.Lock()
	defer inst.mu.Unlock()
	return inst.svc
}

// TestApplyHotUpdate A：公共配置不变时经 UpdateConfigSource 热更新，
// frp 实例不重启（svc 指针不变）；配置完全一致时为无操作；公共配置变化则重启。
func TestApplyHotUpdate(t *testing.T) {
	key := "hotupdate-test"
	defer Remove(key)

	base := loopbackCfg(false)
	if err := Apply(key, base); err != nil {
		t.Fatalf("首份配置应启动成功: %v", err)
	}
	before := svcPtr(t, key)
	if before == nil {
		t.Fatal("运行中实例应持有 svc")
	}

	// 仅新增代理（Common 不变）→ 热更新，实例不重启
	hot := base
	hot.ProxyCfgs = []v1.ProxyConfigurer{&v1.TCPProxyConfig{
		ProxyBaseConfig: v1.ProxyBaseConfig{Name: "hot-test", Type: "tcp"},
		RemotePort:      1,
	}}
	if err := Apply(key, hot); err != nil {
		t.Fatalf("热更新应成功: %v", err)
	}
	if !Has(key) {
		t.Fatal("热更新后应保持运行")
	}
	if svcPtr(t, key) != before {
		t.Fatal("Common 不变时热更新不应重启 frp 实例")
	}

	// 完全一致的配置 → 无操作
	if err := Apply(key, hot); err != nil {
		t.Fatalf("重复应用应无操作成功: %v", err)
	}
	if svcPtr(t, key) != before {
		t.Fatal("无操作不应重启实例")
	}

	// Common 变化（ServerPort）→ 重启路径，实例指针变化
	restart := hot
	restart.Common.ServerPort = 2
	if err := Apply(key, restart); err != nil {
		t.Fatalf("Common 变化应走重启路径: %v", err)
	}
	if svcPtr(t, key) == before {
		t.Fatal("Common 变化应重启 frp 实例")
	}
}
