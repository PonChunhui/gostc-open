// Package configs 定义审查器启动配置与全局调优常量。
// 审查器无配置文件、无 DB、不落盘任何流量/片段（PRD §2 硬约束 2、R3）。
package configs

import (
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// 启动参数默认值（PRD §6）。
const (
	DefaultListen   = "127.0.0.1:9530" // 镜像监听，默认仅本机；跨机部署显式改绑定并自行防火墙
	DefaultInterval = 30               // 配置拉取周期（秒）
)

// 组件调优常量（PRD R3 / §11 契约）。
const (
	AggregateWindow   = 60 * time.Second // 同 domain+keyword 聚合窗口
	SnippetMaxBytes   = 512              // 上报 snippet 截断上限（字节）
	ReportQueueSize   = 1024             // 上报有界重试队列，满则丢最旧＋计数
	ReportBackoffMin  = 1 * time.Second  // 上报失败退避下限
	ReportBackoffMax  = 30 * time.Second // 上报失败退避上限
	HTTPTimeout       = 10 * time.Second // 面板 HTTP 请求超时
	MaxLineBytes      = 1 << 20          // 单行 NDJSON 上限（采样 ≤4096B，留足 JSON 转义余量）
	MaxResponseBytes  = 4 << 20          // 面板响应体读取上限（关键词 ≤1000 条×100 字符）
	AggregatorMaxKeys = 100000           // 聚合表软上限，超限立即上报新命中，防内存膨胀
)

// Config 审查器启动配置，全部来自命令行参数。
type Config struct {
	Server   string // -s 面板地址，如 https://panel.example.com
	Code     string // -code 审查配置编号（接入凭据）
	Listen   string // -listen 镜像 NDJSON TCP 监听地址
	Interval int    // -interval 配置拉取周期（秒）
}

// IntervalDuration 返回拉取周期。
func (c *Config) IntervalDuration() time.Duration {
	return time.Duration(c.Interval) * time.Second
}

// Validate 校验启动参数；缺失或非法返回明确错误（调用方非 0 退出）。
func (c *Config) Validate() error {
	c.Server = strings.TrimSpace(c.Server)
	if c.Server == "" {
		return fmt.Errorf("缺少必填参数 -s（面板地址），用法: review -s https://面板地址 -code 配置编号")
	}
	u, err := url.Parse(c.Server)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("-s 面板地址非法（需 http/https 完整地址）: %q", c.Server)
	}
	c.Server = strings.TrimRight(c.Server, "/")

	c.Code = strings.TrimSpace(c.Code)
	if c.Code == "" {
		return fmt.Errorf("缺少必填参数 -code（审查配置编号），请在面板「隧道审查」配置页复制")
	}
	if strings.ContainsAny(c.Code, " \t\r\n") {
		return fmt.Errorf("-code 配置编号非法（含空白字符）: %q", c.Code)
	}

	if c.Listen == "" {
		c.Listen = DefaultListen
	}
	host, port, err := net.SplitHostPort(c.Listen)
	if err != nil {
		return fmt.Errorf("-listen 镜像监听地址非法（需 host:port）: %q", c.Listen)
	}
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
		return fmt.Errorf("-listen 端口非法: %q", port)
	}
	_ = host // 允许空 host（绑定全部网卡），跨机部署安全风险由部署文档约束

	if c.Interval <= 0 {
		return fmt.Errorf("-interval 配置拉取秒必须为正整数: %d", c.Interval)
	}
	return nil
}
