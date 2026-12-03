package websocket

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
)

func wsUpgradeServer(tls bool) *httptest.Server {
	up := websocket.Upgrader{}
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, err := up.Upgrade(w, r, nil); err == nil {
			_ = c.Close()
		}
	})
	if tls {
		return httptest.NewTLSServer(h)
	}
	return httptest.NewServer(h)
}

// TestDialDoesNotMutateGlobalDialer A5：Dial 不得修改全局 DefaultDialer（消除并发竞态）。
func TestDialDoesNotMutateGlobalDialer(t *testing.T) {
	before := websocket.DefaultDialer.TLSClientConfig
	srv := wsUpgradeServer(false)
	defer srv.Close()
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	conn, err := Dial(wsURL, http.Header{})
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	_ = conn.Close()
	if websocket.DefaultDialer.TLSClientConfig != before {
		t.Fatal("Dial 不应修改全局 DefaultDialer.TLSClientConfig")
	}
}

// TestDialTLSVerify A5：自签证书默认校验失败，开启跳过开关后恢复。
func TestDialTLSVerify(t *testing.T) {
	srv := wsUpgradeServer(true)
	defer srv.Close()
	wssURL := "wss" + strings.TrimPrefix(srv.URL, "https")

	old := InsecureSkipVerify
	defer func() { InsecureSkipVerify = old }()

	InsecureSkipVerify = false
	if _, err := Dial(wssURL, http.Header{}); err == nil {
		t.Fatal("自签证书 + 默认校验开启应连接失败")
	}

	InsecureSkipVerify = true
	conn, err := Dial(wssURL, http.Header{})
	if err != nil {
		t.Fatalf("开启跳过校验后应连接成功: %v", err)
	}
	_ = conn.Close()
}