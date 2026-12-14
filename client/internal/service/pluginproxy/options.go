// Package pluginproxy 在节点 frps 与生产面板之间提供一层本机插件代理，
// 使隧道数据面不再强依赖面板的实时可达性。
//
// 背景：节点 frps 的 login/newProxy/ping/newWorkConn/newUserConn 等 HTTP 插件
// 全部指向面板；面板不可达时 frps 会拒绝登录、回错误 Pong，frpc 随即关闭控制
// 会话，所有隧道在数秒内中断（详见 docs/product/面板宕机数据面降级-设计与演练.md）。
//
// 方案：节点把 frps 的 HTTPPlugins.Addr 改写为 http://127.0.0.1:<ephemeral>，
// 由本包转发到面板（面板优先），只在面板不可达时使用本地缓存决策兜底：
//   - Ping 本地直接成功（面板该钩子当前为空实现）；
//   - NewProxy 只缓存「响应相对请求的顶层差异字段」，不缓存完整响应，
//     避免明文凭据进入缓存，也避免回放旧配置覆盖客户端的新配置；
//   - reject 按原因精准失效（IP 黑白名单的 "reject connection" 不清隧道缓存）。
//
// 安全边界：仅监听 127.0.0.1；缓存键为 SHA-256(user\0password)，值不含凭据；
// 缓存仅驻内存、不落盘、不打印请求/响应体。
package pluginproxy

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// Mode 代理运行模式。
type Mode string

const (
	// ModeOff 不启动代理，完全保持旧行为（插件直连面板）。
	ModeOff Mode = "off"
	// ModeObserve 只转发并统计缓存覆盖率，面板不可达时不兜底（行为与旧版一致）。
	ModeObserve Mode = "observe"
	// ModeEnforce 面板不可达时启用本地缓存兜底。
	ModeEnforce Mode = "enforce"
)

// Options 代理配置。零值经 normalized 补齐为安全默认值。
type Options struct {
	Mode         Mode
	TTL          time.Duration // 降级缓存绝对有效期
	PanelTimeout time.Duration // 转发面板单次超时
	MaxEntries   int           // 缓存条目上限
	Now          func() time.Time
	Logf         func(format string, args ...any)
}

// DefaultOptions 返回构建默认值：默认 observe，避免无人值守升级静默改变数据面行为。
func DefaultOptions() Options {
	return Options{
		Mode:         ModeObserve,
		TTL:          10 * time.Minute,
		PanelTimeout: 3 * time.Second,
		MaxEntries:   5000,
		Now:          time.Now,
		Logf:         func(string, ...any) {},
	}
}

func (o Options) normalized() Options {
	if o.Mode != ModeOff && o.Mode != ModeObserve && o.Mode != ModeEnforce {
		o.Mode = ModeObserve
	}
	if o.TTL <= 0 {
		o.TTL = 10 * time.Minute
	}
	if o.PanelTimeout <= 0 {
		o.PanelTimeout = 3 * time.Second
	}
	if o.MaxEntries <= 0 {
		o.MaxEntries = 5000
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Logf == nil {
		o.Logf = func(string, ...any) {}
	}
	return o
}

// OptionsFromEnv 读取环境变量。调用时读取（而非包初始化），便于测试与热配置。
//
//	GOSTC_PLUGIN_CACHE            off | observe | enforce（缺省 observe）
//	GOSTC_PLUGIN_CACHE_TTL_SEC    降级缓存有效期秒数（缺省 600）
//	GOSTC_PLUGIN_PANEL_TIMEOUT_SEC 面板转发超时秒数（缺省 3）
//	GOSTC_PLUGIN_CACHE_MAX        缓存条目上限（缺省 5000）
func OptionsFromEnv() Options {
	o := DefaultOptions()
	if v, ok := os.LookupEnv("GOSTC_PLUGIN_CACHE"); ok {
		o.Mode = parseMode(v)
	}
	if v := envInt("GOSTC_PLUGIN_CACHE_TTL_SEC"); v > 0 {
		o.TTL = time.Duration(v) * time.Second
	}
	if v := envInt("GOSTC_PLUGIN_PANEL_TIMEOUT_SEC"); v > 0 {
		o.PanelTimeout = time.Duration(v) * time.Second
	}
	if v := envInt("GOSTC_PLUGIN_CACHE_MAX"); v > 0 {
		o.MaxEntries = v
	}
	return o
}

func parseMode(v string) Mode {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", "observe", "shadow":
		return ModeObserve
	case "1", "true", "on", "yes", "enforce":
		return ModeEnforce
	case "0", "false", "off", "no", "disable", "disabled":
		return ModeOff
	default:
		// 未知取值按 observe 处理：宁可先观察，也不静默启用兜底。
		return ModeObserve
	}
}

func envInt(key string) int {
	v, ok := os.LookupEnv(key)
	if !ok {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return 0
	}
	return n
}
