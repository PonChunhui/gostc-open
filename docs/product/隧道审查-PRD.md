# GOSTC 隧道审查一期 · PRD

> 版本：v1.0 ｜ 状态：待评审 ｜ P8 · 内容合规 · 2026-12-01
> 配套：[隧道审查-产品文档](隧道审查-产品文档.md) · [开发路线图](开发路线图.md) · 参考：GOSTC Pro「隧道内容审查」（https://docs.sian.one/gostc/review/config.html）

## 1. 背景与问题

Pro 的审查形态：后台维护审查配置（编号），独立程序 `./review -s 服务端地址 -code 配置编号` 对隧道内容做关键字匹配，命中后**记录**或**封禁隧道**。本仓库已具备处置后半段（封禁/解封/下发对账/告警），缺「发现」前半段。

代码事实（审查落点核实）：

| 事实 | 位置 | 结论 |
|---|---|---|
| frp server-plugin 钩子只有连接元数据，无 payload | `server/service/public/frp/service.login.go`、`service.newProxy.go`、`service.newWorkConn.go`、`service.newUserConn.go` | 钩子只能做接入拒绝，**关键字审查必须在数据面** |
| host 隧道 HTTP/HTTPS 明文在网关可见 | `proxy/pkg/proxy/proxy.go:461-547` `newReverseProxy`（`httputil.ReverseProxy`，Rewrite:467 / ModifyResponse:507）；TLS 终结 `GetCertificate:375-394` | **一期最佳镜像点**：请求/响应体前缀在此采样 |
| frps 内嵌于节点/客户端二进制 | `client/internal/service/event/server.go:34` `frps.NewService`；依赖 `github.com/SianHH/frp-package` | forward/proxy 明文在节点 frps 字节流，镜像需改 vendored frp-package → **二期** |
| tunnel(STCP/SUDP)/p2p(xtcp) 端到端加密或直连 | `server/service/engine/arpc.client.engine.go:358/382/459` | **不可审查**，产品明示 |
| 域名路由推送不含隧道归属 | `proxy/bootstrap/api.go:63-69` `DomainReq{domain,target,cert,key,forceHttps}`；推送链 `client/internal/service/event/server_domain.go:10-33` | 归属由**面板按域名反查** host 隧道，不改推送协议 |
| 封禁链路现成 | `server/service/admin/gost_client_host/service.ban.go`（tx 置 Status=2+BanReason → `cache.SetTunnelBan` → `engine.ClientHostConfig`）；钩子拒绝 `service.login.go:43` 等；期望态排除 `engine/expected.go:28` | 自动封禁**复用**，不造第二套 |
| 告警现成 | `server/service/common/alert/alert.go:22-27` `Dispatch/DispatchPayload(eventType, objectKind, objectCode, userCode, title, message[, payload])`；事件常量 `server/model/system_alert_rule.go:4-11` | 新增 `review_hit` 事件即可 |
| open API 挂载点 | `server/router/router.go:102` `engine.Group("api/v1/open")` | 审查器开放接口挂此处 |

## 2. 目标 · 硬约束 · 非目标

**一期目标**：host（域名解析）隧道的明文关键字审查闭环——管理端审查配置 → 网关旁路镜像 → 独立审查程序匹配 → 命中记录/自动封禁 → 告警通知。形态对齐 Pro（独立程序、`-s`/`-code` 参数、配置编号）。

**硬约束**：
1. **旁路 fail-open**：镜像/审查/上报任一环节故障，不得影响隧道转发；采样异步有界队列，满则丢弃并计数。
2. **隐私最小化**：每请求/响应仅采样前 N 字节（默认 4096）；命中片段截断 ≤512B 脱敏入库；不存全量流量、审查器不落盘流量。
3. **默认记录**：Action 默认「记录」；自动封禁须配置显式开启；封禁走现有链路，原因可追溯、可解封。
4. **向后兼容**：DB 只增不删（AutoMigrate）；网关 yaml 无 `review` 段＝关闭；功能开关默认关；不修改 vendored frp-package。
5. **审查范围诚实**：一期仅 host；forward/proxy 二期（需 frp-package 数据面改造，另立 PRD）；tunnel/p2p 永不承诺。

**非目标**：TLS 中间人解密、全量抓包留存、AI 语义/图片审查、自动封禁用户、WebSocket 帧级审查（一期仅握手请求）、内置「万能关键词库」。

## 3. 架构与数据流

```
proxy 网关 ──(TCP 长连接 NDJSON 镜像事件)──► review 审查器 ──(HTTP open API, code 鉴权)──► server 面板
   采样+发送，无关键词逻辑                    匹配+聚合去重+上报                 归属反查+记录+自动封禁+告警
        ▲                                        │  ▲
        └── yaml review 段（静态）                └──┘ 每 30s 拉取配置（关键词/动作/版本）
管理端 web ◄──(admin API)── server 面板（配置 CRUD / 命中查询）
```

职责切分原则：**网关只采样**（关键词更新不触碰网关）、**审查器只匹配**（无状态、可重启）、**面板只处置**（归属、存储、封禁、告警的唯一权威）。

归属反查：审查器上报 `domain`；面板先按 `GostClientHost.CustomDomain` 精确匹配（`server/model/gost_client_host.go:12`），再按 `DomainPrefix`+节点域名后缀匹配；查不到 → 记「未归属」命中（仅记录+告警，绝不封禁）。

## 4. 功能需求

### R1 审查配置管理（面板 admin）

**背景**：运营者需要维护关键词库与处置策略；Pro 以「编号」区分多套配置，审查器凭编号接入。
**用户故事**：作为管理员，我创建一套审查配置（关键词＋动作＋节点范围），把编号交给审查器部署，随时增删关键词而无需重启网关。

**功能需求**：
- 配置 CRUD＋启用/停用；每套配置独立 `Code`（创建时随机生成 ≥16 位，作为审查器接入凭据，界面可复制）；`IsDefault` 标记默认配置（仅 UI 语义，一期审查器仍显式 `-code`）。
- 关键词：换行分隔，去重去空，≤1000 条、每条 ≤100 字符；匹配语义＝**子串、大小写不敏感**。
- 动作 `Action`：1=记录（默认），2=记录+自动封禁。
- 范围 `ScopeNodeCodes`：JSON 数组，空=全部节点（面板处置时按隧道 NodeCode 过滤）。
- 删除配置：审查器下轮拉取得 404 → 日志告警并重试，不崩溃。

**接口与数据模型**：
```go
// server/model/system_review_config.go（新增，内嵌 model.Base）
type SystemReviewConfig struct {
    Base
    Name           string `gorm:"column:name;size:100"`
    Keywords       string `gorm:"column:keywords;type:text"`        // 换行分隔
    Action         int    `gorm:"column:action;default:1"`          // 1记录 2记录+封禁
    ScopeNodeCodes string `gorm:"column:scope_node_codes;size:2000"`// JSON 数组，空=全部
    IsDefault      int    `gorm:"column:is_default;size:1;default:0"`
    Enable         int    `gorm:"column:enable;size:1;default:1;index"`
    Description    string `gorm:"column:description;size:500"`
}
```
- admin 路由 `server/router/admin/review.go`：`g.POST("config/page|config/create|config/update|config/delete", ...)`，中间件 `Auth(jwt)+AuthAdmin`，写操作自动入现有审计（`router/middleware/audit.go`）。
- 分层沿用：`controller/admin/review/api.go` → `service/admin/review/service.{page,create,update,delete}.go`；响应 `bean.Response`（code 0/1），分页 `bean.PageParam`。

**验收**：CRUD 全通；关键词校验生效；配置变更 ≤30s 被审查器感知；审计可查。
**失败处理**：关键词超限/为空 → 明确报错；删除被引用配置不阻断（审查器侧容错）。

### R2 网关流量镜像（proxy）

**背景**：host 隧道明文唯一可见点在网关反代路径；镜像必须零阻塞。
**用户故事**：作为运营者，我开启网关 review 段后，流量样本旁路送到审查器；审查器宕机时业务完全无感。

**功能需求**：
- `proxy/configs/config.go` 新增 `Review ReviewConfig \`yaml:"review"\``：`enable`(false)、`addr`(审查器 TCP 地址)、`sample-bytes`(4096)、`queue-size`(4096)。无该段＝关闭，老配置零影响。
- 采样点：`newReverseProxy` 的 Rewrite（请求：method/URL/头＋body 前缀）与 ModifyResponse（响应：status/头＋body 前缀）；body 用** capped TeeReader** 包装，读满 N 字节即停止复制，不影响原流；`Content-Length` 已知且 >N 时只读前 N。
- WebSocket Upgrade（101）跳过响应采样（一期不审 WS 帧）；流式响应（FlushInterval:-1）同样只采前缀。
- 镜像事件（NDJSON over TCP 长连接）：`{domain, direction:"req"|"resp", method, path, statusCode, snippet, remoteAddr, gatewayId, ts}`；`gatewayId` 取网关标识（配置或主机名）。
- 发送：有界队列（queue-size）＋独立 goroutine 写 TCP；**满则丢弃并计数**，周期日志输出丢弃数；断线指数退避重连（1s→30s 封顶）。

**接口与数据模型**：新增 `proxy/pkg/review/mirror.go`（队列＋TCP 客户端＋重连＋计数）；`proxy/pkg/proxy/proxy.go` 仅在 Rewrite/ModifyResponse 内插入采样包装调用。无新增 DB 表。

**验收**：
- 关闭态：无镜像 goroutine、无额外分配，现有网关测试全绿。
- 开启态：样本到达审查器；**kill 审查器/断网，隧道转发正常**（fail-open 演练）。
- 基准：4KB 采样下网关吞吐损耗 ≤5%（wrk/vegeta 对比报告）。

**失败处理**：队列满/连接断 → 丢弃＋计数＋限频 warn；任何镜像 panic 不得冒泡到请求路径（recover 兜底）。

### R3 审查程序（新顶层 review/ 模块）

**背景**：对齐 Pro 独立程序形态；部署解耦、可灰度、可回滚，审查故障不牵连面板与网关。
**用户故事**：作为运营者，我下载 `review_` 开头的发布文件，`./review -s https://面板地址 -code 配置编号` 即完成接入。

**功能需求**：
- 目录参照 `proxy/`：`review/main.go`、`review/cmd/`（cobra）、`review/bootstrap/`、`review/configs/`、`review/.goreleaser.yaml`、`review/Dockerfile`；发布产物名 `review`（各平台压缩包前缀 `review_`，对齐 Pro 下载习惯），接入 `.github/workflows/build.yml` 逐模块构建。
- 参数：`-s` 面板地址（必填）、`-code` 配置编号（必填）、`-listen` 镜像监听（默认 `127.0.0.1:9530`，跨机部署显式改绑定并自行防火墙）、`-interval` 配置拉取秒（默认 30）。
- 配置拉取：`GET {s}/api/v1/open/review/config?code=...` → `{keywords, action, enable, version}`；本地构建匹配器（一期 ≤1000 词×4KB，`strings.Contains` 小写化循环即可，预留 Aho-Corasick 接口）；version 变化才重建。
- 匹配与聚合：监听镜像事件 → 对 snippet 逐词匹配 → **同 domain+keyword 60s 窗口聚合**（count 累加，窗口末上报一次）→ `POST {s}/api/v1/open/review/hit`。
- 上报可靠性：本地有界重试队列；面板不可达 → 继续匹配＋日志，恢复后补报（记录动作最终一致）；配置 404/停用 → 停止匹配、周期重试拉取。
- 不落盘任何流量/片段；日志只输出 domain/keyword/计数，不输出 snippet 全文。

**接口与数据模型**：见 R4 open API；审查器自身无 DB。

**验收**：命中 → 面板可见记录 ≤5s；关键词热更新 ≤ interval+5s；审查器重启网关自动重连、不丢业务；`-s`/`-code` 错误时明确报错退出码非 0。
**失败处理**：面板长时间不可达 → 队列满丢弃最旧＋计数日志；配置拉取失败 → 沿用上一版配置继续匹配（fail-safe 向「记录」倾斜，不自行升级为封禁）。

### R4 命中处置（面板 open API＋service）

**背景**：面板是归属、存储、处置的唯一权威；封禁必须复用现有链路。
**用户故事**：作为管理员，我在命中记录页看到「谁、哪条隧道、命中什么词、片段证据」，配置为封禁时隧道已被自动封禁并收到告警，核实误报可一键解封。

**功能需求**：
- open 路由：`server/router/router.go:102` openGroup 下挂 `open.InitReview(openGroup.Group("review"))`；新中间件 `middleware.ReviewCodeAuth()`：按 code 查 `SystemReviewConfig`（不存在/停用 → 401），per-code 限流。
- `GET config`：返回关键词/动作/版本（UpdatedAt UnixNano）；`POST hit`：`{code, domain, keyword, snippet, direction, method, path, remoteAddr, gatewayId, ts, count}`。
- 处置流水（`service/open/review/service.hit.go`）：
  1. 归属反查（CustomDomain 精确 → DomainPrefix+节点域名）；未归属 → 仅记录+告警。
  2. 范围过滤：配置 ScopeNodeCodes 非空且隧道 NodeCode 不在其中 → 仅记录。
  3. 面板侧去重：同隧道+关键词 60s（`configs.review.hit-dedup-sec`）→ 更新 HitCount/LastHitAt，不重复处置。
  4. 写 `SystemReviewHit`（snippet 截断 ≤512B、剔除控制字符）。
  5. Action=2 且隧道 Status=STATUS_NORMAL → **封禁事务**（镜像 `gost_client_host/service.ban.go`）：Status=STATUS_BANNED、BanReason="内容审查命中："+keyword（≤500）、`cache.SetTunnelBan`、`engine.ClientHostConfig(tx, code)`；已封禁 → 跳过。
  6. `alert.DispatchPayload(model.ALERT_EVENT_REVIEW_HIT, model.ALERT_TARGET_TUNNEL, tunnelCode, userCode, title, message, payload{domain,keyword,action,count})`；新常量 `ALERT_EVENT_REVIEW_HIT = "review_hit"` 加入 `server/model/system_alert_rule.go`。
- 命中保留：cron 清理 N 天前记录（默认 30，`configs.review.retention-days`），注册 `server/task/task.go`。
- 解封走现有 admin ban 端点（status=1），无新逻辑。

**接口与数据模型**：
```go
// server/model/system_review_hit.go（新增，内嵌 model.Base）
type SystemReviewHit struct {
    Base
    ConfigCode string `gorm:"column:config_code;size:100;index"`
    TunnelCode string `gorm:"column:tunnel_code;size:100;index"` // 空=未归属
    UserCode   string `gorm:"column:user_code;size:100;index"`
    NodeCode   string `gorm:"column:node_code;size:100"`
    Domain     string `gorm:"column:domain;size:200;index"`
    Keyword    string `gorm:"column:keyword;size:100"`
    Snippet    string `gorm:"column:snippet;size:1024"` // ≤512B 脱敏
    Direction  string `gorm:"column:direction;size:10"`
    Method     string `gorm:"column:method;size:10"`
    Path       string `gorm:"column:path;size:500"`
    RemoteAddr string `gorm:"column:remote_addr;size:100"`
    GatewayId  string `gorm:"column:gateway_id;size:100"`
    Action     int    `gorm:"column:action"`        // 1记录 2已封禁
    HitCount   int    `gorm:"column:hit_count;default:1"`
    LastHitAt  int64  `gorm:"column:last_hit_at"`
}
```
- admin 查询：`router/admin/review.go` 增 `hit/page`（筛选 domain/keyword/tunnelCode/action/时间范围），`service/admin/review/service.hit.page.go`。
- 新表注册 `server/bootstrap/persistence.go:51-86` AutoMigrate 列表＋`server/generate/main.go` → generate.bat 生成 query。

**验收**：记录模式命中不封禁；封禁模式命中后隧道 Status=2、节点配置移除、新连接被钩子拒绝（秒级）；解封恢复下发；告警 email/webhook 可达；去重窗口内不重复封禁/告警；未归属域名绝不触发封禁。
**失败处理**：封禁事务失败 → 命中仍入库（Action 回落 1）＋error 日志＋告警；hit 接口任何内部错误不返回 5xx 给审查器超过限流语义（避免重试风暴），入库失败返回 code 1 由审查器重试。

### R5 管理端前端（web）

**背景**：运营者需要可视化配置与证据查询。
**用户故事**：作为管理员，我在「隧道审查」菜单下维护配置、复制编号、查询命中证据，并对误封隧道一键解封。

**功能需求**：
- `web/src/api/admin/review.js`（baseUrl `/v1/admin/review`，封装 ConfigPage/Create/Update/Delete、HitPage）。
- `web/src/views/admin/review/config.vue`：列表＋编辑弹窗（名称/关键词 textarea/动作单选「记录｜记录+封禁」/节点范围/启用/描述）；Code 列带复制按钮；封禁动作二次确认文案提示风险。
- `web/src/views/admin/review/hit.vue`：筛选（域名/关键词/隧道编号/动作/时间）；snippet 脱敏展示；隧道编号跳转 host 管理页；「解封」复用现有封禁弹窗模式（`views/admin/gost_client_forward/index.vue:553-571` 同款 reason≤500 交互）。
- 路由即菜单：`web/src/router/routers/admin.js` children 增 `{title:"隧道审查", icon:...}`（配置/命中两个子页或页内 tab）。
- 告警规则页 `views/admin/alert` 事件选项增 `review_hit`（隧道审查命中）。
- host 隧道列表 BanReason 已能显示「内容审查命中：×××」（现有列），一期不加命中数徽标（二期）。

**验收**：配置 CRUD/复制编号/命中筛选/解封跳转全通；告警规则可选 review_hit；构建通过。
**失败处理**：接口 code 1 统一 toast；命中页空态提示「开启网关 review 段并部署审查器」。

## 5. 非功能需求

- **性能**：网关采样吞吐损耗 ≤5%（4KB 上限＋异步）；审查器单实例 ≥5000 事件/s（一期基准目标）；hit 接口 p95 <100ms。
- **安全**：Code 即凭据（≥16 位随机，创建时生成，仅创建/详情可见）；open API per-code 限流；snippet 入库 ≤512B 脱敏；镜像 TCP 默认仅本机监听，跨机部署文档要求内网/防火墙；审查器与网关均不落盘流量。
- **可靠**：全链路 fail-open；队列有界；重连退避；命中记录最终一致。
- **兼容**：DB 只增不删；yaml 无 review 段＝关；老网关/老审查器与新面板互通（config 返回带 version，未知字段忽略）。

## 6. 配置项

| 位置 | key | 默认 | 说明 |
|---|---|---|---|
| proxy configs.yaml | `review.enable` | false | 镜像总开关 |
| proxy configs.yaml | `review.addr` | "" | 审查器 TCP 地址（空=不发送） |
| proxy configs.yaml | `review.sample-bytes` | 4096 | 每请求/响应采样上限 |
| proxy configs.yaml | `review.queue-size` | 4096 | 镜像有界队列，满则丢弃计数 |
| server configs | `review.retention-days` | 30 | 命中记录保留天数（`RetentionDaysOr()` 兜底） |
| server configs | `review.hit-dedup-sec` | 60 | 面板侧同隧道+关键词去重窗口 |
| review 启动参数 | `-s` / `-code` | 必填 | 面板地址 / 配置编号 |
| review 启动参数 | `-listen` | 127.0.0.1:9530 | 镜像监听 |
| review 启动参数 | `-interval` | 30 | 配置拉取秒 |

server 侧沿用 `configs` 段＋`*Or()` 默认值兜底模式（参照 `server/configs/health.go:17-33`、`server/configs/reconcile.go:10`）。

## 7. 验收标准（门禁）

1. 关闭态零回归：现有网关/面板/隧道测试全绿，无镜像 goroutine。
2. 记录模式：命中 ≤5s 入库可查＋告警可达，隧道不被封禁。
3. 封禁模式：命中后隧道 Status=2＋原因「内容审查命中：×××」，节点配置移除、新连接拒绝；解封后恢复下发（复用现有验收）。
4. fail-open 演练：kill 审查器/断网/队列打满，转发吞吐与成功率无可见劣化，丢弃计数可观测。
5. 隐私：DB 仅 ≤512B 脱敏片段；审查器/网关磁盘无流量留存。
6. 热更新：关键词变更 ≤30s 生效；多配置多审查器互不干扰。
7. 性能基准：采样损耗 ≤5% 报告归档。
8. 单测＋CI 绿；AutoMigrate 只增不删；新 model 注册 generate＋persistence。

## 8. 实施步骤（文件级，每步独立可提交/可发布）

依赖关系：Step1→2→3（面板链路）；Step4 与 Step5 可并行（协议契约＝NDJSON 镜像事件＋open API，已在 R2/R4 冻结）；Step6 依赖 Step2/3 接口；Step7 依赖 Step1；Step8 依赖全部。预估合计 ≈11 人日。

### Step 0 准备（0.2d）
- 拉分支 `feat/review`；跑基线：`server/` `go build ./... && go test ./...`、`proxy/` `go test ./...`、`web/` `npm ci && npm run build`，记录全绿基线。

### Step 1 数据层（0.5d）
- 新增 `server/model/system_review_config.go`、`server/model/system_review_hit.go`（字段见 R1/R4；Code 由 `model.Base` 钩子自动生成 uuid，`server/model/base.go:35`，≥16 位满足凭据要求）。
- `server/model/system_alert_rule.go` 常量区增 `ALERT_EVENT_REVIEW_HIT = "review_hit"`。
- `server/bootstrap/persistence.go:51-86` AutoMigrate 列表注册两模型；`server/generate/main.go` 增注册后在 `server/` 执行 `generate.bat`（即 `go run ./generate/main.go`）生成 query 代码。
- **验证**：`go build ./...` 通过；启动面板确认两张新表创建、旧表结构零变更（只增不删）。

### Step 2 配置管理 admin API（1d）
- `server/service/admin/review/`：`service.go`＋`service.{page,create,update,delete}.go`；校验：关键词去重去空 ≤1000 条/每条 ≤100 字符、Action∈{1,2}、ScopeNodeCodes 合法 JSON 数组。
- `server/controller/admin/review/api.go`（bind→service→`bean.Response`）；`server/router/admin/review.go` `InitReview(g)`：`config/page|create|update|delete`，中间件 `Auth(jwt)+AuthAdmin`；在 `server/router/router.go:45-66` adminGroup 挂载区增 `admin.InitReview(adminGroup)`。写操作自动入现有审计。
- **验证**：校验规则单测；curl CRUD 全通；审计表可查；Code 可复制。

### Step 3 命中处置 open API（2d，核心）
- `server/configs/review.go`：`Review{RetentionDays,HitDedupSec}`＋`RetentionDaysOr()=30`/`HitDedupSecOr()=60`（范式 `server/configs/health.go:17-33`），挂入 configs 根结构。
- `server/router/middleware/review_code.go`：`ReviewCodeAuth()` 按 code 查启用配置（不存在/停用→401），per-code 限流，配置注入 context。
- `server/router/open/review.go` `InitReview(g)`：`GET config`、`POST hit`；`server/router/router.go:102` openGroup 挂载；`server/controller/open/review/api.go`。
- `server/service/open/review/service.config.go`：返回 keywords/action/version（UpdatedAt UnixNano）。
- `server/service/open/review/service.hit.go` 处置流水：归属反查（`GostClientHost.CustomDomain` 精确 → `DomainPrefix`+`GostNode.Domain` 基础域名拼接，`server/model/gost_node.go:27`）→ 节点范围过滤 → 60s 去重 → 写 hit（snippet ≤512B 脱敏）→ Action=2 且 Status=STATUS_NORMAL 时封禁事务（镜像 `server/service/admin/gost_client_host/service.ban.go`：Status/BanReason「内容审查命中：」+keyword≤500/`cache.SetTunnelBan`/`engine.ClientHostConfig(tx,code)`）→ `alert.DispatchPayload(review_hit, ALERT_TARGET_TUNNEL, ...)`。封禁事务失败→命中仍入库（Action 回落 1）＋告警。
- **验证**：单测覆盖归属/未归属不封禁/去重/范围过滤/封禁失败回落；集成模拟 POST hit→记录/封禁/告警；现有 ban/unban 回归绿。

### Step 4 网关镜像（2d，可与 Step5 并行）
- `proxy/configs/config.go` 增 `Review ReviewConfig \`yaml:"review"\``（enable/addr/sample-bytes/queue-size＋`*Or()` 默认 4096/4096）。
- 新增 `proxy/pkg/review/mirror.go`：有界队列＋TCP NDJSON 长连接写 goroutine＋指数退避重连（1s→30s）＋丢弃计数限频 warn＋recover 兜底；`Init/Update/Close`。
- `proxy/pkg/proxy/proxy.go` `newReverseProxy`：Rewrite 内包 `r.Out.Body`（capped TeeReader，读满 N 即停；GET 无 body 也发头事件），ModifyResponse 内包 `resp.Body`（101 跳过）；事件带 domain/remoteAddr。
- `proxy/bootstrap/server.go` InitServer 中启动 mirror；热更新处（`service.UpdateHttpProxy` 同处，watcher 触发）同步 `mirror.Update(cfg)`。
- **验证**：`go test ./...` 全绿；mock 监听器收样；kill 监听器转发正常＋丢弃计数；wrk 基准采样损耗 ≤5% 报告归档。

### Step 5 审查器模块（2d，可与 Step4 并行）
- 新顶层 `review/`：`go.mod`（module review，Go 版本对齐 proxy）、`main.go`、`cmd/root.go`（cobra：`-s/-code/-listen/-interval`）、`bootstrap/`、`configs/`。
- 内部组件：puller（周期 GET config，version 变化才重建匹配器；404/停用→停止匹配周期重试）、matcher（小写化子串循环，预留 Aho-Corasick 接口）、aggregator（domain+keyword 60s 窗口计数）、reporter（有界重试队列 POST hit，面板恢复补报）、NDJSON TCP server（-listen）。
- `review/.goreleaser.yaml`（参照 `proxy/.goreleaser.yaml`，二进制 review、压缩包前缀 `review_`）、`review/Dockerfile`；`.github/workflows/build.yml` 增 `review` job（复制 proxy job：workdir ./review、镜像 gostc-review）。
- **验证**：build/test；端到端 mock 镜像事件→面板入库 ≤5s；错误 -s/-code 非 0 退出；断面板→恢复补报；重启网关自动重连。

### Step 6 管理端前端（1.5d）
- `web/src/api/admin/review.js`（baseUrl `/v1/admin/review`）；`web/src/views/admin/review/config.vue`（CRUD 弹窗＋Code 复制＋封禁动作二次确认）、`hit.vue`（筛选＋脱敏片段＋隧道跳转＋解封复用现有弹窗模式）。
- `web/src/router/routers/admin.js` children 增「隧道审查」；`views/admin/alert` 事件选项增 `review_hit`。
- **验证**：`npm run build` 通过；手工 CRUD/复制/筛选/解封跳转全通。

### Step 7 保留清理（0.5d）
- `server/task/review.go` `reviewClean()`：删除早于 `RetentionDaysOr()` 的命中；`server/task/task.go` `bootstrap.TaskFunc` 内注册 `global.Cron.AddFunc("0 6 * * *", reviewClean)`（范式 :13-38）。
- **验证**：单测＋手工触发清理生效。

### Step 8 联调验收与发布（1.5d）
- 端到端：真实 host 隧道＋curl 含关键词请求→记录模式命中/告警；切封禁模式→隧道 Status=2、新连接拒绝；解封恢复。
- fail-open 演练（kill 审查器/断网/队列打满）＋性能基准＋隐私核查（DB 片段 ≤512B、磁盘无流量留存），对照 §7 门禁逐条勾验。
- 文档：`docs/product/部署与升级.md` 增审查部署节（网关 yaml 示例、审查器命令、内网/防火墙要求）；本 PRD §10 记录实施结果。
- **发布顺序**：面板（新表/API，向后兼容）→ 审查器 → 网关最后开 `review.enable`；**回滚＝关网关 yaml 开关**，无需回退面板。灰度参照 `一期灰度上线清单.md` 模式。

## 9. 风险与边界

- **加密载荷不可审**：客户端→网关 HTTPS 已 TLS 终结可审；但隧道内层若再加密（如内层 TLS/SSH）仍为密文——一期只承诺「明文可见段」，文档明示。
- **误报**：默认记录＋封禁显式开启＋解封申诉通道＋误封率指标反哺词库；关键词库由运营者维护。
- **伪造命中**：open API 凭 code 鉴权＋限流；封禁仅对「已归属＋配置 Action=2＋范围命中」隧道生效；部署文档要求镜像链路走内网。
- **协议覆盖**：一期采样 HTTP/1.x 请求/响应前缀；WS 帧、gRPC 长流仅首段；HTTP2 经 ReverseProxy 同样包 body 可采。边界写入产品文档。
- **性能回归**：feature flag＋基准门禁＋可回滚（关 yaml 即回退）。
- **二期依赖**：forward/proxy 审查需改 `github.com/SianHH/frp-package` 数据面（镜像钩子），风险与工作量另立 PRD 评估，不在本期承诺。

## 10. 实施记录

- 状态：**一期已实施**（分支 `feat/review`，2026-12-01 启动，2026-12-02 完成 Step0–8）。三 Go 模块 `go build ./...`＋`go test ./...` 全绿；web `npm run build` ✓ built。
- 交付文件（按模块）：
  - **server**：`model/system_review_config.go`、`model/system_review_hit.go`（＋`system_alert_rule.go` 增 `ALERT_EVENT_REVIEW_HIT`）；`bootstrap/persistence.go`＋`generate/main.go` 注册两新表（AutoMigrate 只增不删）；`configs/review.go`（RetentionDaysOr=30/HitDedupSecOr=60）＋`configs/config.go` Review 段；`service/admin/review/{service,service.config,service.hit}.go`＋`controller/admin/review/api.go`＋`router/admin/review.go`；`router/middleware/review_code.go`（code 鉴权＋300/min 限流）＋`service/open/review/service.hit.go`＋`controller/open/review/api.go`＋`router/open/review.go`；`task/review.go`（每日 06:00 清理）＋`task/task.go` 注册；`router/router.go` 挂载 admin/open。
  - **proxy**：`configs/config.go` Review 段（*Or=4096）；`pkg/review/mirror.go`（Event/Init/Update/Close/SetLogger/Enabled/SampleBytes/Enqueue）＋`pkg/proxy/sample.go`（cappedTee）；`pkg/proxy/proxy.go` rewriteFunc/modifyResponseFunc 采样插入；`bootstrap/server.go` 启动/释放＋`bootstrap/watcher.go` 热更。
  - **review**（新顶层模块，参照 proxy/）：`main.go`、`cmd/root.go`（-s/-code/-listen/-interval，单横线长参数兼容）、`configs`、`bootstrap`、`pkg/{matcher,puller,ndjson,aggregator,reporter}`（各带单测）；`.goreleaser.yaml`（archive `review_{{.Target}}`）、`Dockerfile`（amd64+arm64）；`.github/workflows/build.yml` 追加 review job。
  - **web**：`api/admin/review.js`；`views/admin/review/{config,hit}.vue`；`router/routers/admin.js`（AdminReview 父＋Config/Hit 子）；`views/admin/alert/index.vue` 增 `review_hit` 选项；i18n `zh.js`/`en.js` review 节。
- 测试：server 单测（normalizeKeywords/SanitizeSnippet/NormalizeDomain/scopeContains/validAction）＋**回归测试** `service/admin/review/service.config_db_test.go`（sqlite 内存库，验证零值落库）；proxy 9+13 测试（-count=3 稳定）；review 47 测试。
- **端到端冒烟通过**（隔离 sqlite 面板 127.0.0.1:18088＋审查器 listen 19530，夹具 node/host1(prefix site)/host2(custom.e2e.test)）：①归属反查——前缀+节点域名、自定义域名两条路径均正确解析到隧道；②记录模式 action=1 命中入库且隧道不被封禁；③封禁模式 action=2 命中→host2 `Status=2`/`BanReason="内容审查命中：badword"`，host1 不受影响；④管理端解封→host2 恢复 `Status=1`；⑤无效/停用编号→open config HTTP 401。
- **实施中发现并修复的缺陷**：停用配置不落库。根因——gorm-gen 的 `Save` 实为 upsert（`OnConflict{UpdateAll:true}.Create`），INSERT 省略「零值且带 default 标签」列，致 `enable=0`(default:1)/`is_default=0`/空 `description` 不写入。修复——`UpdateConfig` 改用 `UpdateSimple` 逐列显式写（零值生效）＋手动 `AllowEdit` 守卫（UpdateSimple 跳过钩子）；`CreateConfig` 对 `enable=0` 补写。已加回归测试覆盖。
- 与 PRD 的偏差（已确认接受）：①proxy 增 `review.SetLogger` 额外 API（避导入环）；②host ban 真实路径 `/api/v1/admin/gost/client/host/ban`（任务书字面 `gost_client_host` 有误，前端已按真实路径）；③`build.yml` publish job `needs` 未加 review（守「只追加」约束，发布编排后续单独处理）；④wrk≤5% 性能基准与 `-race`（无 gcc）未执行，列为发布前待补。
- 提交说明：工作区混有用户既有未提交重构（failover/node_group/dnsfollow/entryfollow 等），本次新增/改动无法干净分离，**未做 git commit**，改动以工作区文件形式交付，由用户决定提交粒度。

## 11. 接口契约（实施冻结，跨模块以此为准）

### 11.1 镜像事件（proxy → review，TCP 长连接 NDJSON，每行一个 JSON，无应答）
```json
{"domain":"a.example.com","direction":"req","method":"GET","path":"/x","statusCode":0,"snippet":"前缀文本","remoteAddr":"1.2.3.4:5678","gatewayId":"gw-1","ts":1730000000}
```
- `direction`：`req`/`resp`；`statusCode` 仅 resp 有值（req 填 0）；`snippet` ≤ sample-bytes，JSON 字符串（非法 UTF-8 字节按 Go encoding/json 规则替换，一期只承诺文本审查）；`ts` Unix 秒；`gatewayId` 网关标识（配置/主机名）。

### 11.2 开放接口（review → server，响应统一 bean.Response：`{"code":0}` / `{"code":0,"data":…}` / `{"code":1,"msg":"…"}`）
- `GET /api/v1/open/review/config?code=XXX` → `data:{"keywords":["k1","k2"],"action":1,"enable":1,"version":<UpdatedAt UnixNano>}`；code 不存在/停用 → HTTP 401 `{"code":1,"msg":"审查配置编号无效"}`。
- `POST /api/v1/open/review/hit`（code 可在 query 或 body）body：
```json
{"code":"配置编号","domain":"a.example.com","keyword":"k1","snippet":"≤512B","direction":"req","method":"GET","path":"/x","remoteAddr":"1.2.3.4:5678","gatewayId":"gw-1","ts":1730000000,"count":3}
```
→ `{"code":0}`；入库失败 `{"code":1,"msg":…}`（审查器重试）。

### 11.3 管理端接口（web → server，全 POST，Auth+AuthAdmin；分页参数 `{page,size}`，分页 data `{"list":[…],"total":N}`）
- `/api/v1/admin/review/config/page` `{page,size,name?,enable?}` → ConfigItem：`{code,name,keywords(换行分隔字符串),action,scopeNodeCodes([]string),isDefault,enable,description,createdAt}`
- `/api/v1/admin/review/config/create` `{name,keywords,action,scopeNodeCodes,isDefault,enable,description}` → `data:{"code":新编号}`
- `/api/v1/admin/review/config/update` `{code,name,keywords,action,scopeNodeCodes,isDefault,enable,description}`（全量覆盖）
- `/api/v1/admin/review/config/delete` `{code}`
- `/api/v1/admin/review/hit/page` `{page,size,domain?,keyword?,tunnelCode?,action?,start?,end?}`（start/end Unix 秒）→ HitItem：`{code,configCode,tunnelCode,userCode,account,nodeCode,domain,keyword,snippet,direction,method,path,remoteAddr,gatewayId,action,hitCount,lastHitAt,createdAt}`（时间格式 `2006-01-02 15:04:05`）

### 11.4 处置约定
- 封禁原因：`内容审查命中：<keyword>`（≤500 字符）。
- 告警：事件 `review_hit`，objectKind=`ALERT_TARGET_TUNNEL`(3)，payload `{domain,keyword,action,count}`。
- 服务层范式：`type service struct{}; var Service *service`（无状态 nil 接收者）；控制器 `var svr = service.Service`＋`bean.Response`。
