package service

import (
	"testing"

	"server/model"
	"server/repository/query"
)

func indexPoolOf(t *testing.T, db *query.Query, code string) (int, int) {
	t.Helper()
	n, err := db.GostNode.Where(db.GostNode.Code.Eq(code)).First()
	if err != nil {
		t.Fatal(err)
	}
	return n.IndexValue, n.MaxPoolCount
}

// 回归：IndexValue(default:1000)/MaxPoolCount(default:5) 带非零默认值，
// GORM Create 省略零值；0 为合法输入（排序置顶/连接池0），须真正落库。
func TestCreateNodeIndexAndPoolZeroPersists(t *testing.T) {
	db := setupPolicyDB(t)
	err := Service.Create(CreateReq{
		Name: "n", Address: "127.0.0.1:7000", Protocol: "tcp",
		Web: 1, Tunnel: 1, Forward: 1, Proxy: 1, P2P: 1,
		ForwardPorts: "9000-9100", IndexValue: 0, MaxPoolCount: 0,
	})
	if err != nil {
		t.Fatal(err)
	}
	n, err := db.GostNode.Where(db.GostNode.Name.Eq("n")).First()
	if err != nil {
		t.Fatal(err)
	}
	if iv, mp := indexPoolOf(t, db, n.Code); iv != 0 || mp != 0 {
		t.Fatalf("create index/pool 0: want 0/0, got %d/%d", iv, mp)
	}
}

func TestUpdateNodeIndexAndPoolZeroPersists(t *testing.T) {
	db := setupPolicyDB(t)
	node := &model.GostNode{Base: model.Base{Code: "n1"}, Name: "n", Address: "127.0.0.1:7000", Protocol: "tcp", ForwardPorts: "9000-9100"}
	if err := db.GostNode.Create(node); err != nil {
		t.Fatal(err)
	}
	if _, err := db.GostNode.Where(db.GostNode.Code.Eq("n1")).UpdateSimple(
		db.GostNode.IndexValue.Value(1000), db.GostNode.MaxPoolCount.Value(5),
	); err != nil {
		t.Fatal(err)
	}

	req := UpdateReq{Code: "n1", Name: "n", Address: "127.0.0.1:7000", Protocol: "tcp", Web: 1, Tunnel: 1, Forward: 1, Proxy: 1, P2P: 1, ForwardPorts: "9000-9100", IndexValue: 0, MaxPoolCount: 0}
	if err := Service.Update(req); err != nil {
		t.Fatal(err)
	}
	if iv, mp := indexPoolOf(t, db, "n1"); iv != 0 || mp != 0 {
		t.Fatalf("update index/pool 0: want 0/0, got %d/%d", iv, mp)
	}
}
