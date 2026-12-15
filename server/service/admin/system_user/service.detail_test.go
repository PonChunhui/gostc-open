package service

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"server/model"
	"server/repository/cache"
)

func TestDetailUserNotFound(t *testing.T) {
	setupUserDB(t)
	svc := &service{}
	_, err := svc.Detail(DetailReq{Code: "ghost"})
	if err == nil || err.Error() != "用户不存在" {
		t.Fatalf("用户不存在应报错: %v", err)
	}
}

// TestDetailFullMapping 全字段映射：基本信息/绑定/OTP/用户组/回落组/配额嵌套/流量/资源计数。
func TestDetailFullMapping(t *testing.T) {
	db := setupUserDB(t)
	svc := &service{}
	for _, g := range []struct {
		code, name      string
		tunnel, traffic int
	}{
		{"g1", "黄金", 5, 10}, {"free", "免费组", 0, 0},
	} {
		if err := db.SystemUserGroup.Create(&model.SystemUserGroup{Base: model.Base{Code: g.code}, Name: g.name, TunnelLimit: g.tunnel, MonthTraffic: g.traffic}); err != nil {
			t.Fatal(err)
		}
	}
	expAt := time.Date(2027, 1, 1, 0, 0, 0, 0, time.Local).Unix()
	loginAt := time.Date(2026, 12, 15, 9, 30, 0, 0, time.Local).Unix()
	prevLoginAt := time.Date(2026, 12, 14, 8, 0, 0, 0, time.Local).Unix()
	user := &model.SystemUser{
		Base: model.Base{Code: "u1"}, Account: "alice", Admin: 2, Status: 2, BanReason: "违规",
		Amount: decimal.NewFromFloat(12.5), Remark: "测试用户", OtpKey: "otp-secret",
		GroupCode: "g1", GroupExpAt: expAt, PrevGroupCode: "free",
		LoginAt: loginAt, LoginIP: "1.1.1.1", LoginUA: "Mozilla/5.0 (Macintosh) Chrome/120.0",
		PrevLoginAt: prevLoginAt, PrevLoginIP: "2.2.2.2",
	}
	if err := db.SystemUser.Create(user); err != nil {
		t.Fatal(err)
	}
	if err := db.SystemUserEmail.Create(&model.SystemUserEmail{Base: model.Base{Code: "e1"}, Email: "a@b.com", UserCode: "u1"}); err != nil {
		t.Fatal(err)
	}
	if err := db.SystemUserPhone.Create(&model.SystemUserPhone{Base: model.Base{Code: "p1"}, Phone: "13800000000", UserCode: "u1"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.QuotaSave(QuotaSaveReq{Code: "u1", TunnelLimit: 2, MonthTraffic: 0, NodeCodes: "n1", ConfigCodes: "*", Remark: "覆盖"}); err != nil {
		t.Fatal(err)
	}
	cache.IncreaseObs(time.Now().Format(time.DateOnly), "t1", "c1", "n1", "u1", cache.TunnelObs{InputBytes: 100, OutputBytes: 200})
	// 资源：u1 名下 1客户端/1域名/2转发/1私有/1代理/1P2P；u2 的行不应计入。
	mkUserQ(t, db, "u2", "")
	if err := db.GostClient.Create(&model.GostClient{Base: model.Base{Code: "c1"}, Name: "客户端1", UserCode: "u1", Key: "key1"}); err != nil {
		t.Fatal(err)
	}
	if err := db.GostClient.Create(&model.GostClient{Base: model.Base{Code: "c2"}, Name: "客户端2", UserCode: "u2", Key: "key2"}); err != nil {
		t.Fatal(err)
	}
	if err := db.GostClientHost.Create(&model.GostClientHost{Base: model.Base{Code: "h1"}, UserCode: "u1"}); err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{"f1", "f2"} {
		if err := db.GostClientForward.Create(&model.GostClientForward{Base: model.Base{Code: code}, UserCode: "u1"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.GostClientTunnel.Create(&model.GostClientTunnel{Base: model.Base{Code: "t1"}, UserCode: "u1"}); err != nil {
		t.Fatal(err)
	}
	if err := db.GostClientProxy.Create(&model.GostClientProxy{Base: model.Base{Code: "x1"}, UserCode: "u1"}); err != nil {
		t.Fatal(err)
	}
	if err := db.GostClientP2P.Create(&model.GostClientP2P{Base: model.Base{Code: "p2p1"}, UserCode: "u1"}); err != nil {
		t.Fatal(err)
	}

	resp, err := svc.Detail(DetailReq{Code: "u1"})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Code != "u1" || resp.Account != "alice" || resp.Admin != 2 || resp.Status != 2 || resp.BanReason != "违规" || resp.Remark != "测试用户" {
		t.Fatalf("基本信息不符: %+v", resp)
	}
	if resp.Amount.String() != "12.5" {
		t.Fatalf("积分不符: %s", resp.Amount.String())
	}
	if resp.CreatedAt != user.CreatedAt.Format(time.DateTime) || resp.UpdatedAt != user.UpdatedAt.Format(time.DateTime) {
		t.Fatalf("时间格式化不符: created=%s updated=%s", resp.CreatedAt, resp.UpdatedAt)
	}
	if resp.Email != "a@b.com" || resp.Phone != "13800000000" || resp.Otp != 1 {
		t.Fatalf("绑定/OTP不符: %+v", resp)
	}
	if resp.LoginAt != time.Unix(loginAt, 0).Format(time.DateTime) || resp.LoginIP != "1.1.1.1" ||
		resp.LoginUA != "Mozilla/5.0 (Macintosh) Chrome/120.0" {
		t.Fatalf("登录信息不符: %+v", resp)
	}
	if resp.PrevLoginAt != time.Unix(prevLoginAt, 0).Format(time.DateTime) || resp.PrevLoginIP != "2.2.2.2" {
		t.Fatalf("上次登录信息不符: %+v", resp)
	}
	if resp.GroupCode != "g1" || resp.GroupName != "黄金" || resp.GroupExpAt != time.Unix(expAt, 0).Format(time.DateTime) {
		t.Fatalf("用户组不符: %+v", resp)
	}
	if resp.PrevGroupCode != "free" || resp.PrevGroupName != "免费组" {
		t.Fatalf("回落组不符: %+v", resp)
	}
	if resp.Quota.TunnelLimit != 2 || resp.Quota.MonthTraffic != 0 || resp.Quota.NodeCodes != "n1" || resp.Quota.ConfigCodes != "*" {
		t.Fatalf("配额覆盖不符: %+v", resp.Quota)
	}
	if resp.Quota.GroupTunnelLimit != 5 || resp.Quota.GroupMonthTraffic != 10 || resp.Quota.EffectiveTunnelLimit != 2 || resp.Quota.EffectiveMonthTraffic != 0 {
		t.Fatalf("组基线/生效值不符: %+v", resp.Quota)
	}
	if resp.InputBytes != 100 || resp.OutputBytes != 200 {
		t.Fatalf("流量不符: in=%d out=%d", resp.InputBytes, resp.OutputBytes)
	}
	if resp.ClientCount != 1 || resp.HostCount != 1 || resp.ForwardCount != 2 || resp.TunnelCount != 1 || resp.ProxyCount != 1 || resp.P2PCount != 1 {
		t.Fatalf("资源计数不符: %+v", resp)
	}
}

// TestDetailDefaults 无绑定/无组/无配额/无资源时零值正确：otp=2、到期空=永久、配额默认-1。
func TestDetailDefaults(t *testing.T) {
	db := setupUserDB(t)
	svc := &service{}
	mkUserQ(t, db, "u1", "")
	resp, err := svc.Detail(DetailReq{Code: "u1"})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Email != "" || resp.Phone != "" || resp.Otp != 2 {
		t.Fatalf("无绑定应零值且otp=2: %+v", resp)
	}
	if resp.LoginAt != "" || resp.LoginIP != "" || resp.LoginUA != "" || resp.PrevLoginAt != "" || resp.PrevLoginIP != "" {
		t.Fatalf("从未登录应零值: %+v", resp)
	}
	if resp.GroupName != "" || resp.GroupExpAt != "" || resp.PrevGroupName != "" {
		t.Fatalf("无组应零值: %+v", resp)
	}
	if resp.Quota.TunnelLimit != model.QUOTA_INHERIT || resp.Quota.MonthTraffic != model.QUOTA_INHERIT {
		t.Fatalf("无配额行应默认-1: %+v", resp.Quota)
	}
	if resp.InputBytes != 0 || resp.OutputBytes != 0 {
		t.Fatalf("无流量应0: %+v", resp)
	}
	if resp.ClientCount != 0 || resp.HostCount != 0 || resp.ForwardCount != 0 || resp.TunnelCount != 0 || resp.ProxyCount != 0 || resp.P2PCount != 0 {
		t.Fatalf("无资源应0: %+v", resp)
	}
}
