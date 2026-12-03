package task

import (
	"testing"
	"time"

	"server/model"
)

// TestUpdateTagMonotonic C3/F5：同一秒内两次保存必须产生不同且单调递增的 tag 分量。
// 原秒级 tag（time.DateTime）会让同秒双更新 tag 相同 → 客户端 checkUpdate 拒绝第二次（B4）。
// 改用 UnixNano 后，SQLite/gormlite 回读保留亚秒精度，两次快速更新分量必然不同且递增。
func TestUpdateTagMonotonic(t *testing.T) {
	q := openPhase1DB(t, &model.GostClientHost{})
	_ = q.GostClientHost.Create(&model.GostClientHost{Base: model.Base{Code: "p1"}, ClientCode: "c1", NodeCode: "N1", Enable: 1})
	h1, _ := q.GostClientHost.Where(q.GostClientHost.Code.Eq("p1")).First()
	n1 := h1.UpdatedAt.UnixNano()

	// 同秒内第二次更新（不 Sleep，模拟用户 1s 内连续两次保存）
	_, _ = q.GostClientHost.Where(q.GostClientHost.Code.Eq("p1")).UpdateSimple(q.GostClientHost.TargetIp.Value("9.9.9.9"))
	h2, _ := q.GostClientHost.Where(q.GostClientHost.Code.Eq("p1")).First()
	n2 := h2.UpdatedAt.UnixNano()

	if n2 <= n1 {
		t.Fatalf("同秒双更新 tag 分量必须单调递增: n1=%d n2=%d（亚秒精度丢失，C3 失效）", n1, n2)
	}
	// 亚秒精度确实被保留（至少一次更新落在非整秒），否则同秒碰撞仍可能发生
	if n1%int64(time.Second) == 0 && n2%int64(time.Second) == 0 {
		t.Fatalf("UpdatedAt 退化为整秒精度，同秒双更新会碰撞: n1=%d n2=%d", n1, n2)
	}
}