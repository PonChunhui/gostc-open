package service

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSanitizeSnippetControlChars(t *testing.T) {
	got := SanitizeSnippet("a\x00b\x01c\nd\te\x7ff", 512)
	if got != "abc\nd\tef" {
		t.Fatalf("unexpected: %q", got)
	}
}

func TestSanitizeSnippetTruncate(t *testing.T) {
	// 每个汉字 3 字节，512 不是 3 的倍数，必须回退到 UTF-8 边界。
	in := strings.Repeat("汉", 300)
	got := SanitizeSnippet(in, 512)
	if len(got) > 512 {
		t.Fatalf("too long: %d", len(got))
	}
	if !utf8.ValidString(got) {
		t.Fatal("invalid utf8 after truncation")
	}
	if len(got) != 510 { // 170 个汉字
		t.Fatalf("unexpected length: %d", len(got))
	}
}

func TestSanitizeSnippetShort(t *testing.T) {
	if got := SanitizeSnippet("hello", 512); got != "hello" {
		t.Fatalf("unexpected: %q", got)
	}
}

func TestNormalizeDomain(t *testing.T) {
	cases := map[string]string{
		"A.Example.com:8080": "a.example.com",
		" a.example.com ":    "a.example.com",
		"a.example.com.":     "a.example.com",
		"":                   "",
		"[::1]:443":          "::1",
	}
	for in, want := range cases {
		if got := NormalizeDomain(in); got != want {
			t.Fatalf("NormalizeDomain(%q)=%q want %q", in, got, want)
		}
	}
}

func TestScopeContains(t *testing.T) {
	if !scopeContains(nil, "n1") {
		t.Fatal("empty scope should contain all")
	}
	if !scopeContains([]string{"n1", "n2"}, "n2") {
		t.Fatal("n2 should be in scope")
	}
	if scopeContains([]string{"n1"}, "n3") {
		t.Fatal("n3 should be out of scope")
	}
}
