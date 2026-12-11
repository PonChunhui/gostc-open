# GOSTC frp 0.72 能力对齐与体验增强 · PRD

> 版本：v0.2 ｜ 状态：**复审通过，可排期**（2026-12-11 属主确认 §9.2–9.5；§9.1 未明示，按默认 60s 执行）｜ 2026-12-11
> 基线：`feat/frp-0.72` 分支（frp fork `PonChunhui/frp v0.72.1-pre`，上游 v0.72.0）
> 配套：[开发路线图](开发路线图.md) · [隧道稳定性优化分析](隧道稳定性优化分析.md) · [v0.1 评审意见](frp0.72能力补齐与体验增强-评审意见.md)（B/M/m 编号沿用）
> 上游依据：frp v0.66.0–v0.72.0 官方 Release Notes（https://github.com/fatedier/frp/releases）

## 0. v0.1 → v0.2 决策记录（2026-12-11 拍板）

| # | 决策点 | 结论 | 对本文的影响 |
|---|---|---|---|
| D1 | 评审流程 | 修订 v0.2 后再审 | 本版状态"待复审" |
| D2 | R2 enabled 停用改造 | **本期不做** | 移入 §5 暂缓项，保留设计要点备查 |
| D3 | R3 自更新 TLS 加固 | **本期不做**（属主明示） | 移入 §5；**已知安全风险显式接受**，见 §6 风险表 |
| D4 | R7 校验隔离方案 | 进程内互斥锁 + set/restore | R7 按此设计（B2 修正） |
| D5 | R1 证书前置（M1） | 仅联动校验 + 文档勘误，节点证书下发另立任务 | R1 范围收窄 |
| D6 | R6 连接历史保留期 | **7 天** | R6 清理任务与隐私声明按 7 天 |
| D7 | R8 SSE 实时推送 | **本期做** | R8 从 backlog 移入阶段 B |
| D8 | E1 VirtualNet 评估 | **暂缓** | 评估项全部暂缓，见 §5 |

评审阻塞项修正：**B1**（visitor 静态 ClientID 致多访客互斥）→ R1 改为 visitor 不注入 ClientID；**B2**（fork FromBytes 污染全局 featuregate）→ R7 改为跳过 SetFromMap + 进程内互斥校验。M2–M6 均已落入对应模块设计。

## 1. 背景与问题

frp 上游 v0.66–v0.72 引入大量新能力。本仓库已完成"frp 0.72 增强阶段 1–5"与路线图 P1–P8，**本期不重复建设**。

已完成（禁止重复立项）：ClientID 注入（托管 frpc）、节点级 wireProtocol v2 开关、节点 metricsServer + 平台抓取、数据面系统 CA 开关、Proxy Protocol、QoS（maxConn/connRate/ipSet）、配置热更新（`UpdateConfigSource`）+ 代理级状态上报、离线缓存回放、SSH 隧道网关、托管负载均衡组（TCP/HTTP/HTTPS）、健康检查表单、ACME 证书自动化 + 多网关推送 + 转移跟随、故障转移/入口跟随、推送重试/对账/期望态（稳定性分析 Phase 0–2）。

剩余缺口（v0.2 按评审证据修订）：

| # | 事实 | 位置（已核实） | 结论 |
|---|---|---|---|
| 1 | 托管 frpc 公共配置已注入 ClientID/WireProtocol/系统 CA | `server/service/engine/arpc.client.engine.go:633-648` | 托管侧已对齐 |
| 2 | visitor（私有隧道/P2P 访问端）公共配置只有 Token/地址/Protocol/Metas，无 WireProtocol/TLS | `server/service/public/frp/service.visitor.tunnel.go:27-41`、`service.visitor.p2p.go` | v2 节点的访客端仍走 v1 → **R1** |
| 3 | frps 对显式 ClientID 强制唯一：同 user 同 ClientID 不同 runID 的新登录被拒 | fork `server/registry/registry.go`（`enforceUnique := rawClientID != ""`）、`server/control.go:214` | **visitor 不得注入静态 ClientID**（多访客互斥，B1）；visitor 归因靠 metas |
| 4 | `healthCheck.maxFailed` 上游 v0.71.1 起为连续失败语义（成功清零），表单文案未同步 | fork 继承上游 | **R4** |
| 5 | 仅抓节点 frps `/metrics`；frpc 运行时不可观测；节点指标用全局替换 hack | `client/internal/service/metrics.go:28` | **R5** |
| 6 | 代理级状态已上报入库并经健康 API 透出 lastError，但无连接历史、无查询 API 与 UI | `client/internal/service/frpcmgr/frpcmgr.go`（StatusSnapshot）→ `server/repository/cache`（ClientProxyStatus）→ `task/health.go` | **R6** |
| 7 | 配置隧道纯文本下发无校验；fork `FromBytes` 内置校验但会写**全局** featuregate | `server/service/normal/frp_client_cfg/`；fork `package/frpc/core.go`、`pkg/policy/featuregate`（DefaultFeatureGates 进程级） | **R7**（必须隔离，B2） |
| 8 | 全站纯 HTTP 轮询（指标 5s/10s、日志 5s），web 侧无推送基础设施 | `web/src/views/{admin,normal}/metric/index.vue` | **R8**（本期做，D7） |
| 9 | 节点 frps Transport 仅注入 MaxPoolCount，无 TLS 证书 → frps 自签证书，`useSystemCa=true` 必然校验失败 | `server/service/engine/arpc.node.engine.go:83-85` | 既有 H 开关实际不可用；本期仅联动校验 + 勘误（D5），证书下发另立任务 |
| 10 | 自更新"检查宽松（`check.go:33` InsecureSkipVerify）、下载严格（`apply.go:21` 默认 Transport）"自相矛盾 | `client/internal/updater/` | 本期不做（D3），风险显式接受，见 §6 |
| 11 | 停用=remove_config，未用 frp `enabled`；但两条路径均为代理级热更新，数据面效果一致 | `service.enable.go:43-47`；fork `pkg/config/source/base_source.go:49` | 本期不做（D2），见 §5 |

## 2. 目标 · 硬约束 · 非目标

**本期目标**：
1. **对齐**：visitor 侧 WireProtocol/TLS 与托管侧一致（v2/AEAD/UDP 二进制编码收益覆盖访问端）。
2. **排障闭环**：连接历史时间线 + 代理级状态钻取 + 配置下发前校验——"排障不登内网机器"。
3. **可观测**：客户端/节点 frpc 运行时指标；指标/健康/日志 SSE 实时推送。
4. **语义对齐**：健康检查连续失败文案。

**硬约束**：
1. **向后兼容**：DB 只增不删（新表注册 `bootstrap/persistence.go` + `generate/main.go`）；旧客户端忽略新字段不受影响。
2. **不破坏既有可靠性链路**：推送重试/对账/期望态、热更新、离线缓存回放不回退。
3. **零新增信任面**：R5 指标仅本机监听经 agent 上报；R7 校验纯静态无副作用、不污染进程全局状态；R8 SSE 鉴权与属主过滤同既有 API。
4. **feature flag**：R5/R7 校验门禁/R8 均可配置关闭即回旧行为。
5. **复用 frp/fork API 必须附副作用说明**（全局状态/唯一性/连接生命周期）——v0.1 评审教训，纳入横切约定。

**非目标（本期不做，详见 §5）**：R2 enabled 停用改造、R3 自更新 TLS 加固、节点 frps 证书下发、VirtualNet/store/OIDC/frps API v2/QUIC BBR、i18n/PWA/legacy 表格化。

## 3. 阶段划分

| 阶段 | 模块 | 主题 | 量级 | 依赖 |
|---|---|---|---|---|
| **A** | R1、R4 | visitor 协议对齐 + 语义文案 | 约 1.5–2.5 人日 | 无 |
| **B** | R6 → R7 → R5 → R8 | 排障闭环 + 校验 + 运行时指标 + 实时推送（按用户价值排序） | 约 8–13 人日 | A 完成 |

## 4. 功能需求

### R1 visitor 侧协议对齐（server）

**背景**：事实表 #2/#3/#9。托管侧已注入 WireProtocol/TLS，visitor 缺失；v0.1 的静态 ClientID 方案经评审否决（B1）。
**用户故事**：作为用户，我在 v2 节点上使用私有隧道/P2P 访问端时自动获得 AEAD 控制通道加密与 UDP 二进制编码；多个访客可同时接入同一隧道。

**功能需求**：
- 从 `generateServerCommonCfg` 抽出公共注入函数（WireProtocol/TLS 两项），托管侧与 visitor 侧共用。
- `VisitorTunnel`/`VisitorP2P` 的 `ClientCommonConfig` 注入：
  - `Transport.WireProtocol = node.WireProtocol`（空值归一 v1，沿用节点侧逻辑）；
  - `Transport.TLS`：跟随全局 `DataPlaneTLS`/`DataPlaneTLSUseSystemCa`；
  - **不注入 ClientID**（B1 修正：留空时 frps 以 runID 兜底、不强制唯一；隧道归因继续靠 metas user/password）。
- **联动校验（D5/M1）**：`DataPlaneTLSUseSystemCa=true` 时，若目标节点未配置可信 TLS 证书则拒绝开启并明确报错（当前节点引擎无证书注入，等价于该开关联动锁定）；`docs/product/部署与升级.md` 与 features.md 补勘误说明。节点 frps 证书下发**另立任务**，不在本期。
- visitor 每 60s HTTP 重拉配置（既有 failover 机制）自动携带新字段，客户端零改动。

**接口与数据模型**：无 DB 变更；改 `service.visitor.tunnel.go`、`service.visitor.p2p.go` + 公共注入函数。

**验收**：
- v2 节点 + 新版访问端协商 v2（frps 日志/metrics 确认），SUDP 二进制编码生效；v1 节点回归不变。
- **同隧道双访客并发接入回归用例**（B1 防回归）。
- 单测：WireProtocol/TLS 注入 + 全局开关联动 + useSystemCa 联动校验；`go build ./... && go test` 全绿。

**失败处理与已知权衡（M6）**：托管侧固定 ClientID 在网络黑洞场景下，新登录（不同 runID）会被 frps 拒绝直至旧会话心跳超时（阶段 1 引入的既有 tradeoff，窗口上界≈已调短的 frps 心跳超时）；本期补"黑洞后重连"回归用例并在文档承认该窗口。visitor 不注入 ClientID，不受此影响。

### R4 健康检查连续失败语义对齐（web + docs）

**背景**：事实表 #4。上游 v0.71.1 起 `maxFailed` 指连续失败（探测成功即重新计数）。
**功能需求**：高级抽屉"最大失败次数"帮助文案改为"连续失败 N 次后摘除（探测成功即重新计数）"；zh/en i18n key 同步；`docs/features.md` 高级隧道配置节同步。
**验收**：文案/文档/i18n 三处一致；web 生产构建通过。量级：0.5 人日。

### R6 客户端连接历史与代理级状态（server + web）

**背景**：事实表 #6。状态数据链路已通，缺历史持久化、查询 API 与 UI。对标 frp 0.67 Dashboard 客户端连接历史。
**用户故事**：作为用户/管理员，打开客户端详情即可看到上线/掉线/重连时间线与每条隧道代理的 phase/错误/远端地址，排障不再翻日志。

**功能需求**：
- **事件落库**：frps Login/CloseProxy 插件钩子与客户端在线/离线变化写 `GostClientConnEvent`；**保留期 7 天（D6）**，清理任务复用 metric 保留期模式。
- **轻量表结构（M2 修正）**：不内嵌 `model.Base`（避免每事件 UUID 唯一索引与 AllowEdit/Del/Version 冗余），自增 Id + 业务字段 + `(client_code, ts)` 复合索引；时间统一 `ts`，不重复 CreatedAt。
- **去重/防抖（M3 修正）**：Login 按每隧道 frpc 实例触发、异常退避重启（1s×2）会产生事件风暴——按**状态迁移**记录（login→logout→login），同 client+event 60s 窗口聚合计数；异步有界队列满则丢弃计数（fail-open，不阻塞插件回调）。
- **查询 API**：`normal/gost/client/conn-history`（分页+时间范围）、`normal/gost/client/proxy-status`（读 `cache.ClientProxyStatus`，180s 新鲜度标记，过期标"陈旧"不误报 running）；**normal 强制属主过滤，admin 全站**（M3），沿用双轨惯例。
- **前端客户端详情抽屉**（用户端+管理端）：连接历史时间线（n-timeline）；代理级状态表（隧道名/phase/lastError/remoteAddr/新鲜度）；徽标区 ClientID（托管侧）/协议版本（本期展示节点配置值，真实协商值待 frps API 集成后替换）/版本/系统（复用既有卡片字段）。
- **健康监控钻取**：健康列表行展开显示 lastError 与连续失败计数；"已停用"态沿用。
- **隐私声明（M3/D6）**：remoteAddr（用户公网 IP）仅属主与管理员可见、保留 7 天、仅用于排障不做画像；写入 features.md 与接口文档。

**接口与数据模型**：
```go
// server/model/gost_client_conn_event.go（新增，轻量结构，不内嵌 Base）
type GostClientConnEvent struct {
    Id         int64  `gorm:"primaryKey;autoIncrement"`
    ClientCode string `gorm:"column:client_code;size:64;index:idx_client_ts,priority:1"`
    TunnelCode string `gorm:"column:tunnel_code;size:64;index"`
    Event      string `gorm:"column:event;size:32"`   // login|logout|proxy_start|proxy_stop|error
    Detail     string `gorm:"column:detail;size:500"`
    Count      int    `gorm:"column:count;default:1"` // 窗口聚合计数
    Ts         int64  `gorm:"column:ts;index:idx_client_ts,priority:2"`
}
```

**验收**：断连/重连 → 时间线 ≤5s 可见；代理 start error 详情抽屉直接可读；7 天清理生效；抖动隧道事件聚合不刷屏；属主越权查询被拒；插件回调耗时无回归（钩子压测）。
**失败处理**：落库失败仅记日志；队列满丢弃计数周期日志输出。

### R7 配置隧道下发前校验（server + web）

**背景**：事实表 #7。fork 校验能力可用但 `FromBytes` 会写全局 featuregate（B2），必须隔离。
**用户故事**：作为高级用户，粘贴 FRPC/FRPS 配置后点"校验"，立刻看到带行/列位置的错误，而不是下发后等客户端报错。

**功能需求**：
- 新端点 `normal/frp_client_cfg/verify`：入参 {type: frpc|frps, content}，返回 {ok, errors:[{line, column, field, message}]}。
- **进程内隔离校验（D4/B2 修正）**：直接 `LoadClientConfig`（**跳过 `featuregate.SetFromMap`**）+ `ValidateAllClientConfig`；因校验函数经全局 `Enabled()` 读 gates，用**进程级互斥锁**串行化，锁内按请求 featureGates set、校验后 restore（defer 保证恢复，restore 失败记错误日志并复位默认 gates）。面板进程不跑 frp 运行时，校验是全局 gates 唯一消费者，该方案安全。
- **端点加固（B2/m3）**：content ≤256KB；解析超时保护（超时返回"校验超时"）；按用户限流（复用既有限流中间件）。
- TOML 语法错误透出 parser 行/列（上游 0.68 行为）；INI 兼容路径同样校验；featureGates 开启的 VirtualNet 配置不误拒（0.71 语义）。
- 前端配置隧道编辑页增"校验"按钮 + 错误定位面板；可选门禁 `frp-cfg.verify-on-save`（默认关，仅提示；开启时校验失败阻断保存）。
- 校验纯静态、不执行配置、不改变下发链路。

**验收**：坏 TOML 返回行/列；合法配置通过；**并发校验后全局 gates 恢复原值（防污染回归用例）**；大小/超时/限流生效；表驱动单测覆盖 frpc/frps × TOML/INI × 合法/非法 × featureGates。
**失败处理**：校验器 panic recover 兜底返回"校验不可用"，不阻断保存（门禁开启时除外）。

### R5 frpc metricsServer 与客户端运行时指标（client + server + web）

**背景**：事实表 #5。只有节点 frps 指标；客户端进程健康不可观测；`metrics.go` 全局替换 hack 宜迁官方机制。
**用户故事**：作为管理员，在指标页看到客户端/节点内嵌 frpc 的运行时曲线，内存泄漏/goroutine 暴涨可提前告警。

**功能需求**：
- 客户端公共配置注入 `MetricsServer`（frp 0.72，`v1.ClientCommonConfig.MetricsServer` 已核实存在；**仅 127.0.0.1**，端口平台分配，0=关闭），Basic Auth 凭据随配置下发。
- **采集走 agent 本地抓取 → 随 60s report 上报**（payload.metrics），不对公网开新端口；平台解析复用 `parseFrpsMetrics` 管线，新增 `client_goroutines`、`client_mem_alloc`、`client_uptime`（命名随既有 metric 规范）。
- `metrics.go` 全局替换 hack 迁移到官方 aggregate/metricsServer 机制（随本模块清理）。
- 告警复用既有框架，新增可选事件 `client_runtime_abnormal`（阈值可配，默认关）。
- 前端：指标页增"客户端运行时"维度；客户端卡片/详情 healthz 徽标。
- 注明（m4）：metrics 凭据随配置落入客户端离线缓存 JSON（磁盘明文），与既有 secret 同级，不新增暴露面。

**接口与数据模型**：复用 `GostMetric`（originKind=2 客户端）；report payload 增字段（旧客户端无字段容错）；无新表。
**验收**：运行时曲线可见；`netstat` 确认 metrics 端口仅本机监听；旧客户端不受影响；hack 迁移后节点既有指标（active_connections/proxy_count）回归不丢。
**失败处理**：抓取失败仅记日志不影响 report 主体；payload 指标条数上限截断。

### R8 SSE 实时推送（server + web，D7 移入本期）

**背景**：事实表 #8。全站 5s/10s 轮询，实时性差且空转请求多。
**用户故事**：作为用户/管理员，指标曲线、健康状态、客户端日志准实时刷新，不再感知轮询间隔。

**功能需求**：
- 新 SSE 端点 `normal/sse/stream`（JWT 鉴权，**属主过滤同既有 API**；admin 全站版沿用双轨）：推送指标更新（对齐既有采集节奏）、健康状态变化、客户端日志新条目；连接级心跳注释帧防代理超时。
- 服务端每连接有界队列 + 独立写 goroutine，满则丢弃（fail-open）；连接数上限可配；`http.Flusher` 逐帧 flush。
- 前端 EventSource 封装（`web/src/utils/useSSE.js`）：指标/健康/日志三页接入；**断线自动重连，连续失败降级回既有轮询**（feature flag `sse.enable` 可整体关闭）。
- 范围诚实：仅单向推送，不做双向 WS；arpc（agent 通道）不动。

**验收**：指标/健康/日志端到端延迟 P95 ≤2s；断网恢复后自动重连或降级轮询，无白屏；鉴权/属主越权用例；服务端连接泄漏检查（断开即释放）。
**失败处理**：SSE 不可用透明降级轮询，用户无感。

## 5. 本期不做（决策留档，备后续重启）

| 项 | 决策 | 留档要点 | 重启条件 |
|---|---|---|---|
| **R2 enabled 停用改造** | D2 本期不做 | 评审证实收益为一致性改进而非消除重建抖动（两路径均热更新、enabled=false 同样关闭代理断连接，fork `base_source.go:49`）；若重启需先定：期望态策略（建议显式 enabled=false）、版本门控映射（frp-package 基于 0.66，旧版可能已支持，阈值需按发布核实）、visitor 停用行为（现 VisitorTunnel 不检查 Enable） | 启停路径出现正确性问题或运营强需求 |
| **R3 自更新 TLS 加固** | D3 本期不做（属主明示） | 现状 check 宽松/download 严格自相矛盾（自签面板检查成功下载必败）；MITM 风险由 SHA256+ed25519 部分兜底。**风险显式接受，见 §6** | 安全审计要求或发生更新通道安全事件；重启时统一两通道策略（默认严格+显式 opt-out） |
| 节点 frps 证书下发 | D5 另立任务 | useSystemCa 真正可用的前提；可复用 ACME/证书管理链路 | R1 联动校验上线后按需求排期 |
| E1 VirtualNet 站点互联 | D8 暂缓 | 上游实验性；TUN 权限/计费归因/审查边界需评估 | 明确客户需求 |
| E2 frps API v2 只读集成 | 暂缓 | R6 协议徽标真实协商值的数据源 | R6 落地后按需 |
| E3 store / OIDC | 暂缓 | store 与自研缓存回放重叠；OIDC 待企业需求 | 客户需求 |
| E4 QUIC BBR | 暂缓 | 官方 quic-go 无公开拥塞控制 API | 上游提供公开 API |
| i18n 补全 / PWA / legacy 表格化 | backlog | 路线图既有待办，维持 | 按容量排入 |

## 6. 兼容性与风险

| 风险 | 缓解/状态 |
|---|---|
| **R3 缓议的更新通道 MITM 面**（check 跳过证书校验） | **属主决策显式接受（D3）**；SHA256 强制 + ed25519 签名兜底；建议后续版本重启 R3；下载通道本就严格，自签面板"检查成功下载失败"的现状矛盾留档 |
| 托管侧固定 ClientID 黑洞重连窗口（M6，既有） | 窗口上界≈frps 心跳超时（阶段 1 已调短）；补回归用例 + 文档承认；visitor 不注入 ClientID 不受影响 |
| R1 visitor 开 TLS 后协商失败 | frps 默认兼容 TLS/非 TLS；useSystemCa 联动校验锁定（D5）；v1 节点回归用例；全局开关可回退 |
| R6 事件风暴/存储膨胀 | 状态迁移去重 + 60s 窗口聚合 + 有界队列丢弃计数 + 7 天清理（D6） |
| R6 隐私（用户公网 IP） | 仅属主+管理员可见、7 天保留、仅排障用途，文档明示 |
| R7 全局 featuregate 污染 | 跳过 SetFromMap + 互斥锁 set/restore + 防污染回归用例（B2/D4） |
| R7 解析 DoS | 256KB 上限 + 超时 + 限流 |
| R5 report payload 增大 | 指标条数上限 + 旧客户端无字段容错 |
| R8 SSE 连接占用/泄漏 | 连接数上限 + 有界队列 + 断开即释放 + 降级轮询 |
| R2/R3 缓议导致范围蔓延 | §5 留档 + 重启条件，本期严禁顺手实现 |

## 7. 成功度量（m5 修正）

| 模块 | 指标 | 目标 |
|---|---|---|
| R1 | v2 节点 visitor 协商成功率；双访客并发回归 | 100% 通过 |
| R4 | 健康检查语义相关工单 | 归零 |
| R6 | 排障类工单率（对比上线前 4 周基线）；断连→时间线可见延迟 | 工单率下降 ≥30%；≤5s |
| R7 | 配置错误下发前拦截率；配置类工单 | 拦截 ≥90%；工单下降 |
| R5 | 客户端内存/goroutine 异常发现时效 | 泄漏类问题 ≤5min 可见 |
| R8 | 指标/健康/日志端到端延迟 P95；降级触发率 | ≤2s；断网场景 100% 降级可用 |

## 8. 阶段门禁

- **阶段 A**：server `go build ./... && go test` 全绿；visitor v2 协商实测 + 双访客并发用例；useSystemCa 联动校验用例；web 构建通过；smoke.ps1 全过。
- **阶段 B**：连接历史 e2e（断连→时间线≤5s）+ 7 天清理 + 越权用例；verify 表驱动单测 + gates 防污染回归；运行时指标可见且端口仅本机监听；SSE 延迟/降级/泄漏验收；插件回调无性能回归；web 构建 + 人工验收。
- **发布**：沿用灰度发版（SystemClientVersion 通道/分桶）；DB 只增不删；feature flag 关闭即回旧行为；[部署与升级](部署与升级.md) 增补新配置段（sse/verify/metrics）与 useSystemCa 勘误。

## 9. 复审确认记录（2026-12-11）

1. R6 事件聚合窗口 60s 与事件类型枚举：**未明示，按默认执行**（实现期可调，调整需回写本节）。
2. R7 校验门禁 `verify-on-save` 默认关（仅提示）：✅ 接受。
3. R8 SSE 覆盖"指标/健康/日志"三页：✅ 范围足够。
4. R5 指标命名（client_goroutines/client_mem_alloc/client_uptime）与告警默认关：✅ 确认。
5. §5 缓议项重启条件表述：✅ 准确。

## 10. 参考

- frp Release Notes：[v0.66.0](https://github.com/fatedier/frp/releases/tag/v0.66.0) · [v0.67.0](https://github.com/fatedier/frp/releases/tag/v0.67.0) · [v0.68.0](https://github.com/fatedier/frp/releases/tag/v0.68.0) · [v0.69.0](https://github.com/fatedier/frp/releases/tag/v0.69.0) · [v0.69.1](https://github.com/fatedier/frp/releases/tag/v0.69.1) · [v0.70.0](https://github.com/fatedier/frp/releases/tag/v0.70.0) · [v0.71.0](https://github.com/fatedier/frp/releases/tag/v0.71.0) · [v0.71.1](https://github.com/fatedier/frp/releases/tag/v0.71.1) · [v0.72.0](https://github.com/fatedier/frp/releases/tag/v0.72.0)
- 本仓库：[开发路线图](开发路线图.md)、[隧道稳定性优化分析](隧道稳定性优化分析.md)、[v0.1 评审意见](frp0.72能力补齐与体验增强-评审意见.md)、frp 0.72 增强阶段 1–5 提交（b82065a/613e4e7/f358618/ef5c3dc/a1f8d13/f080cc7）、fork 移植说明（PonChunhui/frp@6090fce）。

## 11. 实施记录

### ✅ 阶段 A（R1 + R4，2026-12-11，分支 feat/frp-0.72）

**R1 visitor 协议对齐**：
- 新增 `server/service/common/frpwire/`：`ApplyWireTLS`（WireProtocol/TLS 共享注入，包注释含 frps ClientID 唯一性副作用说明）+ `ValidateUseSystemCa`（D5 联动校验）。
- `arpc.client.engine.go generateServerCommonCfg` 改用共享注入（行为不变，既有 engine 单测通过）；托管侧固定 ClientID 注释补充 B1 边界说明。
- `visitor.common.go` 新增 `visitorCommon` 纯函数（tunnel/p2p 共用，**不注入 ClientID**）；`service.visitor.tunnel.go`/`service.visitor.p2p.go` 接入（p2p 保留 NatHoleSTUNServer）。
- `bootstrap/config.go` 配置加载期调用 `ValidateUseSystemCa` fail-fast；`configs/config.go` 注释同步联动约束。
- 单测：`frpwire_test.go`（注入/空值/联动校验）、`service.visitor_test.go`（**B1 防回归：双访客配置一致且 ClientID 为空**、v2 注入、v1 回归、metas 归因）。

**R4 语义文案**：zh/en i18n 增 `healthCheckMaxFailedHint`；forward/host 高级抽屉 maxFailed 表单项增 feedback 提示；`docs/features.md` 健康检查条目更新为连续失败语义。

**文档勘误（D5）**：`docs/product/部署与升级.md` §2 增 data-plane-tls 配置块与 useSystemCa 勘误、§3 功能清单增 R1 行。

**验证**：server `go build ./...` + `go vet`（改动包）+ `go test ./...` 全绿（32 包 ok）；web 生产构建通过（新文案 zh/en 均入包）；`server/web/dist.zip` 已按惯例重打包（138 条目，正斜杠）。

**本地启动实测（2026-12-11，macOS，独立数据目录 /tmp/gostc-phaseA，seeder 演示数据 + 测试 auth 记录）**：
1. ✅ admin/admin 登录 code=0；HOME 200；嵌入面板含 R4 连续失败文案（zh）。
2. ✅ `visitorTunnel?key=demo-vkey`：common.clientid 为空（B1）、transport.wireprotocol=v2（节点 v2）、metas 归因保留；TLS enable=null 沿用 frp 默认、usesystemca=false。
3. ✅ `visitorP2P?key=demo-p2p`：同上。
4. ✅ 双访客两次拉取配置逐字节一致（配置层 B1 防回归）。
5. ✅ v1 回归：节点 wire_protocol 置空 → visitor wireprotocol 空（frp Complete 默认 v1）。
6. ✅ admin `gost/node/page`（token 头）回显 wireProtocol=v2。
7. ✅ useSystemCa 联动：配置 true → 启动 FATAL 拒绝（exit 1，报错含"证书下发尚未实现…请改为 false"）；恢复 false → 正常启动。

**待真实节点/客户端环境冒烟**（本机无 frps/frpc 运行实例）：
1. v2 节点 + 新版访问端协商 v2 确认（frps 日志/metrics）；
2. 同隧道双访客并发接入实测（配置层已验证）；
3. Windows 环境 `smoke.ps1` 全过。

**实测顺带发现的既有问题（2026-12-11 已修复并验证，属主批准纳入）**：
- ✅ **目录权限**：`server/bootstrap/config.go` 与 `proxy/bootstrap/config.go` `MkdirAll` 0666→0755。验证：全新目录不预创建 data 首启成功（data 自动创建 drwxr-xr-x，无 permission denied）。
- ✅ **visitor 错误响应（双侧修复）**：服务端控制器出错改返回非 200+JSON（banned→403，其余→404），服务层补 auth 缺失时的显式错误（原 `auth==nil && err==nil` 会返回零值配置）；客户端 `loadConfig` 新增 `readConfigResponse` 校验（非 200/空 body 报错，刷新路径保持旧配置）。验证：无效 key→404 JSON、封禁→403 JSON；客户端新增 `config_response_test.go` 5+2 用例全过。兼容性：旧客户端遇新服务端错误行为不劣化（JSON 被 YAML 解析为零值配置，与旧空 body 一致）；新客户端遇旧服务端空 body 显式报错（改进）。
- ✅ **seeder 补 GostAuth**：按健康类型→授权类型映射（两常量组值不同：PROXY 3↔4、TUNNEL 4↔3）为全部演示隧道创建随机凭据。验证：全新目录 seeder 后 visitor 接口无需手工补数据直接可用（8 条 auth，类型映射正确）。
- 回归：server `go test ./...` 32 包全绿；client `go test ./internal/...` 全绿（含 frpcmgr/visitor/updater/event）；proxy build+test 全绿。

### ✅ 配置隧道增强（R7 提前 + 应用错误可视化 + 编辑器升级，2026-12-11，属主批准计划）

**期1 · 下发前校验（R7）**：
- 新增 `server/service/common/cfgverify/`：frpc 走 `LoadClientConfig`+`ValidateAllClientConfig`、frps 走 `LoadServerConfig`+`ConfigValidator.ValidateServerConfig`；**禁用 fork FromBytes**（其 SetFromMap 污染全局 featuregate，B2），改进程级互斥锁内"精确快照请求将改动的 gates → set → validate → restore"。TOML 语法错误显式提取 go-toml DecodeError 行列（字节加载无格式提示，上游不自动附带）；内容 ≤256KB、10s 超时、panic recover；warnings（FRPS 端口/featureGates/INI 弃用）。
- 端点 `normal/frp/client/cfg/verify`（IpLimiter 限流）；`frp-cfg.verify-on-save` 门禁 flag（默认关，§9.2），开启时 Create/Update 校验失败阻断。
- web：`CfgVerify.vue` 校验按钮+错误/警告面板（create 页与编辑弹窗共用），i18n zh/en。
- 实现中发现并修正：`KnownFeatures()` 返回装饰字符串且跳过 GA 特性，不能用作快照键——改为只快照请求 featureGates 涉及的键。

**期2 · 应用错误可视化**：
- client `custom_cfg` 应用失败应答加 `apply_error: ` 前缀；server push worker 首试分类：永久性失败不重试/不入对账队列，落库归因+一次性 `cfg_apply_failed` 告警；传输层错误维持既有重试语义。
- schema 只增列：`FrpClientCfg.apply_error/apply_error_at/apply_error_tag`（query 已重生成）。**关键修正**：归因/清除用 `UpdateColumns` 跳过 gorm 自动 updated_at——否则 tag 漂移导致豁免失效+对账误判重推（单测抓出）。
- 期望态豁免（`expected.go`）+ 对账多余清理豁免（`reconcile.go` `ClientCfgApplyFailed`）：当前内容版本已归因失败的 cfg 不重推、不误删旧实例、不误报漂移；用户修改保存（tag 变化）自动恢复。推送成功清除归因。
- web：列表红色「应用失败」徽标+详情弹窗（错误全文/时间），page 回显；告警事件选项补 `cfg_apply_failed`/`push_failed`（normal+admin）。

**期3 · 编辑器升级**：
- `CfgEditor.vue`：CodeMirror 6（TOML/INI 自动识别高亮、行号、暗色跟随、校验错误行红色装饰+滚动定位）；5 个示例模板（`utils/cfgSamples.js`）；治理边界提示。新增依赖 codemirror/vue-codemirror/@codemirror/{state,view,language,legacy-modes,theme-one-dark}。

**验证**：
- 单测：cfgverify 表驱动（frpc/frps×TOML/INI×合法/非法×超限×featuregate 防污染含并发）；engine `isCfgApplyError`；task 期望态豁免/恢复；client 坏配置应用失败路径。server `go test ./...` 33 包全绿、client `go test ./internal/...` 全绿、web 生产构建通过、dist.zip 重打包（138 条目）。
- 本地冒烟（/tmp/gostc-phaseA）：坏 TOML verify 返回行 2 列 15；合法 frpc/frps 通过且 frps 带端口警告；featureGates 校验通过且不污染；门禁关坏配置可保存、门禁开坏配置被阻断（带行列消息）合法配置放行；page 回显 applyError 字段。
- 环境备注：本机系统代理（127.0.0.1:7897，TUN 模式）偶发拦截 loopback HTTP 导致 urllib 请求收到 SPA 兜底页，非应用缺陷；冒烟改用 http.client 直连后稳定。

**待真实客户端环境冒烟**：apply_error 全链路（真实 agent 应用坏配置→徽标/告警→修改保存→清除恢复）；单测已覆盖分类/豁免/清除逻辑。