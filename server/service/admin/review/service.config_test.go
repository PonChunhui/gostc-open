package service

import (
	"strings"
	"testing"
)

func TestNormalizeKeywords(t *testing.T) {
	got, err := normalizeKeywords(" 赌博 \n赌博\r\n色情\n\n 诈骗 ")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(got) != 3 || got[0] != "赌博" || got[1] != "色情" || got[2] != "诈骗" {
		t.Fatalf("unexpected keywords: %v", got)
	}
}

func TestNormalizeKeywordsEmpty(t *testing.T) {
	if _, err := normalizeKeywords(" \n\r\n "); err == nil {
		t.Fatal("expected error for empty keywords")
	}
}

func TestNormalizeKeywordsTooLong(t *testing.T) {
	if _, err := normalizeKeywords(strings.Repeat("长", 101)); err == nil {
		t.Fatal("expected error for >100 rune keyword")
	}
}

func TestNormalizeKeywordsTooMany(t *testing.T) {
	// 构造 1001 个互不相同的词
	lines := make([]string, 0, 1001)
	for i := 0; i < 1001; i++ {
		lines = append(lines, strings.Repeat("k", i%50+1)+strings.Repeat("z", i/50+1))
	}
	if _, err := normalizeKeywords(strings.Join(lines, "\n")); err == nil {
		t.Fatal("expected error for >1000 keywords")
	}
}

func TestValidAction(t *testing.T) {
	if !validAction(1) || !validAction(2) || validAction(0) || validAction(3) {
		t.Fatal("action validation wrong")
	}
}
