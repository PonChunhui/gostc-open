# frp 0.72 能力对齐与体验增强 PRD · 评审意见

> 评审角色：产品 + 架构双视角 ｜ 评审对象：[PRD 草稿 v0.1](frp0.72能力补齐与体验增强-PRD.md) ｜ 2026-12-11
> 评审方法：文档审查 + 关键假设逐条对照源码验证（本仓库 + frp fork 模块缓存 `PonChunhui/frp@v0.72.1-0.20261210155659`）
> 结论：**修改后再审（有条件通过）**。2 项阻塞级设计缺陷必须修正；6 项重要问题需回应；优先级建议调整。

## 1. 总体评价

**做得好的**：
- 证据驱动：11 项缺口全部落到文件/行号，且明确"已完成禁止重复立项"清单，与路线图 P1–P8、稳定性分析 Phase 0–2 无撞车。
- 硬约束清晰：DB 只增不删、feature flag、旧客户端兼容、零新增信任面，符合仓库横切工程约定。
- 非目标诚实：VirtualNet 只评估不承诺 GA、store 不重做、不替换自研指标体系。
- 待评审决策列表把真正需要人拍板的点（期望态策略、门控阈值、保留期）显式暴露，而不是含糊带过。

**核心问题**：两处"复用上游/fork API 即可"的假设**未验证其副作用**，恰好都是阻塞级（B1/B2）。教训应写入工程约定：**复用 frp 函数前必须核实其全局状态副作用与唯一性约束**。

## 2. 阻塞级（必须修正后才能排期）

### B1 · R1 visitor 静态 ClientID 会导致多访客互斥拒绝 🔴

**PRD 原设计**：visitor 注入 `ClientID = 隧道Code + "_visitor"`。

**源码事实**（已验证）：
- frps 客户端注册表以 `{user}.{clientID}` 为键，**显式 ClientID 强制唯一**：`server/registry/registry.go` `RegisterWithControlID`——`enforceUnique := rawClientID != ""`，同键在线且 `RunID` 不同 → conflict。
- 冲突时**拒绝新登录**：`server/control.go:214` `"client_id [%s] for user [%s] is already online"`。
- 同一私有隧道的多个访客端共用同一凭据（同 user）、各自独立进程（不同 runID）。

**后果**：第二个访客登录被永久拒绝（只要第一个在线）。私有隧道"凭密钥多人接入"是产品文档明示的用法（docs/features.md），此设计直接破坏既有产品能力。托管侧 ClientID=隧道key 无此问题（每隧道单实例），但 visitor 是多对一。

**修正要求**（三选一，建议 a）：
a. visitor **不注入 ClientID**（留空 → frps 以 runID 兜底，不做唯一性强制）；隧道归因继续靠 metas user/password（既有）。
b. 注入 per-process 唯一后缀（如 `隧道Code_visitor_<随机>`），保留部分归因能力，但 frps 侧客户端列表会膨胀。
c. 仅单访客场景注入（产品语义变更，不建议）。
同步修正 R1 验收标准：增加"同隧道双访客并发接入"回归用例。

### B2 · R7 校验复用 fork `FromBytes` 会污染面板进程全局 feature gates 🔴

**PRD 原设计**：verify 端点走 fork `package/frpc.LoadClientConfig + ValidateAllClientConfig`，并提到"含 featureGates 解析"。

**源码事实**（已验证）：
- fork `package/frpc/core.go` `FromBytes` 内调用 `featuregate.SetFromMap(cfg.FeatureGates)`；
- `pkg/policy/featuregate`：`SetFromMap` 写入**进程级全局** `DefaultFeatureGates`；`ValidateAllClientConfig` 亦通过全局 `Enabled()` 读取 gates。

**后果**：用户在配置隧道里写任意 `featureGates`，点"校验"即改写面板进程全局特性开关；并发校验请求互相竞态。面板进程虽不跑 frp 运行时，但全局状态被用户输入污染属于不可接受的安全/稳定性缺陷。

**修正要求**（二选一）：
a. **子进程隔离校验**（建议）：`gostc verify -type frpc -f -` 短生命周期子进程执行加载+校验，面板只收 JSON 结果；天然隔离全局状态，顺带获得解析超时/资源上限控制。
b. 面板内直接 `LoadClientConfig`（**跳过 SetFromMap**）+ 全局互斥锁内 set/restore gates 后校验；需论证面板进程无其他 frp 全局状态消费者，并处理 restore 失败。
无论哪种，PRD 需补：内容大小上限（建议 ≤256KB）、解析超时、端点限流。

## 3. 重要问题（需回应/修订）

### M1 · R1 TLS 对齐缺前置条件：节点 frps 没有可信证书 🟠

已验证 `server/service/engine/arpc.node.engine.go:83-85` 节点 frps `Transport` 仅注入 `MaxPoolCount`，**无 TLS 证书配置** → frps 用自签证书。frp 的 `useSystemCa=true` 要求服务端证书能被系统 CA 验证，自签证书必然校验失败。
**这意味着既有 H 开关（data-plane-tls-use-system-ca）当前实际不可用**（默认 false 掩盖了问题），R1 把它扩到 visitor 会继承同一缺陷。
**要求**：R1 增加前置条件——节点 frps 证书下发（可复用证书管理/ACME 链路）或明确"useSystemCa 仅在节点配置可信证书后允许开启"的联动校验；PRD 风险表补"存量 H 开关不可用"的勘误。

### M2 · R6 事件表不应内嵌 model.Base 🟠

已验证 `server/model/base.go:23-31`：Base 含 `Code`（uuid + **uniqueIndex**）、`AllowEdit/AllowDel`、`Version`。高频事件表每行生成 UUID + 唯一索引 + 无意义的编辑/删除标记，写放大与存储浪费明显；且 PRD 的 `Ts` 与 Base.CreatedAt 冗余。
**要求**：改为轻量结构（Id 自增 + clientCode/tunnelCode/event/detail/ts + 必要索引），不注册 AllowEdit/Del 语义；保留期清理按 ts 索引删除。

### M3 · R6 事件量、去重与隐私 🟠

- Login 钩子按 **frpc 实例（=每隧道）** 触发；frpcmgr 异常退避重启（1s×2）意味着抖动隧道会产生事件风暴。异步有界队列"满则丢弃"不够：**需按状态迁移去重/防抖**（同 client+event 窗口聚合），否则时间线不可读且存储膨胀。
- `remoteAddr` 是用户公网 IP：PRD 需补隐私声明（仅属主与管理员可见、保留期 30 天、不用于画像），对齐审查 PRD 的隐私最小化原则。
- 查询 API 必须显式属主过滤（normal 只查自己，admin 全站），PRD 目前只写"双轨惯例"，需落到验收。

### M4 · R2 版本门控阈值是假设，不是事实 🟠

PRD 建议"gostc ≥2.0.14 / frp ≥0.66"。但 fork 移植说明明确 frp-package 基于 **frp 0.66.0**——即旧版 gostc（2.0.12/13 等使用 frp-package 的版本）**可能已支持 enabled**。
**要求**：按发布版本逐一核实内嵌 frp 版本后定门控阈值（可能显著低于 2.0.14），并在 PRD 附映射表；门控读取的 `cache.SetClientVersion`（server/router/rpc/frp.go:243）已存在，机制可行。

### M5 · R3 范围失实：下载通道本来就是严格的 🟠

已验证：`client/internal/updater/apply.go:21` `downloadClient` 用默认 Transport（**系统 CA 严格校验**）；仅 `check.go:33` 跳过校验。现状是"检查宽松、下载严格"的**自相矛盾**：自签面板检查更新成功、下载必然失败。
**要求**：R3 改写为"统一两通道 TLS 策略"（默认均严格 + 显式 opt-out 同时作用于 check/download），并把该不一致本身列为修复项；PRD 事实表 #4 措辞同步修正。

### M6 · 托管侧固定 ClientID 的黑洞重连窗口（既有行为，需承认权衡）🟠

网络黑洞（旧连接 frps 侧未感知断开）时，新实例 runID 不同 → 同 ClientID 登录被拒，直到 frps 心跳超时清理旧会话，期间隧道不可用。这是阶段 1 注入固定 ClientID 引入的既有 tradeoff（空 ClientID 时以 runID 为键则无此问题）。
**要求**：PRD 风险表承认该窗口（上界≈frps 心跳超时，阶段 1 已调短），补"黑洞后重连"回归用例；R1 修正后 visitor 不受影响（见 B1 方案 a）。

## 4. 次要问题与措辞修正

| # | 问题 | 修正 |
|---|---|---|
| m1 | **R2 收益夸大**：已验证停用/启用两条路径都走代理级热更新（frpcmgr Apply：Common 不变 → `UpdateConfigSource`，实例不重启）；且 `enabled=false` 在 `pkg/config/source/base_source.go:49` 被过滤出活跃集——**代理照样关闭、已有连接照样断开**，与 remove_config 的数据面效果一致 | 真实收益改为：配置保留、期望态/离线缓存语义统一、减少 NewProxy/CloseProxy 插件事件与健康态抖动、启停路径单一化。**建议 R2 从 P0 降为 P1**，或保留 P0 但重写收益论证 |
| m2 | R2 未定义 visitor 侧停用行为：已验证 `service.visitor.tunnel.go`/`service.visitor.p2p.go` **不检查 tunnel.Enable**，停用隧道的访客仍能拉到配置 | R2 补设计点：停用后 visitor 拉取返回错误（或 enabled=false visitor），并补用例 |
| m3 | R7 端点加固缺失 | 大小上限/超时/限流（见 B2）；校验失败不阻断下发的门禁语义保留 |
| m4 | R5 metrics 凭据随配置落入客户端离线缓存 JSON（磁盘明文） | 与既有 secret 同级，PRD 注明即可；60s 粒度对泄漏预警够用，告警默认关合理 |
| m5 | **缺产品成功度量** | 补北极星与分模块指标：排障类工单率（R6/R7）、启停生效 P95 延迟（R2）、故障发现 MTTD（R5/R6）、更新通道 MITM 演练通过（R3）、visitor v2 协商成功率（R1） |
| m6 | R8 SSE 量级低估：web 侧无任何推送基础设施，需新建服务端 SSE 端点+鉴权+断线降级 | 拆独立子任务单独估时，不与 i18n/PWA 混在一个"中"量级里 |

## 5. 产品视角结论

1. **问题真实性排序**（按用户价值/证据强度）：R3 安全（真实漏洞，最高优先）＞ R1 协议对齐（修正 B1/M1 后价值成立）＞ R6 排障闭环（数据链路已通，补 UI 即兑现，性价比最高）＞ R7 校验（高级用户工单直接相关）＞ R5 运行时可观测（运营价值，非用户痛点）＞ R2（收益重估后属一致性改进）＞ R8（体验债）。
2. **优先级调整建议**：阶段 A = R3 + R1（修正版）+ R4；R2 移入阶段 B 并重写收益；阶段 B 内部顺序 R6 → R7 → R5。
3. **范围控制良好**：非目标与评估项划分合理，E1 VirtualNet 走"评估→另立 PRD→灰度"符合文档先行惯例，维持。
4. **缺失项**：成功度量（m5）、隐私声明（M3）、R1 证书前置（M1）必须补入后再审。

## 6. 架构视角结论

1. 总体方向正确：复用既有 report/对账/告警/指标管线、agent 本地抓取不开新公网端口、feature flag 回退，均符合仓库架构惯例。
2. 两个阻塞项共性：**把上游 API 当纯函数用**。frp 的 ClientID 有唯一性语义、featuregate 是进程全局状态——复用前必须读实现。建议在横切工程约定中增加一条："引用 frp/fork 新 API 时，PRD 必须附该 API 的副作用说明（全局状态/唯一性/连接生命周期）"。
3. R6 事件链路（钩子→异步队列→落库→清理）方向对，但需补去重/防抖与轻量表结构（M2/M3），否则会成为第二个"指标恒 0"式的语义坑。
4. R2 与期望态对账的交互是全 PRD 最容易出回归的地方，决策 1（期望态策略）必须在实现前定案并配 e2e 用例，维持 PRD 现有要求。

## 7. 评审裁定

| 项 | 裁定 |
|---|---|
| PRD 整体 | **修改后再审**：修正 B1/B2，回应 M1–M6，补 m5 度量后可进入排期 |
| R3（TLS 加固） | 修正 M5 范围后**可立即排期**（安全项，不必等整体再审） |
| R1（visitor 对齐） | B1 方案 a + M1 前置条件落实后通过 |
| R2（enabled 停用） | 降级 P1，重写收益论证（m1/m2/M4）后再审 |
| R4（语义文案） | 通过，随阶段 A |
| R5/R6/R7 | 方向通过；R6 按 M2/M3 修订表结构与事件策略，R7 按 B2 改隔离校验 |
| R8 | 转 backlog，SSE 拆独立子任务 |
| E1–E4 | 维持"仅评估"，E1 立项与否待产品决策 |

> 附：本评审全部源码证据可在 frp fork 模块缓存（`~/go/pkg/mod/github.com/!pon!chunhui/frp@v0.72.1-0.20261210155659-f687fcb11d08`）与本仓库对应文件中复核；关键位置：`server/registry/registry.go`（唯一性）、`server/control.go:214`（拒绝登录）、`pkg/policy/featuregate`（全局 gates）、`pkg/config/source/base_source.go:49`（enabled 过滤）、`client/internal/updater/{check.go:33,apply.go:21}`、`server/model/base.go:23`、`server/service/engine/arpc.node.engine.go:83`。