// 配置隧道示例模板（TOML，frp 0.72 语法；平台亦兼容 INI 旧格式）。
// 选择示例会覆盖编辑器当前内容，由用户确认后填充。
export const cfgSamples = [
  {
    label: 'FRPC · 接外部 frps（TCP 端口转发）',
    type: 'frpc',
    content: `# 将本机 22 端口转发到外部 frps 的 6000 端口
serverAddr = "frps.example.com"   # 改为你的 frps 地址
serverPort = 7000
auth.token = "your-token"         # 与 frps 端一致

[[proxies]]
name = "ssh"
type = "tcp"
localIP = "127.0.0.1"
localPort = 22
remotePort = 6000
`,
  },
  {
    label: 'FRPC · 接外部 frps（HTTP 自定义域名）',
    type: 'frpc',
    content: `serverAddr = "frps.example.com"
serverPort = 7000
auth.token = "your-token"

[[proxies]]
name = "web"
type = "http"
localIP = "127.0.0.1"
localPort = 8080
customDomains = ["web.example.com"]   # 域名需解析到 frps
`,
  },
  {
    label: 'FRPC · SOCKS5 代理插件',
    type: 'frpc',
    content: `serverAddr = "frps.example.com"
serverPort = 7000
auth.token = "your-token"

[[proxies]]
name = "socks5"
type = "tcp"
remotePort = 1080
[proxies.plugin]
type = "socks5"
username = "demo"
password = "demo123"
`,
  },
  {
    label: 'FRPC · 静态文件服务插件',
    type: 'frpc',
    content: `serverAddr = "frps.example.com"
serverPort = 7000
auth.token = "your-token"

[[proxies]]
name = "static-files"
type = "tcp"
remotePort = 8081
[proxies.plugin]
type = "static_file"
localPath = "/var/www/html"   # 改为客户端机器上的目录
stripPrefix = "static"
`,
  },
  {
    label: 'FRPS · 最小服务端（在客户端机器开放端口）',
    type: 'frps',
    content: `# 注意：FRPS 会在客户端机器上开放监听端口，请确认防火墙影响
bindPort = 7000
auth.token = "your-token"

# 可选：HTTP 虚拟主机端口
# vhostHTTPPort = 8080
`,
  },
];