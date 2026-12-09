package service

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
	"server/global"
	"server/model"
	"server/pkg/jwt"
	"server/pkg/memory"
	"server/repository/query"
	"server/service/common/node_port"
)

func setupSshCommandDB(t *testing.T) *query.Query {
	t.Helper()
	dir := t.TempDir()
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "t.db")), &gorm.Config{NamingStrategy: schema.NamingStrategy{SingularTable: true}})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.GostNode{}, &model.GostClientForward{}, &model.GostAuth{}, &model.GostNodePort{}); err != nil {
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

// seedSshCommand 建一个开启 SSH 网关的节点 + u1 的启用隧道 + 授权信息，并整理端口池。
func seedSshCommand(t *testing.T, db *query.Query) {
	t.Helper()
	node := &model.GostNode{
		Base:         model.Base{Code: "n1"},
		Address:      "127.0.0.1:7000",
		ForwardPorts: "9000-9100",
		SshGateway:   1,
		SshPort:      2200,
	}
	if err := db.GostNode.Create(node); err != nil {
		t.Fatal(err)
	}
	forward := &model.GostClientForward{
		Base:       model.Base{Code: "f1"},
		UserCode:   "u1",
		NodeCode:   "n1",
		ClientCode: "c1",
		Enable:     1,
		TargetIp:   "127.0.0.1",
		TargetPort: "18090",
		Port:       "9000",
	}
	if err := db.GostClientForward.Create(forward); err != nil {
		t.Fatal(err)
	}
	if err := db.GostNodePort.Create(&model.GostNodePort{NodeCode: "n1", Port: "9000"}); err != nil {
		t.Fatal(err)
	}
	if err := db.GostAuth.Create(&model.GostAuth{
		Base:       model.Base{Code: "a1"},
		TunnelType: model.GOST_TUNNEL_TYPE_FORWARD,
		TunnelCode: "f1",
		User:       "tu",
		Password:   "tp",
	}); err != nil {
		t.Fatal(err)
	}
	node_port.Arrange(db, "n1")
}

func TestSshCommandSuccess(t *testing.T) {
	db := setupSshCommandDB(t)
	seedSshCommand(t, db)

	resp, err := (&service{}).SshCommand(jwt.Claims{Code: "u1"}, SshCommandReq{Code: "f1", Port: "9001"})
	if err != nil {
		t.Fatal(err)
	}
	want := "ssh -R :9001:127.0.0.1:18090 v0@127.0.0.1 -p 2200 tcp --remote_port 9001 --proxy_name f1_ssh --metadatas user=tu,password=tp --token n1"
	if resp.Command != want {
		t.Fatalf("command mismatch:\n got: %s\nwant: %s", resp.Command, want)
	}
	if resp.NodeAddress != "127.0.0.1" || resp.SshPort != 2200 || resp.RemotePort != "9001" || resp.ProxyName != "f1_ssh" {
		t.Fatalf("resp fields mismatch: %+v", resp)
	}
}

func TestSshCommandReplaceAddress(t *testing.T) {
	db := setupSshCommandDB(t)
	seedSshCommand(t, db)
	if _, err := db.GostNode.Where(db.GostNode.Code.Eq("n1")).UpdateSimple(db.GostNode.ReplaceAddress.Value("pub.example.com:7000")); err != nil {
		t.Fatal(err)
	}
	resp, err := (&service{}).SshCommand(jwt.Claims{Code: "u1"}, SshCommandReq{Code: "f1", Port: "9001"})
	if err != nil {
		t.Fatal(err)
	}
	if resp.NodeAddress != "pub.example.com" || !strings.Contains(resp.Command, "v0@pub.example.com") {
		t.Fatalf("replaceAddress should take precedence: %+v", resp)
	}
}

func TestSshCommandErrors(t *testing.T) {
	db := setupSshCommandDB(t)
	seedSshCommand(t, db)
	svc := &service{}

	cases := []struct {
		name    string
		claims  jwt.Claims
		req     SshCommandReq
		mutate  func()
		wantErr string
	}{
		{name: "非归属", claims: jwt.Claims{Code: "u2"}, req: SshCommandReq{Code: "f1", Port: "9001"}, wantErr: "隧道不存在"},
		{name: "隧道不存在", claims: jwt.Claims{Code: "u1"}, req: SshCommandReq{Code: "nope", Port: "9001"}, wantErr: "隧道不存在"},
		{name: "停用", claims: jwt.Claims{Code: "u1"}, req: SshCommandReq{Code: "f1", Port: "9001"}, mutate: func() {
			_, _ = db.GostClientForward.Where(db.GostClientForward.Code.Eq("f1")).UpdateSimple(db.GostClientForward.Enable.Value(2))
		}, wantErr: "隧道已停用"},
		{name: "节点未开启SSH", claims: jwt.Claims{Code: "u1"}, req: SshCommandReq{Code: "f1", Port: "9001"}, mutate: func() {
			// gen query 未含新列，直接改模型后 Save
			n, _ := db.GostNode.Where(db.GostNode.Code.Eq("n1")).First()
			n.SshGateway = 0
			_ = db.GostNode.Save(n)
		}, wantErr: "该节点未开启SSH隧道"},
		{name: "端口格式错误", claims: jwt.Claims{Code: "u1"}, req: SshCommandReq{Code: "f1", Port: "abc"}, wantErr: "远程端口格式错误"},
		{name: "端口被隧道占用", claims: jwt.Claims{Code: "u1"}, req: SshCommandReq{Code: "f1", Port: "9000"}, wantErr: "端口已被占用或不在节点可用端口范围"},
		{name: "端口超出范围", claims: jwt.Claims{Code: "u1"}, req: SshCommandReq{Code: "f1", Port: "9999"}, wantErr: "端口已被占用或不在节点可用端口范围"},
		{name: "授权缺失", claims: jwt.Claims{Code: "u1"}, req: SshCommandReq{Code: "f1", Port: "9001"}, mutate: func() {
			_, _ = db.GostAuth.Where(db.GostAuth.TunnelCode.Eq("f1")).Delete()
		}, wantErr: "隧道授权信息缺失"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// 每个用例重置数据，避免相互污染
			db = setupSshCommandDB(t)
			seedSshCommand(t, db)
			if tc.mutate != nil {
				tc.mutate()
			}
			_, err := svc.SshCommand(tc.claims, tc.req)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("want error containing %q, got %v", tc.wantErr, err)
			}
		})
	}
}
