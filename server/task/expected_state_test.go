package task

import (
	"strconv"
	"testing"

	"server/model"
	"server/service/engine"
)

// TestClientExpectedState C2：期望态由各隧道 updatedAt 派生（与推送公式同源），
// 并套用 warn_msg 过滤——停用/封禁的隧道不纳入期望态，避免对账误报漂移。
func TestClientExpectedState(t *testing.T) {
	q := openPhase1DB(t, &model.GostNode{}, &model.GostClientHost{}, &model.GostClientForward{},
		&model.GostClientTunnel{}, &model.GostClientProxy{}, &model.GostClientP2P{}, &model.FrpClientCfg{})

	_ = q.GostNode.Create(&model.GostNode{Base: model.Base{Code: "N1"}, Key: "nk", Name: "n", Domain: "x.shop"})
	// 启用 host → 纳入期望态
	_ = q.GostClientHost.Create(&model.GostClientHost{Base: model.Base{Code: "h1"}, ClientCode: "c1", NodeCode: "N1",
		Enable: 1, TargetIp: "1.2.3.4", TargetPort: "80"})
	// 停用 host → 排除（Enable 列 default:1，零值 Create 会被 gorm 填默认，故先建后显式置 0）
	_ = q.GostClientHost.Create(&model.GostClientHost{Base: model.Base{Code: "h2"}, ClientCode: "c1", NodeCode: "N1",
		Enable: 1, TargetIp: "1.2.3.4", TargetPort: "81"})
	_, _ = q.GostClientHost.Where(q.GostClientHost.Code.Eq("h2")).UpdateSimple(q.GostClientHost.Enable.Value(0))
	// 封禁 forward → 排除
	_ = q.GostClientForward.Create(&model.GostClientForward{Base: model.Base{Code: "f1"}, ClientCode: "c1", NodeCode: "N1",
		Enable: 1, Status: model.STATUS_BANNED})
	// 启用自定义配置 → 纳入期望态（tag 仅含自身 updatedAt）
	_ = q.FrpClientCfg.Create(&model.FrpClientCfg{Base: model.Base{Code: "cfg1"}, ClientCode: "c1", Enable: 1})

	expected := engine.ClientExpectedState(q, "c1")

	if _, ok := expected["h1"]; !ok {
		t.Fatal("启用 host 应纳入期望态")
	}
	if _, ok := expected["h2"]; ok {
		t.Fatal("停用 host 不应纳入期望态")
	}
	if _, ok := expected["f1"]; ok {
		t.Fatal("封禁 forward 不应纳入期望态")
	}
	if _, ok := expected["cfg1"]; !ok {
		t.Fatal("启用自定义配置应纳入期望态")
	}

	// tag 与推送路径公式一致（C3：UnixNano 单调分量）：host.UpdatedAt#node.UpdatedAt
	h, _ := q.GostClientHost.Preload(q.GostClientHost.Node).Where(q.GostClientHost.Code.Eq("h1")).First()
	wantTag := strconv.FormatInt(h.UpdatedAt.UnixNano(), 10) + "#" + strconv.FormatInt(h.Node.UpdatedAt.UnixNano(), 10)
	if expected["h1"].Tag != wantTag {
		t.Fatalf("host 期望 tag 不符: got %q want %q", expected["h1"].Tag, wantTag)
	}
	if expected["h1"].Kind != "host" {
		t.Fatalf("host Kind 不符: %q", expected["h1"].Kind)
	}
	cfg, _ := q.FrpClientCfg.Where(q.FrpClientCfg.Code.Eq("cfg1")).First()
	if expected["cfg1"].Tag != strconv.FormatInt(cfg.UpdatedAt.UnixNano(), 10) {
		t.Fatalf("cfg 期望 tag 不符: got %q", expected["cfg1"].Tag)
	}
}
