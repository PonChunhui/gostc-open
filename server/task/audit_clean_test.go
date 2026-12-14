package task

import (
	"testing"
	"time"

	"server/global"
	"server/model"
)

// TestAuditCleanRemovesExpiredOnly 只删除超过保留期的审计日志，保留近期记录。
func TestAuditCleanRemovesExpiredOnly(t *testing.T) {
	db := openPhase1DB(t, &model.SystemAuditLog{})
	global.Config.Audit.RetentionDays = 180
	defer func() { global.Config.Audit.RetentionDays = 0 }()

	now := time.Now()
	expired := &model.SystemAuditLog{
		UserCode: "u-old", Account: "old", Method: "POST", Path: "/old", Status: 200,
	}
	expired.CreatedAt = now.AddDate(0, 0, -200)
	fresh := &model.SystemAuditLog{
		UserCode: "u-new", Account: "new", Method: "POST", Path: "/new", Status: 200,
	}
	fresh.CreatedAt = now.AddDate(0, 0, -1)
	if err := db.SystemAuditLog.Create(expired, fresh); err != nil {
		t.Fatal(err)
	}

	auditClean()

	got, err := db.SystemAuditLog.Find()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Path != "/new" {
		t.Fatalf("应仅保留近期审计记录, 实得 %+v", got)
	}
}

// TestAuditCleanDefaultRetention RetentionDays<=0 时按默认 180 天处理。
func TestAuditCleanDefaultRetention(t *testing.T) {
	db := openPhase1DB(t, &model.SystemAuditLog{})
	global.Config.Audit.RetentionDays = 0

	now := time.Now()
	expired := &model.SystemAuditLog{Path: "/expired", Method: "POST"}
	expired.CreatedAt = now.AddDate(0, 0, -200)
	fresh := &model.SystemAuditLog{Path: "/fresh", Method: "POST"}
	fresh.CreatedAt = now.AddDate(0, 0, -10)
	if err := db.SystemAuditLog.Create(expired, fresh); err != nil {
		t.Fatal(err)
	}

	auditClean()

	got, err := db.SystemAuditLog.Find()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Path != "/fresh" {
		t.Fatalf("默认保留期应仅保留近期记录, 实得 %+v", got)
	}
}
