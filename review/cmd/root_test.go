package cmd

import (
	"reflect"
	"strings"
	"testing"
)

func TestNormalizeArgs(t *testing.T) {
	cases := []struct {
		name string
		in   []string
		want []string
	}{
		{"单横线长参数", []string{"-s", "https://p", "-code", "c1", "-listen", "0.0.0.0:9530", "-interval", "10"},
			[]string{"-s", "https://p", "--code", "c1", "--listen", "0.0.0.0:9530", "--interval", "10"}},
		{"等号形式", []string{"-code=c1", "-interval=10"}, []string{"--code=c1", "--interval=10"}},
		{"双横线不动", []string{"--code", "c1"}, []string{"--code", "c1"}},
		{"短选项不动", []string{"-s", "https://p"}, []string{"-s", "https://p"}},
		{"未知单横线不动", []string{"-x", "-help"}, []string{"-x", "-help"}},
		{"空参数", nil, []string{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := normalizeArgs(c.in)
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %v want %v", got, c.want)
			}
		})
	}
}

// executeArgs 用给定参数执行 RootCmd（不真正启动 bootstrap：缺参/非法参在 Validate 阶段即返回）。
func executeArgs(t *testing.T, args ...string) error {
	t.Helper()
	// 重置 flag 值，避免用例间串扰
	flagServer, flagCode, flagListen, flagInterval = "", "", "127.0.0.1:9530", 30
	RootCmd.SetArgs(normalizeArgs(args))
	return RootCmd.Execute()
}

func TestMissingServerFails(t *testing.T) {
	err := executeArgs(t, "-code", "c1")
	if err == nil || !strings.Contains(err.Error(), "-s") {
		t.Fatalf("缺 -s 应报错退出，got %v", err)
	}
}

func TestMissingCodeFails(t *testing.T) {
	err := executeArgs(t, "-s", "https://panel.example.com")
	if err == nil || !strings.Contains(err.Error(), "-code") {
		t.Fatalf("缺 -code 应报错退出，got %v", err)
	}
}

func TestInvalidServerFails(t *testing.T) {
	err := executeArgs(t, "-s", "not-a-url", "-code", "c1")
	if err == nil || !strings.Contains(err.Error(), "-s") {
		t.Fatalf("非法 -s 应报错退出，got %v", err)
	}
}

func TestInvalidIntervalFails(t *testing.T) {
	err := executeArgs(t, "-s", "https://panel.example.com", "-code", "c1", "-interval", "0")
	if err == nil || !strings.Contains(err.Error(), "-interval") {
		t.Fatalf("非法 -interval 应报错退出，got %v", err)
	}
}

func TestSingleDashLongFlagsParsed(t *testing.T) {
	// 单横线 -code/-listen/-interval 经 normalizeArgs 后应被正确解析（以非法 listen 触发校验错误验证解析到位）
	err := executeArgs(t, "-s", "https://panel.example.com", "-code", "c1", "-listen", "bad-listen")
	if err == nil || !strings.Contains(err.Error(), "-listen") {
		t.Fatalf("-listen 应被解析并校验，got %v", err)
	}
}
