package configs

import (
	"strings"
	"testing"
)

func valid() Config {
	return Config{Server: "https://panel.example.com", Code: "code-1", Listen: DefaultListen, Interval: DefaultInterval}
}

func TestValidateOK(t *testing.T) {
	c := valid()
	if err := c.Validate(); err != nil {
		t.Fatalf("合法配置不应报错: %v", err)
	}
}

func TestValidateDefaults(t *testing.T) {
	c := Config{Server: "http://127.0.0.1:8888", Code: "c", Interval: 30}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if c.Listen != DefaultListen {
		t.Fatalf("listen 默认值错误: %q", c.Listen)
	}
}

func TestValidateServerRequired(t *testing.T) {
	c := valid()
	c.Server = ""
	err := c.Validate()
	if err == nil || !strings.Contains(err.Error(), "-s") {
		t.Fatalf("缺 -s 应明确报错，got %v", err)
	}
}

func TestValidateServerInvalid(t *testing.T) {
	for _, s := range []string{"panel.example.com", "ftp://panel.example.com", "https://", "://x"} {
		c := valid()
		c.Server = s
		if err := c.Validate(); err == nil {
			t.Fatalf("非法 -s %q 应报错", s)
		}
	}
}

func TestValidateServerTrailingSlash(t *testing.T) {
	c := valid()
	c.Server = "https://panel.example.com///"
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if c.Server != "https://panel.example.com" {
		t.Fatalf("应去尾斜杠，got %q", c.Server)
	}
}

func TestValidateCodeRequired(t *testing.T) {
	c := valid()
	c.Code = "   "
	err := c.Validate()
	if err == nil || !strings.Contains(err.Error(), "-code") {
		t.Fatalf("缺 -code 应明确报错，got %v", err)
	}
}

func TestValidateCodeWhitespace(t *testing.T) {
	c := valid()
	c.Code = "bad code"
	if err := c.Validate(); err == nil {
		t.Fatal("含空白的 -code 应报错")
	}
}

func TestValidateListen(t *testing.T) {
	for _, l := range []string{"127.0.0.1", "127.0.0.1:0", "127.0.0.1:70000", "127.0.0.1:abc", ":9530:1"} {
		c := valid()
		c.Listen = l
		if err := c.Validate(); err == nil {
			t.Fatalf("非法 -listen %q 应报错", l)
		}
	}
	c := valid()
	c.Listen = "0.0.0.0:9530"
	if err := c.Validate(); err != nil {
		t.Fatalf("合法 -listen 不应报错: %v", err)
	}
}

func TestValidateInterval(t *testing.T) {
	for _, n := range []int{0, -1} {
		c := valid()
		c.Interval = n
		if err := c.Validate(); err == nil {
			t.Fatalf("非法 -interval %d 应报错", n)
		}
	}
}

func TestIntervalDuration(t *testing.T) {
	c := Config{Interval: 30}
	if c.IntervalDuration().Seconds() != 30 {
		t.Fatalf("IntervalDuration 错误: %v", c.IntervalDuration())
	}
}
