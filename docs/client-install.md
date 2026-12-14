# 客户端安装

客户端运行在需要被穿透的内网机器上，支持 Windows 图形版、Windows/Linux 命令行版。**安装包请从平台首页的「客户端下载」页面获取**，以保证与服务端版本匹配。

| 安装包 | 适用 |
| --- | --- |
| `gostc-gui.exe` | Windows 图形版（推荐新手） |
| `gostc-cli.exe` | Windows 命令行版 |
| `gostc-linux-amd64` | Linux 命令行版 |

## Windows 图形版（推荐新手）

1. 下载 `gostc-gui.exe`，双击运行（程序需要管理员权限，会弹出 UAC 确认）。
2. 首次运行如提示缺少 WebView2 运行时，按提示安装（Windows 11 一般已内置）。
3. 图形版按用途分为两类页面，注意区分角色：

### 客户端页（被访问端）

运行在**需要被访问的内网机器**上。点击「添加客户端」，填写：

- 名称、服务端地址（如 `gostc.shop`）、连接密钥（网页「客户端 → 连接密钥」获取）。
- 按需开启 TLS、开机自启。

启动后状态显示在线即连接成功。之后在网页上为该客户端创建隧道/转发，配置会实时下发。

### 隧道访客 / P2P 访客页（访问端）

运行在**发起访问的机器**上，用于访问别人（或自己另一台机器）创建的私有隧道 / P2P 隧道。点击「添加」，填写：

- 访问密钥（对方创建隧道后获得的密钥）、本地监听端口、服务端地址，按需开启 TLS。

启动后，访问本机监听端口即相当于访问隧道指向的内网服务。

> 图形版的数据保存在程序所在目录的 `data/` 下（client.json、tunnel.json、p2p.json 等），迁移时连同目录一起复制即可。

## 命令行版

### 基本连接（被访问端）

```shell
# Windows
gostc-cli.exe -addr gostc.shop -key 连接密钥

# Linux
./gostc -addr gostc.shop -key 连接密钥
```

常用参数：

| 参数 | 说明 | 默认 |
| --- | --- | --- |
| `-addr` | 服务端地址，如 `gostc.shop` 或 `127.0.0.1:8080` | gostc.shop |
| `-key` | 客户端连接密钥（网页「客户端 → 连接密钥」获取） | 空 |
| `--tls` | 服务端启用 SSL 时为 true，未启用设为 `--tls=false` | true |
| `-s` | 节点模式（公网机器使用，配合节点密钥） | false |
| `-stun-listen` | 节点模式：内置 STUN 应答器监听地址（UDP，如 `:3478`），用于 P2P 打洞 | 空（不启用） |
| `-stun-peer` | 节点模式：对端 STUN 的公网地址（如 `203.0.113.2:3478`），与 `-stun-listen` 配合使用 | 空 |
| `-v` | 隧道访客模式（访问端，配合 `-vts`） | false |
| `-p2p` | P2P 访客模式（访问端，配合 `-vts`） | false |
| `-vts` | 访客隧道列表，格式 `密钥:本地端口,密钥:本地端口` | 空 |
| `-console` | 日志输出到控制台 | false |
| `-version` | 查看版本 | - |

也支持环境变量 `GOSTC_CLIENT_ADDR`、`GOSTC_CLIENT_TLS` 覆盖地址与 TLS 设置。

#### 节点容灾：面板不可达时保持隧道可用

节点模式（`-s`）默认以 `observe` 模式启动本机插件代理：面板可达时照常实时鉴权，并统计"若面板不可达，本地缓存能否兜住"的覆盖率。把 `GOSTC_PLUGIN_CACHE` 设为 `enforce` 后，面板不可达/重启时节点才会用最近一次成功决策的本地缓存继续放行已登记隧道，避免面板一宕全站隧道中断。缓存只驻内存、不落盘、不记录凭据。

| 环境变量 | 默认 | 说明 |
| --- | --- | --- |
| `GOSTC_PLUGIN_CACHE` | `observe` | `off` 关闭；`observe` 只转发并统计覆盖率（不兜底）；`enforce` 启用本地兜底 |
| `GOSTC_PLUGIN_CACHE_TTL_SEC` | `600` | 降级缓存绝对有效期 |
| `GOSTC_PLUGIN_PANEL_TIMEOUT_SEC` | `3` | 转发面板单次超时 |
| `GOSTC_PLUGIN_CACHE_MAX` | `5000` | 缓存条目上限 |

建议按节点灰度：先 `observe` 观察覆盖率，再对 canary 节点设 `enforce`，演练通过后全量。详细设计与演练步骤见 [面板宕机数据面降级](product/面板宕机数据面降级-设计与演练.md)。

> 系统服务方式安装时，在 systemd unit 的 `[Service]` 段加 `Environment=GOSTC_PLUGIN_CACHE=enforce` 后 `systemctl daemon-reload && systemctl restart gostc`。

### 访问端（隧道访客 / P2P 访客）

```shell
# 私有隧道访客：把密钥 aaaaaa 的隧道映射到本机 8080 端口
./gostc -addr gostc.shop -v -vts aaaaaa:8080

# P2P 访客
./gostc -addr gostc.shop -p2p -vts aaaaaa:8080
```

多条隧道用英文逗号分隔：`-vts aaaaaa:8080,bbbbbb:8081`。

### 节点 STUN 配置（P2P 打洞）

P2P 隧道依赖 STUN 探测公网映射与 NAT 类型。frp 默认的公共 STUN 在国内网络常常不可达，建议在**两台公网 IP 不同**的节点上启用内置 STUN 应答器并互相指向：

```shell
# 节点 A（公网 IP 203.0.113.1）
gostc -addr gostc.shop -s -key 节点密钥A -stun-listen :3478 -stun-peer 203.0.113.2:3478

# 节点 B（公网 IP 203.0.113.2）
gostc -addr gostc.shop -s -key 节点密钥B -stun-listen :3478 -stun-peer 203.0.113.1:3478
```

然后在管理端 `data/config.yaml` 中配置下发地址，重启管理端生效：

```yaml
p2p-stun-server: "203.0.113.1:3478"
```

- `-stun-listen` 为空时不启用应答器；两个参数仅节点模式（`-s`）生效
- `-stun-peer` 会作为 OTHER-ADDRESS 返回给探测方，frp 要求向该地址的二次探测也成功，因此两台节点都需对客户端可达，且均需放行 UDP 3478 入站（云安全组 + 主机防火墙）
- `p2p-stun-server` 为空时沿用 frp 默认 STUN；配置后面板将其下发给 P2P 被控端与访客端（客户端重启或隧道重新保存后生效）

### 注册为系统服务（Linux）

```shell
# 客户端
gostc install -addr gostc.shop -key ******
# 节点
gostc install -addr gostc.shop -s -key ******

systemctl start gostc     # 启动
systemctl stop gostc      # 停止
systemctl restart gostc   # 重启
systemctl status gostc    # 查看状态
```

更换密钥需先卸载再重新注册：

```shell
gostc uninstall
gostc install -addr gostc.shop -key 新密钥
```

> TLS 默认开启（`--tls` 默认 true），平台 `gostc.shop` 走 HTTPS，无需额外参数。服务名固定为 gostc，无法用系统服务同时运行多个客户端/节点。需要多开时请用 pm2、supervisor 等进程管理工具直接启动进程。

### Linux 安装为服务（从平台下载）

```shell
# 1. 从平台「客户端下载」获取 gostc-linux-amd64，上传到服务器后：
chmod +x gostc-linux-amd64
mv gostc-linux-amd64 /usr/local/bin/gostc

# 2. 注册为服务并启动
gostc install -addr gostc.shop -key 连接密钥
systemctl start gostc
```

## Docker 部署客户端

```yaml
services:
  client1:
    image: adonis996/gostc:2.0.12-rc1
    restart: always
    network_mode: host
    container_name: gostc
    command:
      - --tls=true
      - -addr
      - gostc.shop
      - -key
      - "******" # 客户端密钥
```

镜像由本仓库 CI 发布到 [Docker Hub](https://hub.docker.com/r/adonis996/gostc)，请将版本号替换为所需版本。稳定版会同时发布 `latest` 标签；预发布版（rc/beta）只有版本号标签。

节点部署在 command 中追加 `-s` 并使用节点密钥。

## 连接密钥在哪里

登录平台 → 「客户端」页面 → 对应客户端的「连接密钥」按钮。密钥与客户端一一对应，泄露后他人可冒用该客户端，请注意保管。
