package bootstrap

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
	"server/repository/cache"
	"server/repository/query"
)

type warmupTestORM struct{ db *gorm.DB }

func (w warmupTestORM) GetDB() *gorm.DB                 { return w.db }
func (w warmupTestORM) AutoMigrate(tables ...any) error { return w.db.AutoMigrate(tables...) }
func (w warmupTestORM) Close()                          {}

func openWarmupDB(t *testing.T) (*gorm.DB, *query.Query) {
	t.Helper()
	dir := t.TempDir()
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "t.db")), &gorm.Config{NamingStrategy: schema.NamingStrategy{SingularTable: true}})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(
		&model.GostAuth{},
		&model.GostClientHost{},
		&model.GostClientForward{},
		&model.GostClientTunnel{},
		&model.GostClientProxy{},
		&model.GostClientP2P{},
	); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return db, query.Use(db)
}

func seedWarmupData(t *testing.T, db *gorm.DB) {
	t.Helper()
	cfg := model.GostClientConfig{ChargingType: model.GOST_CONFIG_CHARGING_CUCLE_DAY, ExpAt: 123, Limiter: 10, LimitTotal: 5}
	if err := db.Create(&model.GostAuth{TunnelType: model.GOST_TUNNEL_TYPE_HOST, TunnelCode: "t-host", User: "u", Password: "p"}).Error; err != nil {
		t.Fatal(err)
	}
	// 不完整的凭据必须跳过，不能写入缓存。
	if err := db.Create(&model.GostAuth{TunnelType: model.GOST_TUNNEL_TYPE_HOST, TunnelCode: "t-bad", User: "bad", Password: ""}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.GostClientHost{Base: model.Base{Code: "t-host"}, ClientCode: "c1", UserCode: "u1", NodeCode: "n1", GostClientConfig: cfg}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.GostClientForward{Base: model.Base{Code: "t-forward"}, ClientCode: "c1", UserCode: "u1", NodeCode: "n1", GostClientConfig: cfg}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.GostClientTunnel{Base: model.Base{Code: "t-tunnel"}, ClientCode: "c1", UserCode: "u1", NodeCode: "n1", GostClientConfig: cfg}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.GostClientProxy{Base: model.Base{Code: "t-proxy"}, ClientCode: "c1", UserCode: "u1", NodeCode: "n1", GostClientConfig: cfg}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.GostClientP2P{Base: model.Base{Code: "t-p2p"}, ClientCode: "c1", UserCode: "u1", NodeCode: "n1", GostClientConfig: cfg}).Error; err != nil {
		t.Fatal(err)
	}
}

func useWarmupCache(t *testing.T) {
	t.Helper()
	global.Cache = memory.NewMemory(filepath.Join(t.TempDir(), "cache.db"), time.Hour)
	global.Logger = zap.NewNop()
}

// H1 回归：面板启动时从 DB 预热鉴权与五类隧道缓存，
// 避免面板硬重启/缓存丢失后 Login 返回 unauthorized。
func TestWarmupCacheLoadsAuthAndTunnels(t *testing.T) {
	db, q := openWarmupDB(t)
	useWarmupCache(t)
	seedWarmupData(t, db)

	auths, tunnels, err := warmupCache(q)
	if err != nil {
		t.Fatal(err)
	}
	if auths != 1 {
		t.Fatalf("auth count = %d, want 1", auths)
	}
	if tunnels != 5 {
		t.Fatalf("tunnel count = %d, want 5", tunnels)
	}
	if got := cache.GetGostAuth("u", "p"); got != "t-host" {
		t.Fatalf("GetGostAuth = %q, want t-host", got)
	}
	if got := cache.GetGostAuth("bad", ""); got != "" {
		t.Fatalf("incomplete auth must be skipped, got %q", got)
	}
	for code, typ := range map[string]int{
		"t-host":    model.GOST_TUNNEL_TYPE_HOST,
		"t-forward": model.GOST_TUNNEL_TYPE_FORWARD,
		"t-tunnel":  model.GOST_TUNNEL_TYPE_TUNNEL,
		"t-proxy":   model.GOST_TUNNEL_TYPE_PROXY,
		"t-p2p":     model.GOST_TUNNEL_TYPE_P2P,
	} {
		info := cache.GetTunnelInfo(code)
		if info.Code != code || info.Type != typ {
			t.Fatalf("tunnel %s info = %+v", code, info)
		}
		if info.ExpAt != 123 || info.Limiter != 10 || info.LimitTotal != 5 {
			t.Fatalf("tunnel %s billing fields = %+v", code, info)
		}
	}
}

func TestInitCacheWarmup(t *testing.T) {
	db, _ := openWarmupDB(t)
	useWarmupCache(t)
	seedWarmupData(t, db)
	global.DB = warmupTestORM{db: db}
	t.Cleanup(func() { global.DB = nil })

	InitCacheWarmup()
	if got := cache.GetGostAuth("u", "p"); got != "t-host" {
		t.Fatalf("InitCacheWarmup did not warm auth: %q", got)
	}

	// 环境变量关闭时不得写入。
	useWarmupCache(t)
	t.Setenv("GOSTC_CACHE_WARMUP", "false")
	InitCacheWarmup()
	if got := cache.GetGostAuth("u", "p"); got != "" {
		t.Fatalf("warmup should be disabled, got %q", got)
	}
}

func TestWarmupCacheNilQuery(t *testing.T) {
	if _, _, err := warmupCache(nil); err == nil {
		t.Fatal("nil query should return error")
	}
}
