package user_group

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

func setupQuotaDB(t *testing.T) *query.Query {
	t.Helper()
	dir := t.TempDir()
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "t.db")), &gorm.Config{NamingStrategy: schema.NamingStrategy{SingularTable: true}})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(
		&model.SystemUser{}, &model.SystemUserGroup{}, &model.SystemUserQuota{},
		&model.GostClientTunnel{}, &model.GostClientForward{}, &model.GostClientHost{},
		&model.GostClientProxy{}, &model.GostClientP2P{}, &model.GostNodeBind{},
	); err != nil {
		t.Fatal(err)
	}
	q := query.Use(db)
	query.SetDefault(db)
	global.Cache = memory.NewMemory(filepath.Join(dir, "cache.db"), time.Hour)
	global.Logger = zap.NewNop()
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return q
}

func mkUser(t *testing.T, db *query.Query, code, groupCode string, admin int) {
	t.Helper()
	if err := db.SystemUser.Create(&model.SystemUser{Base: model.Base{Code: code}, Account: code, Admin: admin, GroupCode: groupCode}); err != nil {
		t.Fatal(err)
	}
}

func mkGroup(t *testing.T, db *query.Query, code string, tunnel, traffic int, nodeCodes, configCodes string) {
	t.Helper()
	if err := db.SystemUserGroup.Create(&model.SystemUserGroup{
		Base: model.Base{Code: code}, Name: code, TunnelLimit: tunnel, MonthTraffic: traffic,
		NodeCodes: nodeCodes, ConfigCodes: configCodes,
	}); err != nil {
		t.Fatal(err)
	}
}

func mkQuota(t *testing.T, db *query.Query, userCode string, q model.SystemUserQuota) {
	t.Helper()
	q.UserCode = userCode
	if err := db.SystemUserQuota.Create(&q); err != nil {
		t.Fatal(err)
	}
}

// TestLoadMergeMatrix 覆盖 Load 的组基线 + 用户覆盖合并语义。
func TestLoadMergeMatrix(t *testing.T) {
	db := setupQuotaDB(t)
	mkGroup(t, db, "g1", 5, 10, "n1,n2", "c1")

	t.Run("管理员_不受限", func(t *testing.T) {
		mkUser(t, db, "admin1", "g1", model.SYSTEM_IS_ADMIN)
		mkQuota(t, db, "admin1", model.SystemUserQuota{TunnelLimit: 1})
		if Load(db, "admin1") != nil {
			t.Fatal("管理员应返回 nil")
		}
	})

	t.Run("无组无覆盖_不限制", func(t *testing.T) {
		mkUser(t, db, "u0", "", 2)
		if Load(db, "u0") != nil {
			t.Fatal("无组无覆盖应返回 nil")
		}
	})

	t.Run("仅组_返回组基线", func(t *testing.T) {
		mkUser(t, db, "u1", "g1", 2)
		g := Load(db, "u1")
		if g == nil || g.TunnelLimit != 5 || g.MonthTraffic != 10 || g.NodeCodes != "n1,n2" {
			t.Fatalf("组基线不符: %+v", g)
		}
	})

	t.Run("组加数值覆盖", func(t *testing.T) {
		mkUser(t, db, "u2", "g1", 2)
		mkQuota(t, db, "u2", model.SystemUserQuota{TunnelLimit: 2, MonthTraffic: model.QUOTA_INHERIT})
		g := Load(db, "u2")
		if g == nil || g.TunnelLimit != 2 || g.MonthTraffic != 10 {
			t.Fatalf("隧道应覆盖为2、流量继承10: %+v", g)
		}
		if g.NodeCodes != "n1,n2" {
			t.Fatalf("白名单应继承组: %s", g.NodeCodes)
		}
	})

	t.Run("覆盖为0_解除组限制", func(t *testing.T) {
		mkUser(t, db, "u3", "g1", 2)
		mkQuota(t, db, "u3", model.SystemUserQuota{TunnelLimit: 0, MonthTraffic: 0})
		g := Load(db, "u3")
		if g == nil || g.TunnelLimit != 0 || g.MonthTraffic != 0 {
			t.Fatalf("0 应表无限制: %+v", g)
		}
	})

	t.Run("白名单覆盖与星号", func(t *testing.T) {
		mkUser(t, db, "u4", "g1", 2)
		mkQuota(t, db, "u4", model.SystemUserQuota{NodeCodes: "n9", ConfigCodes: "*"})
		g := Load(db, "u4")
		if g == nil || g.NodeCodes != "n9" || g.ConfigCodes != "" {
			t.Fatalf("节点应覆盖n9、套餐*应转空(全部): %+v", g)
		}
		if !AllowConfig(g, "anything") {
			t.Fatal("* 应允许全部套餐")
		}
		if AllowNode(g, "n1") || !AllowNode(g, "n9") {
			t.Fatal("节点白名单应仅允许 n9")
		}
	})

	t.Run("无组有显式覆盖_合成组", func(t *testing.T) {
		mkUser(t, db, "u5", "", 2)
		mkQuota(t, db, "u5", model.SystemUserQuota{TunnelLimit: 3, MonthTraffic: model.QUOTA_INHERIT})
		g := Load(db, "u5")
		if g == nil || g.Name != "自定义配额" || g.TunnelLimit != 3 || g.MonthTraffic != 0 {
			t.Fatalf("无组显式覆盖应合成组: %+v", g)
		}
	})

	t.Run("无组全继承_不限制", func(t *testing.T) {
		mkUser(t, db, "u6", "", 2)
		mkQuota(t, db, "u6", model.SystemUserQuota{TunnelLimit: model.QUOTA_INHERIT, MonthTraffic: model.QUOTA_INHERIT})
		if Load(db, "u6") != nil {
			t.Fatal("无组且全继承应返回 nil")
		}
	})

	t.Run("合并不修改组基线", func(t *testing.T) {
		mkUser(t, db, "u7", "g1", 2)
		mkQuota(t, db, "u7", model.SystemUserQuota{TunnelLimit: 1})
		_ = Load(db, "u7")
		base, _ := db.SystemUserGroup.Where(db.SystemUserGroup.Code.Eq("g1")).First()
		if base.TunnelLimit != 5 {
			t.Fatalf("组基线被污染: %d", base.TunnelLimit)
		}
	})
}

// TestVerifyCreateOverride 覆盖生效后 VerifyCreate 的隧道数量与白名单拦截。
func TestVerifyCreateOverride(t *testing.T) {
	db := setupQuotaDB(t)
	mkGroup(t, db, "g1", 100, 0, "n1", "")
	mkUser(t, db, "u1", "g1", 2)
	mkQuota(t, db, "u1", model.SystemUserQuota{TunnelLimit: 1, NodeCodes: "n2"})

	// 节点白名单覆盖为 n2，使用 n1 应被拒。
	if err := VerifyCreate(db, "u1", "n1", ""); err == nil {
		t.Fatal("节点白名单覆盖应拦截 n1")
	}
	// 使用 n2 且无隧道 → 通过。
	if err := VerifyCreate(db, "u1", "n2", ""); err != nil {
		t.Fatalf("n2 应放行: %v", err)
	}
	// 建 1 条隧道后达到覆盖上限 1 → 拦截。
	if err := db.GostClientTunnel.Create(&model.GostClientTunnel{UserCode: "u1", NodeCode: "n2"}); err != nil {
		t.Fatal(err)
	}
	err := VerifyCreate(db, "u1", "n2", "")
	if err == nil || err.Error() != "隧道数量已达上限" {
		t.Fatalf("应报隧道数量已达上限, 实得 %v", err)
	}
}

// TestVerifyCreateSelfBoundExempt 自建节点豁免白名单但仍计隧道数。
func TestVerifyCreateSelfBoundExempt(t *testing.T) {
	db := setupQuotaDB(t)
	mkGroup(t, db, "g1", 0, 0, "n1", "")
	mkUser(t, db, "u1", "g1", 2)
	mkQuota(t, db, "u1", model.SystemUserQuota{NodeCodes: "n2"})
	if err := db.GostNodeBind.Create(&model.GostNodeBind{NodeCode: "n9", UserCode: "u1"}); err != nil {
		t.Fatal(err)
	}
	// n9 不在白名单，但为自建节点 → 豁免放行。
	if err := VerifyCreate(db, "u1", "n9", ""); err != nil {
		t.Fatalf("自建节点应豁免白名单: %v", err)
	}
}

// TestLimitsCachedAndDel 覆盖 FRP 钩子缓存读取合并限额与失效。
func TestLimitsCachedAndDel(t *testing.T) {
	db := setupQuotaDB(t)
	mkGroup(t, db, "g1", 5, 10, "", "")
	mkUser(t, db, "u1", "g1", 2)

	if l := LimitsCached("u1"); l.TunnelLimit != 5 || l.MonthTraffic != 10 {
		t.Fatalf("缓存应回填组基线: %+v", l)
	}
	// 加覆盖后失效缓存 → 读到合并值。
	mkQuota(t, db, "u1", model.SystemUserQuota{TunnelLimit: 2, MonthTraffic: 3})
	cache.DelUserGroupLimit("u1")
	if l := LimitsCached("u1"); l.TunnelLimit != 2 || l.MonthTraffic != 3 {
		t.Fatalf("失效后应读合并覆盖: %+v", l)
	}
	// 再次读取命中缓存（值不变）。
	if l := LimitsCached("u1"); l.TunnelLimit != 2 || l.MonthTraffic != 3 {
		t.Fatalf("缓存命中值不符: %+v", l)
	}
}