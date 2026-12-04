package task

import (
	"testing"
	"time"

	"server/model"
	"server/repository/cache"
)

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
