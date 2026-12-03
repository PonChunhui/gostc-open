package review

import (
	"bufio"
	"encoding/json"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"proxy/configs"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
	"gopkg.in/yaml.v3"
)

func resetMirror(t *testing.T) {
	t.Helper()
	Close()
	SetLogger(nil)
	t.Cleanup(func() { Close(); SetLogger(nil) })
}

// testState 构造未启动发送 goroutine 的运行时，用于确定性测试入队/丢弃路径。
func testState(queueSize int) *mirrorState {
	s := &mirrorState{
		addr:      "127.0.0.1:0",
		queueSize: queueSize,
		queue:     make(chan Event, queueSize),
		stop:      make(chan struct{}),
		done:      make(chan struct{}),
		gatewayId: "gw-test",
	}
	s.sampleBytes.Store(4096)
	close(s.done) // 无发送 goroutine：预关闭 done，避免 cleanup Close 空等 shutdownWait
	return s
}

func TestReviewConfigDefaults(t *testing.T) {
	var c configs.ReviewConfig
	if c.SampleBytesOr() != 4096 || c.QueueSizeOr() != 4096 {
		t.Fatalf("zero config should default 4096/4096, got %d/%d", c.SampleBytesOr(), c.QueueSizeOr())
	}
	c = configs.ReviewConfig{SampleBytes: -1, QueueSize: 0}
	if c.SampleBytesOr() != 4096 || c.QueueSizeOr() != 4096 {
		t.Fatal("non-positive should fall back to 4096")
	}
	c = configs.ReviewConfig{SampleBytes: 64, QueueSize: 2}
	if c.SampleBytesOr() != 64 || c.QueueSizeOr() != 2 {
		t.Fatal("explicit positive values should be kept")
	}
}

func TestReviewConfigYAMLCompat(t *testing.T) {
	// 老配置无 review 段＝关闭，零影响
	var old configs.Config
	if err := yaml.Unmarshal([]byte("http-addr: \"0.0.0.0:80\"\nhttps-addr: \"0.0.0.0:443\"\n"), &old); err != nil {
		t.Fatal(err)
	}
	if old.Review.Enable || old.Review.Addr != "" || old.Review.SampleBytesOr() != 4096 || old.Review.QueueSizeOr() != 4096 {
		t.Fatalf("old config must keep review disabled with defaults: %+v", old.Review)
	}
	var c configs.Config
	if err := yaml.Unmarshal([]byte("review:\n  enable: true\n  addr: \"127.0.0.1:9530\"\n  sample-bytes: 64\n  queue-size: 2\n"), &c); err != nil {
		t.Fatal(err)
	}
	if !c.Review.Enable || c.Review.Addr != "127.0.0.1:9530" || c.Review.SampleBytesOr() != 64 || c.Review.QueueSizeOr() != 2 {
		t.Fatalf("review section not parsed: %+v", c.Review)
	}
}

func TestDisabledNoMirror(t *testing.T) {
	resetMirror(t)
	Init(configs.ReviewConfig{})
	if Enabled() || SampleBytes() != 0 || current.Load() != nil {
		t.Fatal("empty config must not start mirror")
	}
	Enqueue(Event{Domain: "x"}) // 关闭态 no-op，不得 panic/阻塞
	Init(configs.ReviewConfig{Enable: true})
	if Enabled() {
		t.Fatal("enable=true but addr empty must not start mirror")
	}
}

func TestQueueFullDropCount(t *testing.T) {
	resetMirror(t)
	s := testState(2)
	current.Store(s)

	done := make(chan struct{})
	go func() {
		for i := 0; i < 10; i++ {
			Enqueue(Event{Domain: "d.example.com", Direction: "req"})
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Enqueue blocked on full queue (must be non-blocking)")
	}
	if got := s.dropped.Load(); got != 8 {
		t.Fatalf("dropped=%d want 8 (10 enqueued, cap 2, no consumer)", got)
	}
	if len(s.queue) != 2 {
		t.Fatalf("queue len=%d want 2", len(s.queue))
	}
	ev := <-s.queue
	if ev.GatewayId != "gw-test" || ev.Ts == 0 {
		t.Fatalf("Enqueue should fill GatewayId/Ts: %+v", ev)
	}
}

func TestDropWarnRateLimited(t *testing.T) {
	resetMirror(t)
	core, logs := observer.New(zapcore.WarnLevel)
	SetLogger(zap.New(core))
	s := testState(1)
	current.Store(s)

	for i := 0; i < 5; i++ {
		Enqueue(Event{Direction: "req"})
	}
	if s.dropped.Load() != 4 {
		t.Fatalf("dropped=%d want 4", s.dropped.Load())
	}
	if logs.Len() != 1 {
		t.Fatalf("drop warn should be rate-limited to 1, got %d", logs.Len())
	}
	entry := logs.All()[0]
	if entry.Message != "review mirror queue full, event dropped" {
		t.Fatalf("unexpected warn message: %s", entry.Message)
	}
	// 限频 warn 在窗口内首次丢弃时立即发出，携带当时的累计计数
	found := false
	for _, f := range entry.Context {
		if f.Key == "droppedTotal" && f.Integer == 1 {
			found = true
		}
	}
	if !found {
		t.Fatalf("warn should carry droppedTotal=1 (first drop): %+v", entry.Context)
	}
	// 超过限频间隔后再次丢弃 → 再 warn 一次，携带最新累计计数
	s.lastWarn.Store(time.Now().Unix() - dropWarnInterval - 1)
	Enqueue(Event{Direction: "req"})
	if logs.Len() != 2 {
		t.Fatalf("warn should fire again after interval, got %d", logs.Len())
	}
	found = false
	for _, f := range logs.All()[1].Context {
		if f.Key == "droppedTotal" && f.Integer == 5 {
			found = true
		}
	}
	if !found {
		t.Fatalf("second warn should carry droppedTotal=5: %+v", logs.All()[1].Context)
	}
}

func TestNDJSONContract(t *testing.T) {
	resetMirror(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	type result struct {
		lines []string
		err   error
	}
	ch := make(chan result, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			ch <- result{err: err}
			return
		}
		defer conn.Close()
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		var lines []string
		sc := bufio.NewScanner(conn)
		for len(lines) < 3 && sc.Scan() {
			lines = append(lines, sc.Text())
		}
		ch <- result{lines: lines, err: sc.Err()}
	}()

	Init(configs.ReviewConfig{Enable: true, Addr: ln.Addr().String(), SampleBytes: 4096, QueueSize: 64})
	Enqueue(Event{Domain: "a.example.com", Direction: "req", Method: "GET", Path: "/x", StatusCode: 0, Snippet: "前缀文本", RemoteAddr: "1.2.3.4:5678"})
	Enqueue(Event{Domain: "a.example.com", Direction: "resp", Method: "GET", Path: "/x", StatusCode: 200, Snippet: "world", RemoteAddr: "1.2.3.4:5678"})
	Enqueue(Event{Domain: "b.example.com", Direction: "req", Method: "POST", Path: "/y", Snippet: "!", RemoteAddr: "5.6.7.8:9"})

	select {
	case res := <-ch:
		if res.err != nil {
			t.Fatal(res.err)
		}
		if len(res.lines) != 3 {
			t.Fatalf("want 3 NDJSON lines, got %d", len(res.lines))
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(res.lines[0]), &m); err != nil {
			t.Fatalf("line not valid JSON: %v (%s)", err, res.lines[0])
		}
		// §11.1 冻结字段名，恰好 9 个
		keys := []string{"domain", "direction", "method", "path", "statusCode", "snippet", "remoteAddr", "gatewayId", "ts"}
		if len(m) != len(keys) {
			t.Fatalf("event should have exactly %d fields, got %d: %v", len(keys), len(m), m)
		}
		for _, k := range keys {
			if _, ok := m[k]; !ok {
				t.Fatalf("missing frozen field %q", k)
			}
		}
		if m["domain"] != "a.example.com" || m["direction"] != "req" || m["method"] != "GET" || m["path"] != "/x" ||
			m["statusCode"].(float64) != 0 || m["snippet"] != "前缀文本" || m["remoteAddr"] != "1.2.3.4:5678" {
			t.Fatalf("req event values wrong: %v", m)
		}
		wantHost, err := os.Hostname()
		if err != nil || wantHost == "" {
			wantHost = "proxy"
		}
		if m["gatewayId"] != wantHost {
			t.Fatalf("gatewayId=%v want hostname %q", m["gatewayId"], wantHost)
		}
		ts := int64(m["ts"].(float64))
		if d := time.Now().Unix() - ts; d < -5 || d > 5 {
			t.Fatalf("ts=%d not Unix seconds near now", ts)
		}
		var resp map[string]any
		_ = json.Unmarshal([]byte(res.lines[1]), &resp)
		if resp["direction"] != "resp" || resp["statusCode"].(float64) != 200 {
			t.Fatalf("resp event wrong: %v", resp)
		}
	case <-time.After(6 * time.Second):
		t.Fatal("timeout waiting NDJSON events")
	}
}

func TestSnippetInvalidUTF8Replaced(t *testing.T) {
	// §11.1：非法 UTF-8 字节按 encoding/json 规则替换
	b, err := json.Marshal(Event{Snippet: string([]byte{0xff, 0xfe, 'a'})})
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if m["snippet"] != "\ufffd\ufffda" {
		t.Fatalf("invalid UTF-8 should be replaced, got %q", m["snippet"])
	}
}

func TestReconnectAfterDisconnect(t *testing.T) {
	resetMirror(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	tcpLn := ln.(*net.TCPListener)

	accept := func(timeout time.Duration) net.Conn {
		t.Helper()
		_ = tcpLn.SetDeadline(time.Now().Add(timeout))
		conn, err := ln.Accept()
		if err != nil {
			t.Fatalf("accept: %v", err)
		}
		return conn
	}

	Init(configs.ReviewConfig{Enable: true, Addr: ln.Addr().String(), QueueSize: 256})

	conn1 := accept(3 * time.Second)
	Enqueue(Event{Domain: "first.example.com", Direction: "req"})
	_ = conn1.SetReadDeadline(time.Now().Add(3 * time.Second))
	line, err := bufio.NewReader(conn1).ReadString('\n')
	if err != nil || !strings.Contains(line, `"domain":"first.example.com"`) {
		t.Fatalf("first event not received: %q err=%v", line, err)
	}
	// 模拟审查器断线：关闭连接，等 RST 到达后发送方写失败 → 1s 退避重连
	conn1.Close()
	time.Sleep(100 * time.Millisecond)
	for i := 0; i < 20; i++ {
		Enqueue(Event{Domain: "burst.example.com", Direction: "req"})
	}
	conn2 := accept(6 * time.Second)
	defer conn2.Close()
	// 重连建立后入队 marker，必须送达（跳过 burst 残量）
	Enqueue(Event{Domain: "marker.example.com", Direction: "req"})
	reader := bufio.NewReader(conn2)
	deadline := time.Now().Add(5 * time.Second)
	for {
		remain := time.Until(deadline)
		if remain <= 0 {
			t.Fatal("marker event not received after reconnect")
		}
		_ = conn2.SetReadDeadline(time.Now().Add(remain))
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("read after reconnect: %v", err)
		}
		if strings.Contains(line, `"domain":"marker.example.com"`) {
			break
		}
	}
}

func TestUpdateHotSwapAndClose(t *testing.T) {
	resetMirror(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	addr := ln.Addr().String()

	Init(configs.ReviewConfig{Enable: true, Addr: addr, SampleBytes: 100, QueueSize: 8})
	if !Enabled() || SampleBytes() != 100 {
		t.Fatalf("init failed: enabled=%v sample=%d", Enabled(), SampleBytes())
	}
	s1 := current.Load()

	// 仅 sample-bytes 变化 → 原地生效，不重建
	Update(configs.ReviewConfig{Enable: true, Addr: addr, SampleBytes: 200, QueueSize: 8})
	if SampleBytes() != 200 || current.Load() != s1 {
		t.Fatal("sample-bytes-only update should apply in place without restart")
	}

	// 关闭 → goroutine 退出
	Update(configs.ReviewConfig{Enable: false, Addr: addr})
	if Enabled() {
		t.Fatal("update to disabled should stop mirror")
	}
	select {
	case <-s1.done:
	case <-time.After(3 * time.Second):
		t.Fatal("sender goroutine did not exit on disable")
	}

	// 再启用 → 新运行时
	Update(configs.ReviewConfig{Enable: true, Addr: addr, QueueSize: 8})
	if !Enabled() {
		t.Fatal("re-enable failed")
	}
	s2 := current.Load()
	Close()
	if Enabled() || current.Load() != nil {
		t.Fatal("Close should disable mirror")
	}
	select {
	case <-s2.done:
	case <-time.After(3 * time.Second):
		t.Fatal("sender goroutine did not exit on Close")
	}
	Close()             // 幂等
	Enqueue(Event{})    // 关闭态 no-op
}
