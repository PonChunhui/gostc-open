// Package matcher 关键词匹配器。
// 一期实现：关键词小写化一次＋snippet 小写化一次＋strings.Contains 循环（≤1000 词×4KB）。
// Matcher 接口预留后续替换 Aho-Corasick 等高效实现（PRD R3）。
package matcher

import "strings"

// Matcher 对文本做大小写不敏感关键词匹配，返回命中的关键词（配置原样，供上报/封禁原因展示）。
// 实现须保证并发安全（构建后只读）。
type Matcher interface {
	Match(snippet string) []string
}

type word struct {
	orig  string // 配置原样，上报用
	lower string // 小写化，匹配用
}

type substringMatcher struct {
	words []word
}

// New 构建子串匹配器：去空、按小写形式去重、小写化一次。
// keywords 为空时返回不命中任何内容的匹配器。
func New(keywords []string) Matcher {
	m := &substringMatcher{}
	seen := make(map[string]bool, len(keywords))
	for _, kw := range keywords {
		kw = strings.TrimSpace(kw)
		if kw == "" {
			continue
		}
		lower := strings.ToLower(kw)
		if seen[lower] {
			continue
		}
		seen[lower] = true
		m.words = append(m.words, word{orig: kw, lower: lower})
	}
	return m
}

// Match 逐词子串匹配；snippet 仅小写化一次。
func (m *substringMatcher) Match(snippet string) []string {
	if len(m.words) == 0 || snippet == "" {
		return nil
	}
	lower := strings.ToLower(snippet)
	var hits []string
	for _, w := range m.words {
		if strings.Contains(lower, w.lower) {
			hits = append(hits, w.orig)
		}
	}
	return hits
}
