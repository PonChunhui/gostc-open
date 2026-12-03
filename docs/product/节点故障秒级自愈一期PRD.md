# 节点故障秒级自愈（一期）PRD

> 版本：v1.0 ｜ 状态：已实施（server/client/proxy 编译＋单测通过）
> 范围：**仅一期**。二期（双活注册＋稳定入口）、三期（数据面自治＋P2P fork）已明确不做。
> 关联：`docs/product/故障转移场景与入口跟随.md`、`docs/product/开发路线图.md`（P5/P7）、`docs/product/部署与升级.md`

## 1. 背景与问题

GOSTC 的节点（公网 frps＋网关）是隧道数据面入口。节点宕机后，现有故障转移链路存在四类瓶颈，综合恢复时间（RTO）最坏可达 1–2 分钟，且过程不可靠：

| 环节 | 现状 | 代码位置 | 问题 |
| --- | --- | --- | --- |
| 故障检测 | arpc 读超时硬编码 50s；failoverScan 周期 30s | `server/router/rpc/frp.go:40`、`server/task/task.go:23` | 静默死亡发现慢；离线后还要等下一个扫描周期 |
| 切换执行 | 异步重推备节点配置后**立即**改网关路由/DNS，无就绪确认、无回滚 | `server/task/failover.go:105-174` | 入口可能指向尚未注册就绪的备节点（半切换）；失败无回滚 |
| 配置推送 | 引擎未注册/未运行时静默 `return`；异步 `utils.Retry(5,5s)` 耗尽仅日志 | `server/service/engine/cmd.client.go`、`cmd.node.go`、`arpc.node.engine.go:133-191` | 配置丢失无兜底、无告警，运维不可见 |
| 备节点选择 | 仅查在线，无容量准入 | `server/task/failover.go:184-195` | 转移可能压垮备节点，引发连锁故障 |

此外 arpc keepalive 被注释（`client/internal/service/impl.node.go:81`、`impl.client.go:79`），frpc 心跳沿用内核默认 30s/90s（`frp-package pkg/config/v1/client.go:152-153`），进一步拉长静默死亡检测下限。

## 2. 目标

把节点故障的**检测压到秒级、切换由事件即时驱动、切换过程可靠可回滚、配置推送可自愈可观测**，使 host/forward 新连接恢复进入 10 秒量级。

硬约束：**零 frp fork、零 DB schema 变更、零外部 LB/DNS/VIP 依赖、默认配置向后兼容**。

### 非目标（一期不做）
- 不解决 forward 入口 IP 变化（仍靠 `node_failover` webhook 的 `newEntry` ＋调用方重连）。
- 不做双活注册、稳定入口（VIP/云 LB/健康检查 DNS）、管理端多实例自治、P2P fork。
- 已建立 TCP 长连接穿过死节点仍会断（物理边界），靠应用层自动重连。

## 3. 功能需求

### FR1 快速故障检测
- 启用 arpc keepalive（取消 `impl.node.go:81`、`impl.client.go:79` 注释）。
- arpc `ReadTimeout` 由硬编码 50s 改为可配置（`frp.go:40` 服务端、`impl.node.go:82`/`impl.client.go:80` 客户端），默认收紧到 20s。
- frpc 心跳调短：`generateServerCommonCfg`（`server/service/engine/arpc.client.engine.go:593-612`）注入 `HeartbeatInterval`/`HeartbeatTimeout`，默认 5s/15s，可配置。
- 验收：进程 kill 瞬时感知；静默死亡 <5s 发现。

### FR2 事件驱动即时转移
- 新增 `global.FailoverTrigger func()`（仿 `global/global.go:20-23 HealthProbeTrigger`，避免导入环）。
- task 包注入 ＋ 防抖调度 `ScheduleFailover`（仿 `health.go:81-91 ScheduleHealthProbe`，2s 内多次合并）。
- 节点 `HandleDisconnected`（`frp.go:44-52`）判定离线时触发 `global.FailoverTrigger()`。
- `failoverScan` 增加触发执行路径，与 30s cron 并存、防抖去重。
- 验收：节点离线后不等扫描周期，秒级启动转移。

### FR3 可靠切换（make-before-break ＋ 就绪确认 ＋ 回滚）
- 重排 `doSwitch`（`failover.go:105-174`）：
  1. `switchTunnelNode` 重推备节点配置；
  2. **就绪门**（host/forward）：轮询备节点注册就绪（复用 `probeHTTP`/`probeTCP` ground truth，`health.go:218-261`），超时阈值可配；
  3. 就绪后才执行网关跟随（`NodeAddDomain`/`NodeRemoveDomain`）与 DNS 跟随；
  4. 未就绪/超时 → 回滚（`switchTunnelNode` 回主节点＋重推）＋写 `readiness_timeout` 历史＋告警，**不半切换**。
- proxy/tunnel/p2p 无探测手段，沿用即时切换（不做就绪门），文档注明。
- 验收：备节点未就绪不切入口；超时回滚＋告警。

### FR4 配置推送可靠化（对账 ＋ 告警）
- `cmd.client.go`/`cmd.node.go` 静默 `return` 与异步重试耗尽改为入对账队列 ＋ 发新告警事件 `push_failed`。
- 新增周期对账任务（重推未确认配置）＋ 节点/客户端重连时全量对账。
- 验收：推送丢失在对账周期内自愈；重试耗尽有 `push_failed` 告警。

### FR5 备节点容量准入
- `pickBackup`（`failover.go:184-195`）增加容量校验，复用 `node_load.VerifyTunnelLimit`（`server/service/common/node_load/node_load.go:67-76`）；不满足跳过该候选选下一个。
- 验收：备节点容量不足时不转移至该节点。

## 4. 非功能需求
- 全部新增行为配置化、有默认值；默认配置向后兼容，存量隧道零改造即受益。
- 无 frp fork、无 DB schema 变更、无外部设施依赖。
- 可观测：复用 `node_offline`/`node_failover`/`tunnel_down` 告警 ＋ 新增 `push_failed` ＋ `GostFailoverLog` 历史（新增 `readiness_timeout` 原因）。
- 可测试：扩展 `server/task/failover_test.go`，附故障注入演练矩阵。

## 5. 配置项（新增）

`health` 段（`server/configs/health.go`）：
| key | 默认 | 说明 |
| --- | --- | --- |
| `read-timeout-sec` | 20 | arpc 读超时（服务端＋客户端），越小检测越快 |
| `heartbeat-interval-sec` | 5 | 下发 frpc 心跳间隔 |
| `heartbeat-timeout-sec` | 15 | 下发 frpc 心跳超时 |

`failover` 段（`server/configs/failover.go`）：
| key | 默认 | 说明 |
| --- | --- | --- |
| `ready-timeout-sec` | 8 | 备节点注册就绪等待上限，超时回滚 |
| `ready-poll-ms` | 500 | 就绪轮询间隔 |
| `push-reconcile-sec` | 60 | 推送对账周期 |

## 6. 验收标准
- 节点 kill 后 <5s 检测、host/forward 新连接 <10s 恢复（实测）。
- 备节点未就绪不切入口；就绪超时回滚＋告警，无半切换。
- 推送丢失在对账周期内自愈；重试耗尽有 `push_failed` 告警。
- 备节点容量不足时不转移至该节点（选下一候选或告警）。
- 默认配置向后兼容；现有单测＋新增用例通过；故障注入演练通过。

## 7. 功能优势与好处
1. **RTO 分钟级→秒级**：检测 <5s ＋ 事件驱动即时转移 ＋ 就绪切换，新连接恢复 10s 量级。
2. **切换更可靠**：make-before-break ＋ 就绪确认 ＋ 回滚，消除半切换/抖动/入口指向死节点。
3. **消除静默失败**：推送对账 ＋ 失败告警，配置丢失自愈且可观测。
4. **防雪崩**：备节点容量准入，避免转移压垮备节点造成连锁宕机。
5. **零长期负担**：无 fork/无外部依赖/无 schema 变更，易回滚、易维护、低风险。
6. **复用现有骨架**：failover/health/trigger 模式已存在，改动局部、回归成本低。
7. **平滑升级**：默认配置向后兼容，存量隧道零改造即受益。

## 8. 实施步骤（文件级）
- **Step 0** PRD 落盘（本文件）＋更新 `docs/product/部署与升级.md` 配置示例。
- **Step 1** 配置项：`server/configs/health.go`、`server/configs/failover.go` 新增字段＋默认值兜底。
- **Step 2** 检测加速：`impl.node.go:81`/`impl.client.go:79` keepalive；`frp.go:40` ReadTimeout 读配置；客户端 `impl.node.go:82`/`impl.client.go:80` 同步；`arpc.client.engine.go:593-612` 注入心跳。
- **Step 3** 事件驱动：`global/global.go` FailoverTrigger；`task.go` 注入＋ScheduleFailover；`frp.go:44` HandleDisconnected 触发；failoverScan 触发路径。
- **Step 4** 可靠切换：重排 `failover.go doSwitch`，新增就绪轮询＋超时回滚。
- **Step 5** 推送对账：`cmd.client.go`/`cmd.node.go` 失败入队；新增对账队列＋`server/task/reconcile.go`；alert 新增 `push_failed`。
- **Step 6** 容量准入：`pickBackup` 增 `node_load.VerifyTunnelLimit` 校验。
- **Step 7** 测试：扩展 `failover_test.go`；故障注入演练（kill 节点/面板重启/备节点满/推送丢失）。
- **Step 8** 验收：编译/单测/RTO 实测/文档收尾。

## 9. 风险与边界
- 就绪门仅覆盖 host/forward（可探测）；proxy/tunnel/p2p 沿用即时切换。
- 就绪轮询串行执行，大规模同时转移时延会叠加（一期可接受，后续可并发化）。
- 回滚到离线主节点时隧道仍处中断态，由告警暴露，冷却期防重试风暴。
- TCP 长连接必断为物理边界，不在一期解决范围。

## 10. 实施记录（落地代码与测试）

### 新增/改动文件
- 配置：`server/configs/health.go`（ReadTimeoutSec/HeartbeatIntervalSec/HeartbeatTimeoutSec＋`*Or()` 默认 20/5/15）、`server/configs/failover.go`（ReadyTimeoutSec/ReadyPollMs/PushReconcileSec＋`*Or()` 默认 8/500/60）。
- 检测加速：`client/internal/service/impl.node.go`、`impl.client.go` 启用 `Keepalive(15s)`＋`SetReadTimeout(20s)`；`server/router/rpc/frp.go` 服务端 ReadTimeout 读配置；`server/service/engine/arpc.client.engine.go generateServerCommonCfg` 在 `Transport` 内注入 `HeartbeatInterval`/`HeartbeatTimeout`/`TCPMuxKeepaliveInterval`（tcpmux 开启时应用层心跳默认禁用，故同步调短 tcpmux keepalive）。
- 事件驱动：`server/global/global.go` 增 `FailoverTrigger`；`server/task/task.go` 注入 `ScheduleFailover`；`server/task/failover.go` 增 `ScheduleFailover`（2s 防抖）＋`failoverRunMu.TryLock()` 去重；`frp.go HandleDisconnected` 按 `kind=="node"` 触发，reg 时打 `kind` 标记。
- 可靠切换：`failover.go doSwitch` 改返回 `bool`，新增 `waitTunnelReady`（host/forward 轮询 `probeReady` seam，超时回滚）；新增 `probeReady` 包级变量（生产复用 probeHTTP/probeTCP，测试可注入）；model 增 `FAILOVER_REASON_READINESS_TIMEOUT`、`ALERT_EVENT_FAILOVER_FAILED`。
- 推送对账：`server/repository/cache/push_reconcile.go`（单 JSON 列表键＋互斥锁队列：EnqueuePush/ListPushPending/RemovePushPending/BumpPushAttempts/MarkPushAlerted）；`server/service/engine/push_retry.go retryPush`（重试耗尽入队）；`cmd.client.go`/`cmd.node.go` 静默 return 入队；`arpc.client.engine.go`/`arpc.node.engine.go` 全部 `go utils.Retry` 改 `retryPush`；`server/service/engine/interface.go` 增 `ClientEngineReady`/`NodeEngineReady`；`server/task/reconcile.go`（周期对账＋`notePushFailure` 阈值告警＋`reconcileNodeGateway` 重推 host 路由）；`task.go` 注册 cron；model 增 `ALERT_EVENT_PUSH_FAILED`，`service.rule.go validEvent` 放行两新事件。
- 容量准入：`failover.go pickBackup` 显式备节点与分组候选均过 `node_load.VerifyTunnelLimit`，分组用 `node_select.PickByStrategy`。

### 测试覆盖（`server/task/`）
- 既有：`TestPickBackup`/`TestPickBackupGroupAllOffline`/`TestFailoverCooldown`/`TestFailoverE2E`/`TestFailoverPrefixDomainStable`（注入 `probeReady=就绪` 适配就绪门）。
- 新增 `failover_phase1_test.go`：`TestFailoverReadinessRollback`（FR3 未就绪回滚＋历史＋告警）、`TestPickBackupCapacityAdmission`（FR5 满额备节点跳过）、`TestPushReconcileQueue`（FR4 队列幂等/出队/累加/标记）、`TestReconcilePushesOfflineAlert`（FR4 离线达阈值发 push_failed 且不重复）。

### 验收结果
- `server`/`client`/`proxy` `go build ./...` 通过；`go vet` 改动包无告警。
- CI 等价单测全绿：`go test ./pkg/... ./repository/cache/... ./service/common/... ./task/... ./controller/public/client_version/...`（server）、`./pkg/proxy/...`（proxy）。
- RTO 实测（kill 节点 <5s 检测、host/forward 新连接 <10s 恢复）需在真实多节点环境演练，单测以故障注入 seam 覆盖决策路径。