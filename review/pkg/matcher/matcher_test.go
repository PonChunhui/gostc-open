package matcher

import (
	"reflect"
	"testing"
)

func TestMatchCaseInsensitive(t *testing.T) {
	m := New([]string{"Secret"})
	got := m.Match("this is SECRET data")
	if !reflect.DeepEqual(got, []string{"Secret"}) {
		t.Fatalf("期望命中配置原样关键词 [Secret]，got %v", got)
	}
}

func TestMatchSubstring(t *testing.T) {
	m := New([]string{"abc"})
	if got := m.Match("xxabcxx"); !reflect.DeepEqual(got, []string{"abc"}) {
		t.Fatalf("子串匹配失败，got %v", got)
	}
	if got := m.Match("ab c"); got != nil {
		t.Fatalf("非连续不应命中，got %v", got)
	}
}

func TestMatchMultiWords(t *testing.T) {
	m := New([]string{"foo", "bar"})
	got := m.Match("FOO and Bar both")
	if !reflect.DeepEqual(got, []string{"foo", "bar"}) {
		t.Fatalf("多词命中失败，got %v", got)
	}
}

func TestMatchNoHit(t *testing.T) {
	m := New([]string{"foo"})
	if got := m.Match("nothing here"); got != nil {
		t.Fatalf("不应命中，got %v", got)
	}
}

func TestMatchEmpty(t *testing.T) {
	if got := New(nil).Match("anything"); got != nil {
		t.Fatalf("空词库不应命中，got %v", got)
	}
	if got := New([]string{"foo"}).Match(""); got != nil {
		t.Fatalf("空 snippet 不应命中，got %v", got)
	}
}

func TestMatchDedupeAndTrim(t *testing.T) {
	m := New([]string{"Foo", "foo", " FOO ", "", "  "})
	got := m.Match("a foo b")
	if !reflect.DeepEqual(got, []string{"Foo"}) {
		t.Fatalf("大小写去重失败（应仅命中一次、保留首个原样），got %v", got)
	}
}

func TestMatchUnicode(t *testing.T) {
	m := New([]string{"测试"})
	if got := m.Match("包含测试内容"); !reflect.DeepEqual(got, []string{"测试"}) {
		t.Fatalf("中文子串匹配失败，got %v", got)
	}
}
