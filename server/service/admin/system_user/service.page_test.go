package service

import (
	"testing"

	"server/model"
)

// TestPageIncludesPhone 列表分页返回绑定手机号；未绑定为空，邮箱字段保持兼容。
func TestPageIncludesPhone(t *testing.T) {
	db := setupUserDB(t)
	svc := &service{}
	mkUserQ(t, db, "u1", "")
	mkUserQ(t, db, "u2", "")

	if err := db.SystemUserEmail.Create(&model.SystemUserEmail{Base: model.Base{Code: "e1"}, Email: "u1@example.com", UserCode: "u1"}); err != nil {
		t.Fatal(err)
	}
	if err := db.SystemUserPhone.Create(&model.SystemUserPhone{Base: model.Base{Code: "p1"}, Phone: "13800000001", UserCode: "u1"}); err != nil {
		t.Fatal(err)
	}

	list, total := svc.Page(PageReq{})
	if total != 2 || len(list) != 2 {
		t.Fatalf("应返回 2 条, total=%d len=%d", total, len(list))
	}
	byAccount := make(map[string]Item, len(list))
	for _, item := range list {
		byAccount[item.Account] = item
	}
	if byAccount["u1"].Phone != "13800000001" {
		t.Fatalf("u1 手机号应为 13800000001, 实得 %q", byAccount["u1"].Phone)
	}
	if byAccount["u2"].Phone != "" {
		t.Fatalf("未绑定手机号应为空, 实得 %q", byAccount["u2"].Phone)
	}
	if byAccount["u1"].Email != "u1@example.com" {
		t.Fatalf("邮箱字段应保持兼容, 实得 %q", byAccount["u1"].Email)
	}
}
