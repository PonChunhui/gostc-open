package engine

import "testing"

// C1 回归：应用层应答非 success 必须转换为错误，参与重试/入队/告警。
// 旧实现仅记日志并返回 nil，utils.Retry 遇 nil 即停，应用层失败一次都不重试。
func TestRelayErr(t *testing.T) {
	if err := relayErr("success"); err != nil {
		t.Fatalf("success 不应视为失败: %v", err)
	}
	for _, relay := range []string{"", "fail", "客户端连接已断开"} {
		if err := relayErr(relay); err == nil {
			t.Fatalf("relay %q 必须视为推送失败", relay)
		}
	}
}
