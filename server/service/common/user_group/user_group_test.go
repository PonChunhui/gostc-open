package user_group

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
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
		&model.SystemUser{}, &model.SystemUserGroup{}, &model.SystemUserQuota{}, &model.SystemUserMembership{}, &model.SystemTrafficPack{},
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
	if err := VerifyCreate(db, "u1", "n1"); err == nil {
		t.Fatal("节点白名单覆盖应拦截 n1")
	}
	// 使用 n2 且无隧道 → 通过。
	if err := VerifyCreate(db, "u1", "n2"); err != nil {
		t.Fatalf("n2 应放行: %v", err)
	}
	// 建 1 条隧道后达到覆盖上限 1 → 拦截。
	if err := db.GostClientTunnel.Create(&model.GostClientTunnel{UserCode: "u1", NodeCode: "n2"}); err != nil {
		t.Fatal(err)
	}
	err := VerifyCreate(db, "u1", "n2")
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
	if err := VerifyCreate(db, "u1", "n9"); err != nil {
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

// TestLoadSnapshotPriority 权益快照覆盖商业条款；节点白名单实时；到期懒失效；管理员覆盖仍可个案调整。
func TestLoadSnapshotPriority(t *testing.T) {
	db := setupQuotaDB(t)
	mkGroup(t, db, "g1", 5, 10, "n1,n2", "")
	mkUser(t, db, "u1", "g1", 2)
	future := time.Now().Add(24 * time.Hour).Unix()
	if err := db.SystemUserMembership.Create(&model.SystemUserMembership{
		UserCode: "u1", PlanCode: "g1", PlanName: "专业版", TunnelLimit: 2, MonthTraffic: 50,
		Limiter: 8, ExpAt: future,
	}); err != nil {
		t.Fatal(err)
	}
	g := Load(db, "u1")
	if g == nil || g.TunnelLimit != 2 || g.MonthTraffic != 50 || g.Limiter != 8 {
		t.Fatalf("快照应覆盖商业条款: %+v", g)
	}
	if g.NodeCodes != "n1,n2" {
		t.Fatalf("节点白名单应实时读组: %s", g.NodeCodes)
	}
	// 管理员改组不影响快照用户
	if _, err := db.SystemUserGroup.Where(db.SystemUserGroup.Code.Eq("g1")).UpdateSimple(db.SystemUserGroup.TunnelLimit.Value(1)); err != nil {
		t.Fatal(err)
	}
	if g := Load(db, "u1"); g.TunnelLimit != 2 {
		t.Fatalf("组编辑不应影响快照用户: %+v", g)
	}
	// 管理员用户级覆盖仍可个案调整（覆盖>快照）
	mkQuota(t, db, "u1", model.SystemUserQuota{TunnelLimit: 9, MonthTraffic: model.QUOTA_INHERIT})
	if g := Load(db, "u1"); g.TunnelLimit != 9 {
		t.Fatalf("管理员覆盖应优先于快照: %+v", g)
	}
	// 快照到期 → 回落组基线
	if _, err := db.SystemUserMembership.Where(db.SystemUserMembership.UserCode.Eq("u1")).UpdateSimple(db.SystemUserMembership.ExpAt.Value(time.Now().Add(-time.Hour).Unix())); err != nil {
		t.Fatal(err)
	}
	if g := Load(db, "u1"); g.TunnelLimit != 9 || g.MonthTraffic != 10 {
		t.Fatalf("到期快照应失效回落组基线(覆盖仍在): %+v", g)
	}
}

// TestGrantMembershipSnapshotAndTunnelSync 授予写快照+零价隧道到期对齐+续期重快照。
func TestGrantMembershipSnapshotAndTunnelSync(t *testing.T) {
	db := setupQuotaDB(t)
	mkGroup(t, db, "free", 1, 1, "", "")
	mkGroup(t, db, "pro", 5, 100, "", "")
	if _, err := db.SystemUserGroup.Where(db.SystemUserGroup.Code.Eq("pro")).UpdateSimple(
		db.SystemUserGroup.Limiter.Value(10), db.SystemUserGroup.RLimiter.Value(20),
	); err != nil {
		t.Fatal(err)
	}
	mkUser(t, db, "u1", "free", 2)
	user, _ := db.SystemUser.Where(db.SystemUser.Code.Eq("u1")).First()
	// 一条零价订阅隧道（旧到期）+ 一条存量计费隧道（不受影响）
	if err := db.GostClientTunnel.Create(&model.GostClientTunnel{
		Base: model.Base{Code: "sub1"}, UserCode: "u1", NodeCode: "n1", ClientCode: "c1",
		GostClientConfig: model.GostClientConfig{ChargingType: model.GOST_CONFIG_CHARGING_CUCLE_DAY, Cycle: 0, ExpAt: 1000},
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.GostClientTunnel.Create(&model.GostClientTunnel{
		Base: model.Base{Code: "legacy1"}, UserCode: "u1", NodeCode: "n1", ClientCode: "c1",
		GostClientConfig: model.GostClientConfig{ChargingType: model.GOST_CONFIG_CHARGING_CUCLE_DAY, Cycle: 30, Amount: decimal.NewFromInt(10), ExpAt: 2000},
	}); err != nil {
		t.Fatal(err)
	}
	if err := GrantMembership(db, user, "pro", 30, "tier1", "order1", model.MEMBERSHIP_SOURCE_CASH); err != nil {
		t.Fatal(err)
	}
	snap, _ := db.SystemUserMembership.Where(db.SystemUserMembership.UserCode.Eq("u1")).First()
	if snap == nil || snap.TunnelLimit != 5 || snap.MonthTraffic != 100 || snap.Limiter != 10 || snap.TierCode != "tier1" {
		t.Fatalf("快照不符: %+v", snap)
	}
	if snap.ExpAt != user.GroupExpAt || snap.ExpAt == 0 {
		t.Fatalf("快照到期应与会员一致: %+v", snap)
	}
	sub, _ := db.GostClientTunnel.Where(db.GostClientTunnel.Code.Eq("sub1")).First()
	if sub.ExpAt != user.GroupExpAt {
		t.Fatalf("订阅隧道到期应对齐会员: %d != %d", sub.ExpAt, user.GroupExpAt)
	}
	if ci := cache.GetTunnelInfo("sub1"); ci.ExpAt != user.GroupExpAt {
		t.Fatalf("FRP 缓存应同步: %+v", ci)
	}
	legacy, _ := db.GostClientTunnel.Where(db.GostClientTunnel.Code.Eq("legacy1")).First()
	if legacy.ExpAt != 2000 {
		t.Fatalf("存量计费隧道不应受影响: %d", legacy.ExpAt)
	}
	// 续期：延期 + 按当前条款重快照
	if _, err := db.SystemUserGroup.Where(db.SystemUserGroup.Code.Eq("pro")).UpdateSimple(db.SystemUserGroup.TunnelLimit.Value(8)); err != nil {
		t.Fatal(err)
	}
	oldExp := user.GroupExpAt
	if err := GrantMembership(db, user, "pro", 30, "tier1", "order2", model.MEMBERSHIP_SOURCE_CASH); err != nil {
		t.Fatal(err)
	}
	if user.GroupExpAt != oldExp+30*86400 {
		t.Fatalf("同组续期应叠加: %d", user.GroupExpAt)
	}
	snap, _ = db.SystemUserMembership.Where(db.SystemUserMembership.UserCode.Eq("u1")).First()
	if snap.TunnelLimit != 8 || snap.ExpAt != user.GroupExpAt {
		t.Fatalf("续期应重快照当前条款: %+v", snap)
	}
}

// TestLoadTrafficPackMerge 未到期流量包叠加月流量；到期包忽略；不限(0)不叠加。
func TestLoadTrafficPackMerge(t *testing.T) {
	db := setupQuotaDB(t)
	mkGroup(t, db, "g1", 5, 10, "", "")
	mkUser(t, db, "u1", "g1", 2)
	now := time.Now().Unix()
	if err := db.SystemTrafficPack.Create(&model.SystemTrafficPack{UserCode: "u1", PackID: "p50", GB: 50, ExpAt: now + 3600}); err != nil {
		t.Fatal(err)
	}
	if err := db.SystemTrafficPack.Create(&model.SystemTrafficPack{UserCode: "u1", PackID: "p10", GB: 10, ExpAt: now - 3600}); err != nil {
		t.Fatal(err)
	}
	if g := Load(db, "u1"); g == nil || g.MonthTraffic != 60 {
		t.Fatalf("月流量应为10+50=60: %+v", g)
	}
	if ActivePackGB(db, "u1") != 50 {
		t.Fatal("到期包不应计入")
	}
	// 不限组：包无意义，保持0
	mkGroup(t, db, "g0", 5, 0, "", "")
	mkUser(t, db, "u2", "g0", 2)
	if err := db.SystemTrafficPack.Create(&model.SystemTrafficPack{UserCode: "u2", PackID: "p50", GB: 50, ExpAt: now + 3600}); err != nil {
		t.Fatal(err)
	}
	if g := Load(db, "u2"); g == nil || g.MonthTraffic != 0 {
		t.Fatalf("不限应保持0: %+v", g)
	}
}
