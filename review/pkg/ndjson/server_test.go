package ndjson

import (
	"encoding/json"
	"net"
	"strconv"
	"sync"
	"testing"
	"time"

	"go.uber.org/zap"
)

func newTestServer(t *testing.T) (*Server, <-chan Event) {
	t.Helper()
	events := make(chan Event, 64)
	s := New("127.0.0.1:0", zap.NewNop(), func(ev Event) { events <- ev })
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = s.Serve(ln) }()
	// 等待 Serve 记录监听器
	deadline := time.Now().Add(2 * time.Second)
	for s.Addr() == nil && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if s.Addr() == nil {
		t.Fatal("Serve 未就绪")
	}
	t.Cleanup(func() { _ = s.Close() })
	return s, events
}

func dial(t *testing.T, s *Server) net.Conn {
	t.Helper()
	c, err := net.Dial("tcp", s.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func waitEvent(t *testing.T, ch <-chan Event) Event {
	t.Helper()
	select {
	case ev := <-ch:
		return ev
	case <-time.After(3 * time.Second):
		t.Fatal("等待事件超时")
		return Event{}
	}
}

func TestEventFields(t *testing.T) {
	s, events := newTestServer(t)
	c := dial(t, s)
	line := `{"domain":"a.example.com","direction":"resp","method":"GET","path":"/x","statusCode":200,"snippet":"hello Secret","remoteAddr":"1.2.3.4:5678","gatewayId":"gw-1","ts":1730000000}` + "\n"
	if _, err := c.Write([]byte(line)); err != nil {
		t.Fatal(err)
	}
	ev := waitEvent(t, events)
	if ev.Domain != "a.example.com" || ev.Direction != "resp" || ev.Method != "GET" || ev.Path != "/x" ||
		ev.StatusCode != 200 || ev.Snippet != "hello Secret" || ev.RemoteAddr != "1.2.3.4:5678" ||
		ev.GatewayId != "gw-1" || ev.Ts != 1730000000 {
		t.Fatalf("§11.1 字段解析不符: %+v", ev)
	}
}

func TestBadLineSkippedConnectionStays(t *testing.T) {
	s, events := newTestServer(t)
	c := dial(t, s)
	// 坏行（非法 JSON）→ 跳过；空行 → 跳过；随后好行仍被处理（不断连）
	payload := "not-json\n\n{\"domain\":\"ok.example.com\",\"direction\":\"req\",\"ts\":1}\n"
	if _, err := c.Write([]byte(payload)); err != nil {
		t.Fatal(err)
	}
	ev := waitEvent(t, events)
	if ev.Domain != "ok.example.com" {
		t.Fatalf("坏行后好行应继续处理，got %+v", ev)
	}
	select {
	case extra := <-events:
		t.Fatalf("坏行不应产生事件，got %+v", extra)
	default:
	}
	// 连接仍可用：再发一行
	if _, err := c.Write([]byte("{\"domain\":\"second.example.com\",\"direction\":\"req\",\"ts\":2}\n")); err != nil {
		t.Fatalf("坏行后连接应仍在: %v", err)
	}
	ev2 := waitEvent(t, events)
	if ev2.Domain != "second.example.com" {
		t.Fatalf("第二行处理失败: %+v", ev2)
	}
}

func TestMultipleLinesOneWrite(t *testing.T) {
	s, events := newTestServer(t)
	c := dial(t, s)
	var buf []byte
	for i := 0; i < 3; i++ {
		b, _ := json.Marshal(Event{Domain: "d.example.com", Direction: "req", Ts: int64(i)})
		buf = append(buf, b...)
		buf = append(buf, '\n')
	}
	if _, err := c.Write(buf); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		ev := waitEvent(t, events)
		if ev.Ts != int64(i) {
			t.Fatalf("第 %d 行 ts 错误: %+v", i, ev)
		}
	}
}

func TestConcurrentConnections(t *testing.T) {
	s, events := newTestServer(t)
	const n = 4
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			c := dial(t, s)
			line := "{\"domain\":\"c.example.com\",\"direction\":\"req\",\"ts\":" + strconv.Itoa(i) + "}\n"
			_, _ = c.Write([]byte(line))
		}(i)
	}
	wg.Wait()
	for i := 0; i < n; i++ {
		waitEvent(t, events)
	}
}

func TestCloseStopsAccept(t *testing.T) {
	s, _ := newTestServer(t)
	addr := s.Addr().String()
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := net.DialTimeout("tcp", addr, 500*time.Millisecond); err == nil {
		t.Fatal("Close 后不应再接受连接")
	}
	// 幂等
	if err := s.Close(); err != nil {
		t.Fatalf("重复 Close 应幂等: %v", err)
	}
}
