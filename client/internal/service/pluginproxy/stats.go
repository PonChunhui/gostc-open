package pluginproxy

import (
	"fmt"
	"sort"
	"strings"
	"sync"
)

// opStat 单个 op 的计数。
type opStat struct {
	Requests     int
	ForwardOK    int
	ForwardFail  int
	Rejects      int
	CacheHits    int
	CacheMisses  int
	BreakerSkips int
	DegradedPass int
	DegradedDrop int
}

// stats 供 observe 模式输出覆盖率；也用于排障日志。
type stats struct {
	mu sync.Mutex
	m  map[string]*opStat
}

func newStats() *stats {
	return &stats{m: make(map[string]*opStat)}
}

func (s *stats) op(name string) *opStat {
	st, ok := s.m[name]
	if !ok {
		st = &opStat{}
		s.m[name] = st
	}
	return st
}

func (s *stats) inc(name string, fn func(*opStat)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(s.op(name))
}

func (s *stats) request(op string)   { s.inc(op, func(st *opStat) { st.Requests++ }) }
func (s *stats) forwardOK(op string) { s.inc(op, func(st *opStat) { st.ForwardOK++ }) }
func (s *stats) forwardFail(op string) {
	s.inc(op, func(st *opStat) { st.ForwardFail++ })
}
func (s *stats) rejected(op string) { s.inc(op, func(st *opStat) { st.Rejects++ }) }
func (s *stats) covered(op string, hit bool) {
	s.inc(op, func(st *opStat) {
		if hit {
			st.CacheHits++
		} else {
			st.CacheMisses++
		}
	})
}
func (s *stats) breakerSkip(op string) {
	s.inc(op, func(st *opStat) { st.BreakerSkips++ })
}
func (s *stats) degraded(op string, pass bool) {
	s.inc(op, func(st *opStat) {
		if pass {
			st.DegradedPass++
		} else {
			st.DegradedDrop++
		}
	})
}

func (s *stats) snapshot() map[string]opStat {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]opStat, len(s.m))
	for k, v := range s.m {
		out[k] = *v
	}
	return out
}

// summary 输出一行可读汇总（不含凭据）。
func (s *stats) summary() string {
	snap := s.snapshot()
	if len(snap) == 0 {
		return "插件代理统计: 无请求"
	}
	ops := make([]string, 0, len(snap))
	for op := range snap {
		ops = append(ops, op)
	}
	sort.Strings(ops)
	var b strings.Builder
	b.WriteString("插件代理统计:")
	for _, op := range ops {
		st := snap[op]
		fmt.Fprintf(&b, " %s(req=%d,ok=%d,fail=%d,reject=%d,hit=%d,miss=%d,skip=%d,pass=%d,drop=%d)",
			op, st.Requests, st.ForwardOK, st.ForwardFail, st.Rejects, st.CacheHits, st.CacheMisses,
			st.BreakerSkips, st.DegradedPass, st.DegradedDrop)
	}
	return b.String()
}
