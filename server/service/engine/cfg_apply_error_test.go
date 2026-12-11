package engine

import (
	"errors"
	"testing"
)

// TestIsCfgApplyError 配置隧道增强期2：应用层永久性失败分类（前缀识别）。
func TestIsCfgApplyError(t *testing.T) {
	cases := []struct {
		err  error
		want bool
	}{
		{nil, false},
		{errors.New("agent rejected push: apply_error: toml: line 3: bad value"), true},
		{errors.New("apply_error: unknown proxy type"), true},
		{errors.New("agent rejected push: connection reset"), false},
		{errors.New("timeout"), false},
	}
	for _, tc := range cases {
		if got := isCfgApplyError(tc.err); got != tc.want {
			t.Fatalf("isCfgApplyError(%v) = %v, want %v", tc.err, got, tc.want)
		}
	}
}