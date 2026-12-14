package pluginproxy

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"testing"
)

func mustRaw(t *testing.T, s string) json.RawMessage {
	t.Helper()
	if !json.Valid([]byte(s)) {
		t.Fatalf("invalid json fixture: %s", s)
	}
	return json.RawMessage(s)
}

func TestParseResponseShapes(t *testing.T) {
	cases := []struct {
		name     string
		body     string
		wantErr  bool
		reject   bool
		unchange bool
		reason   string
	}{
		{name: "success", body: `{"reject":false,"unchange":true}`, unchange: true},
		{name: "change-without-reject", body: `{"unchange":false,"content":{"proxy_name":"t1_tcp"}}`},
		{name: "reject", body: `{"reject":true,"reject_reason":"expired"}`, reject: true, reason: "expired"},
		{name: "empty", body: `{}`, wantErr: true},
		{name: "not-json", body: `oops`, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseResponse([]byte(tc.body))
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.Reject != tc.reject || got.Unchange != tc.unchange {
				t.Fatalf("got reject=%v unchange=%v, want %v/%v", got.Reject, got.Unchange, tc.reject, tc.unchange)
			}
			if got.RejectReason != tc.reason {
				t.Fatalf("reason = %q, want %q", got.RejectReason, tc.reason)
			}
		})
	}
}

func TestTopLevelDiffExcludesSensitiveAndUnchanged(t *testing.T) {
	req := mustRaw(t, `{
		"user":{"metas":{"user":"u","password":"p"},"run_id":"r1"},
		"metas":{"user":"u","password":"p","maxConn":"10"},
		"proxy_name":"t1_tcp","proxy_type":"tcp","remote_port":7001,"bandwidth_limit":""
	}`)
	resp := mustRaw(t, `{
		"user":{"metas":{"user":"u","password":"p"},"run_id":"r1"},
		"metas":{"user":"u","password":"p","maxConn":"10"},
		"proxy_name":"t1_tcp","proxy_type":"tcp","remote_port":7001,"bandwidth_limit":"100KB"
	}`)

	diff, err := topLevelDiff(req, resp)
	if err != nil {
		t.Fatal(err)
	}
	if len(diff) != 1 {
		t.Fatalf("diff = %v, want only bandwidth_limit", diff)
	}
	if string(diff["bandwidth_limit"]) != `"100KB"` {
		t.Fatalf("bandwidth_limit = %s", diff["bandwidth_limit"])
	}
	for _, key := range []string{"metas", "user", "password", "run_id"} {
		if _, ok := diff[key]; ok {
			t.Fatalf("sensitive key %q must not be cached", key)
		}
	}
	if b, _ := json.Marshal(diff); bytes.Contains(b, []byte("password")) {
		t.Fatalf("cached diff must not contain credentials: %s", b)
	}
}

func TestTopLevelDiffEmptyWhenUnchanged(t *testing.T) {
	content := mustRaw(t, `{"proxy_name":"t1_tcp","bandwidth_limit":""}`)
	diff, err := topLevelDiff(content, content)
	if err != nil {
		t.Fatal(err)
	}
	if len(diff) != 0 {
		t.Fatalf("diff = %v, want empty", diff)
	}
}

func TestMergeContentPreservesCurrentRequest(t *testing.T) {
	req := mustRaw(t, `{"proxy_name":"t1_tcp","remote_port":7002,"bandwidth_limit":"","metas":{"user":"u","password":"p"}}`)
	merged, err := mergeContent(req, map[string]json.RawMessage{"bandwidth_limit": json.RawMessage(`"100KB"`)})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(merged, &got); err != nil {
		t.Fatal(err)
	}
	if got["remote_port"].(float64) != 7002 {
		t.Fatalf("remote_port = %v, want 7002 (new config preserved)", got["remote_port"])
	}
	if got["bandwidth_limit"] != "100KB" {
		t.Fatalf("bandwidth_limit = %v, want 100KB", got["bandwidth_limit"])
	}
}

func TestParseRequestIdentityPerOp(t *testing.T) {
	login := parseRequestIdentity(opLogin, mustRaw(t, `{"metas":{"user":"u","password":"p"}}`))
	want, _ := hashIdentity("u", "p")
	if !login.ok || login.id != want {
		t.Fatal("login identity should come from content.metas")
	}

	newProxy := parseRequestIdentity(opNewProxy, mustRaw(t, `{
		"metas":{"user":"u","password":"p"},
		"user":{"metas":{"user":"u","password":"p"},"run_id":"r1"},
		"proxy_name":"t1_tcp"
	}`))
	if !newProxy.ok || newProxy.id != want || newProxy.proxy != "t1_tcp" {
		t.Fatal("newproxy identity should come from proxy metas")
	}
	if !newProxy.userIDOK || newProxy.userID != want {
		t.Fatal("newproxy user identity should be captured for alias")
	}

	// SSH 网关：空 metas，用 run_id。
	ssh := parseRequestIdentity(opNewWorkConn, mustRaw(t, `{"user":{"metas":{},"run_id":"r9"}}`))
	wantRun, _ := hashRunID("r9")
	if !ssh.ok || ssh.id != wantRun {
		t.Fatal("empty metas should fall back to run_id")
	}

	if empty := parseRequestIdentity(opNewUserConn, mustRaw(t, `{}`)); empty.ok {
		t.Fatal("empty identity must be rejected")
	}
}

func TestShouldInvalidate(t *testing.T) {
	if shouldInvalidate(opNewUserConn, "reject connection") {
		t.Fatal("IP admission rejection must not invalidate tunnel cache")
	}
	for _, reason := range []string{"unauthorized", "expired", "banned", "insufficient tunnel traffic", "unknown"} {
		if !shouldInvalidate(opNewUserConn, reason) {
			t.Fatalf("reason %q should invalidate", reason)
		}
	}
	if !shouldInvalidate(opLogin, "reject connection") {
		t.Fatal("only NewUserConn has the per-connection reject semantics")
	}
}

func TestIdentityHashDoesNotExposePassword(t *testing.T) {
	id, ok := hashIdentity("user-a", "super-secret")
	if !ok {
		t.Fatal("identity should be valid")
	}
	if id == [sha256.Size]byte{} {
		t.Fatal("identity must not be zero")
	}
	// 键只含哈希，不含明文；这里做一次显式断言，防止未来误改成拼接字符串。
	if got := string(id[:]); got == "user-asuper-secret" {
		t.Fatal("identity must be hashed")
	}
}
