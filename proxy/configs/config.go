package configs

type Config struct {
	HTTPAddr    string `yaml:"http-addr"`
	HTTPSAddr   string `yaml:"https-addr"`
	Certs       string `yaml:"certs"`
	ApiAddr     string `yaml:"api-addr"`
	AutoSetCert bool   `yaml:"auto-set-cert"` // 自动申请证书（仅 80 端口生效）
	HTTP3       bool   `yaml:"http3"`         // 启用 HTTPS over QUIC（需 UDP 放行，默认关）

	Default  DomainConfig            `yaml:"default"`   // 兜底路由：无匹配 Host 时转发到 target（target 空则关闭）
	Domains  map[string]DomainConfig `yaml:"domains"`   // 域名路由（含 *. 通配符）
	IPRoutes map[string]DomainConfig `yaml:"ip-routes"` // IP 路由：按 IP（无 Host/SNI）精确匹配

	Review ReviewConfig `yaml:"review"` // 隧道审查：网关流量镜像（无 review 段＝关闭，老配置零影响）
}

// ReviewConfig 隧道审查一期 · 网关镜像配置（PRD §4 R2 / §6）。
// enable 默认 false；addr 空＝不发送；sample-bytes/queue-size ≤0 时按 4096 兜底。
type ReviewConfig struct {
	Enable      bool   `yaml:"enable"`       // 镜像总开关，默认关
	Addr        string `yaml:"addr"`         // 审查器 TCP 地址（NDJSON 长连接），空＝不启动
	SampleBytes int    `yaml:"sample-bytes"` // 每请求/响应 body 采样上限，默认 4096
	QueueSize   int    `yaml:"queue-size"`   // 镜像有界队列容量，满则丢弃并计数，默认 4096
}

// SampleBytesOr 采样上限兜底 4096。
func (r ReviewConfig) SampleBytesOr() int {
	if r.SampleBytes > 0 {
		return r.SampleBytes
	}
	return 4096
}

// QueueSizeOr 队列容量兜底 4096。
func (r ReviewConfig) QueueSizeOr() int {
	if r.QueueSize > 0 {
		return r.QueueSize
	}
	return 4096
}

type DomainConfig struct {
	Target       string `yaml:"target"`
	Cert         string `yaml:"cert"`
	Key          string `yaml:"key"`
	Sni          string `yaml:"sni"`           // 回源 TLS ServerName（空则用 target 主机名）
	Origin       string `yaml:"origin"`        // 回源 Origin 头改写（空则透传客户端 Origin）
	ForceHttps   bool   `yaml:"force-https"`   // HTTP 请求 301 跳转到 https://host:<https-port>
	DisableHttps bool   `yaml:"disable-https"` // 仅 HTTP 服务：不加载证书、不强制跳转
}
