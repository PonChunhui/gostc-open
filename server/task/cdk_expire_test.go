package task

import (
	"testing"
	"time"

	"server/model"
	"server/repository/cache"
)

// TestCdkExpireFallbackSwap 配置了用户级回落组与回落后配额：到期回落到 FallbackGroupCode，
// 并把回落后配额一次性交换进生效覆盖（含 0=无限制 的零值），随后重置回落字段。
func TestCdkExpireFallbackSwap(t *testing.T) {
	db := openPhase1DB(t, &model.SystemUser{}, &model.SystemUserGroup{}, &model.SystemUserQuota{})
	past := time.Now().Unix() - 100
	if err := db.SystemUser.Create(&model.SystemUser{
		Base: model.Base{Code: "u1"}, Account: "u1", GroupCode: "vip", GroupExpAt: past, PrevGroupCode: "free",
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.SystemUserQuota.Create(&model.SystemUserQuota{
		UserCode: "u1", TunnelLimit: model.QUOTA_INHERIT, MonthTraffic: model.QUOTA_INHERIT,
		FallbackGroupCode: "basic", FallbackTunnelLimit: 3, FallbackMonthTraffic: 0,
	}); err != nil {
		t.Fatal(err)
	}

	cdkExpire()

	user, _ := db.SystemUser.Where(db.SystemUser.Code.Eq("u1")).First()
	if user.GroupCode != "basic" || user.GroupExpAt != 0 || user.PrevGroupCode != "" {
		t.Fatalf("应回落到 basic 并清到期/原组: %+v", user)
	}
	quota, _ := db.SystemUserQuota.Where(db.SystemUserQuota.UserCode.Eq("u1")).First()
	if quota == nil {
		t.Fatal("配额行不应被删除")
	}
	if quota.TunnelLimit != 3 {
		t.Fatalf("回落后隧道应交换为3: %d", quota.TunnelLimit)
	}
	if quota.MonthTraffic != 0 {
		t.Fatalf("回落后流量应交换为0(无限制)且零值落库: %d", quota.MonthTraffic)
	}
	if quota.FallbackTunnelLimit != model.QUOTA_INHERIT || quota.FallbackMonthTraffic != model.QUOTA_INHERIT || quota.FallbackGroupCode != "" {
		t.Fatalf("回落字段应重置: %+v", quota)
	}
}

// TestCdkExpireNoQuota 无用户级配额：沿用旧行为回落到 PrevGroupCode。
func TestCdkExpireNoQuota(t *testing.T) {
	db := openPhase1DB(t, &model.SystemUser{}, &model.SystemUserGroup{}, &model.SystemUserQuota{})
	past := time.Now().Unix() - 100
	if err := db.SystemUser.Create(&model.SystemUser{
		Base: model.Base{Code: "u1"}, Account: "u1", GroupCode: "vip", GroupExpAt: past, PrevGroupCode: "free",
	}); err != nil {
		t.Fatal(err)
	}
	cdkExpire()
	user, _ := db.SystemUser.Where(db.SystemUser.Code.Eq("u1")).First()
	if user.GroupCode != "free" || user.GroupExpAt != 0 || user.PrevGroupCode != "" {
		t.Fatalf("无配额应回落到 PrevGroupCode=free: %+v", user)
	}
}

// TestCdkExpireQuotaNoFallbackGroup 配额仅设回落后隧道、未设回落组：组仍回落 PrevGroupCode，但配额交换发生。
func TestCdkExpireQuotaNoFallbackGroup(t *testing.T) {
	db := openPhase1DB(t, &model.SystemUser{}, &model.SystemUserGroup{}, &model.SystemUserQuota{})
	past := time.Now().Unix() - 100
	if err := db.SystemUser.Create(&model.SystemUser{
		Base: model.Base{Code: "u1"}, Account: "u1", GroupCode: "vip", GroupExpAt: past, PrevGroupCode: "free",
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.SystemUserQuota.Create(&model.SystemUserQuota{
		UserCode: "u1", TunnelLimit: 9, FallbackTunnelLimit: 2,
	}); err != nil {
		t.Fatal(err)
	}
	cdkExpire()
	user, _ := db.SystemUser.Where(db.SystemUser.Code.Eq("u1")).First()
	if user.GroupCode != "free" {
		t.Fatalf("未设回落组应沿用 PrevGroupCode=free: %s", user.GroupCode)
	}
	quota, _ := db.SystemUserQuota.Where(db.SystemUserQuota.UserCode.Eq("u1")).First()
	if quota.TunnelLimit != 2 || quota.FallbackTunnelLimit != model.QUOTA_INHERIT {
		t.Fatalf("隧道应交换为2并重置回落: %+v", quota)
	}
}

// TestCdkExpireSkipsUnexpired 未到期用户不被处理。
func TestCdkExpireSkipsUnexpired(t *testing.T) {
	db := openPhase1DB(t, &model.SystemUser{}, &model.SystemUserGroup{}, &model.SystemUserQuota{})
	future := time.Now().Unix() + 3600
	if err := db.SystemUser.Create(&model.SystemUser{
		Base: model.Base{Code: "u1"}, Account: "u1", GroupCode: "vip", GroupExpAt: future, PrevGroupCode: "free",
	}); err != nil {
		t.Fatal(err)
	}
	cdkExpire()
	user, _ := db.SystemUser.Where(db.SystemUser.Code.Eq("u1")).First()
	if user.GroupCode != "vip" || user.GroupExpAt != future {
		t.Fatalf("未到期用户不应被改动: %+v", user)
	}
}

// TestCdkExpireEmptyPrevFallsBackToDefault 无原组(PrevGroupCode空)且无用户级覆盖：到期回落默认免费组(RegisterGroupCode)。
func TestCdkExpireEmptyPrevFallsBackToDefault(t *testing.T) {
	db := openPhase1DB(t, &model.SystemUser{}, &model.SystemUserGroup{}, &model.SystemUserQuota{})
	if err := db.SystemUserGroup.Create(&model.SystemUserGroup{Base: model.Base{Code: "free"}, Name: "免费组", TunnelLimit: 2, MonthTraffic: 1}); err != nil {
		t.Fatal(err)
	}
	cache.SetSystemConfigBase(model.SystemConfigBase{RegisterGroupCode: "free"})
	past := time.Now().Unix() - 100
	if err := db.SystemUser.Create(&model.SystemUser{
		Base: model.Base{Code: "u1"}, Account: "u1", GroupCode: "vip", GroupExpAt: past, PrevGroupCode: "",
	}); err != nil {
		t.Fatal(err)
	}
	cdkExpire()
	user, _ := db.SystemUser.Where(db.SystemUser.Code.Eq("u1")).First()
	if user.GroupCode != "free" || user.GroupExpAt != 0 {
		t.Fatalf("无原组应回落默认免费组free: %+v", user)
	}
}

// TestCdkExpireEmptyPrevNoDefaultStaysNoGroup 无原组且未配置默认免费组：保持旧行为回落"无组"。
func TestCdkExpireEmptyPrevNoDefaultStaysNoGroup(t *testing.T) {
	db := openPhase1DB(t, &model.SystemUser{}, &model.SystemUserGroup{}, &model.SystemUserQuota{})
	cache.SetSystemConfigBase(model.SystemConfigBase{RegisterGroupCode: ""})
	past := time.Now().Unix() - 100
	if err := db.SystemUser.Create(&model.SystemUser{
		Base: model.Base{Code: "u1"}, Account: "u1", GroupCode: "vip", GroupExpAt: past, PrevGroupCode: "",
	}); err != nil {
		t.Fatal(err)
	}
	cdkExpire()
	user, _ := db.SystemUser.Where(db.SystemUser.Code.Eq("u1")).First()
	if user.GroupCode != "" {
		t.Fatalf("未配默认组应保持无组: %+v", user)
	}
}

// TestCdkExpireDefaultGroupMustExist 配置了默认免费组但该组不存在：不回落幽灵组，保持无组。
func TestCdkExpireDefaultGroupMustExist(t *testing.T) {
	db := openPhase1DB(t, &model.SystemUser{}, &model.SystemUserGroup{}, &model.SystemUserQuota{})
	cache.SetSystemConfigBase(model.SystemConfigBase{RegisterGroupCode: "ghost"})
	past := time.Now().Unix() - 100
	if err := db.SystemUser.Create(&model.SystemUser{
		Base: model.Base{Code: "u1"}, Account: "u1", GroupCode: "vip", GroupExpAt: past, PrevGroupCode: "",
	}); err != nil {
		t.Fatal(err)
	}
	cdkExpire()
	user, _ := db.SystemUser.Where(db.SystemUser.Code.Eq("u1")).First()
	if user.GroupCode != "" {
		t.Fatalf("默认组不存在不应回落幽灵组: %+v", user)
	}
}