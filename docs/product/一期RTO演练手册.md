# 一期 RTO 演练手册（节点故障秒级自愈）

> 配套：[一期PRD](节点故障秒级自愈一期PRD.md)、[部署与升级](部署与升级.md)、脚本 [`scripts/rto_drill.sh`](../../scripts/rto_drill.sh)。
> 目的：在真实多节点环境验证一期验收指标——**进程 kill <5s 检测、host/forward 新连接 <10s 恢复**，并覆盖静默死亡与推送丢失两条路径。单测已用探测 seam 覆盖决策逻辑，本手册补真实链路实测。

## 1. 演练拓扑与前置

最小拓扑：1 管理端 + 2 节点（主 P / 备 B）+ 1 内网客户端 + 1 探测机。

| 角色 | 要求 |
|---|---|
| 管理端 | `health.enable: true`；一期配置见下；到节点 httpPort/转发口网络可达 |
| 主节点 P | `gostc -s -addr <panel> -key <nodeKeyP>`，公网 IP_P |
| 备节点 B | `gostc -s -addr <panel> -key <nodeKeyB>`，公网 IP_B；与 P 同 `group_code` 或隧道显式 `backup_node_code=B` |
| 客户端 | `gostc -addr <panel> -key <clientKey>`，**已升级一期二进制**（心跳 5s/15s 才生效） |
| 探测机 | 能访问入口；装 bash4+/GNU date/curl |

管理端 `config.yaml` 演练推荐值（缩短周期便于观察，生产可放宽）：

```yaml
health:
  enable: true
  interval-sec: 10          # 周期扫描兜底（事件驱动为主）
  probe-timeout-sec: 3
  read-timeout-sec: 20
  heartbeat-interval-sec: 5
  heartbeat-timeout-sec: 15
failover:
  dns-follow: true          # host 演练开启，验证 A 记录跟随
  ready-timeout-sec: 8
  ready-poll-ms: 500
  push-reconcile-sec: 15    # 演练缩短，便于观察对账
```

隧道准备（面板创建，均 `failoverEnable=1`）：
- **forward**：TCP，远端口 `38080`（须在 P、B 端口池内且未被占用——`entryfollow` 同端口硬约束）。入口 = `IP_P:38080`。
- **host**：域名 `drill.example.com`，P/B `url_tpl` 一致（泛解析或 DNS 跟随）。入口 = 网关 `http://IP_P` + `Host: drill.example.com`。

> 备节点准入：B 的 `tunnel_limit` 须留有余量，否则 `pickBackup` 容量准入会跳过 B（FR5），演练前确认。

## 2. 指标定义与读数来源

| 指标 | 定义 | 读数来源 |
|---|---|---|
| **T_detect** | kill 时刻 → 管理端判定 P 离线/触发转移 | `gost_failover_log` 首条 `reason=failover` 的 `created_at`；或 `system_alert_logs` 的 `node_offline` 时间；或节点在线缓存翻转时刻 |
| **T_recover** | kill 时刻 → 经 B 的**新连接**首次成功 | `rto_drill.sh` 探测 CSV 中 kill 后首个 `ok=1` 时间戳 − kill 时间戳 |
| 就绪回滚 | 备未就绪时是否回滚而非半切换 | `gost_failover_log` `reason=readiness_timeout` + `failover_failed` 告警 |

kill 时间戳务必与 kill 命令**同一行**采集，避免人工误差：

```bash
# 进程 kill（瞬时 RST 路径）
date +%s%3N > /tmp/kill_ms; kill -9 "$(pgrep -f 'gostc -s .*nodeKeyP')"
# 或 systemd 托管：
date +%s%3N > /tmp/kill_ms; systemctl stop gostc-node-P
```

## 3. 场景 A：进程 kill（主路径，目标 T_detect<5s / T_recover<10s）

forward 为例（host 把 mode 换 http 并带 Host 头）：

```bash
# 终端1（探测机）：集成演练，先建基线再等 kill
bash scripts/rto_drill.sh kill-and-measure tcp 203.0.113.9:38080 /tmp/kill_ms
# 终端2（主节点 P）：看到「基线 OK」后执行 kill（同一行写时间戳）
date +%s%3N > /tmp/kill_ms; kill -9 "$(pgrep -f 'gostc -s .*nodeKeyP')"
```

`/tmp/kill_ms` 需探测机与节点机共享（同机演练直接可用）。**跨机推荐用脚本封装 `remote-kill`**：它 SSH 到主节点执行 kill，远端采集 kill 时刻，估算并校正两机时钟偏移后写入本机 `kill_file`，与 `kill-and-measure` 无缝衔接：

```bash
# 终端1（探测机）：集成演练，等待 /tmp/kill_ms 出现
bash scripts/rto_drill.sh kill-and-measure tcp 203.0.113.9:38080 /tmp/kill_ms

# 终端2（探测机）：看到「基线 OK」后，远程 kill 主节点（免密 ssh）
bash scripts/rto_drill.sh remote-kill root@nodeP kill9 'gostc -s .*nodeKeyP' /tmp/kill_ms
```

`remote-kill` 支持的 method（覆盖场景 A/B）：

| method | arg | 效果 | 恢复 |
|---|---|---|---|
| `kill9` | pgrep 模式 | `kill -9` 匹配进程（瞬时 RST，场景A） | 重启节点 |
| `systemd` | unit 名 | `systemctl stop <unit>`（场景A） | `systemctl start` |
| `stop` | pgrep 模式 | `kill -STOP` 冻结（静默死亡，场景B） | 脚本提示 `kill -CONT` |
| `netdrop` | 管理端 IP | `iptables OUTPUT DROP`（静默死亡，场景B） | 脚本提示 `iptables -D` |

> 时钟偏移：`remote-kill` 用一次轻量 ssh 往返中点估算 `offset=remote-local` 并把 kill 时刻校正到探测机时钟，减小跨机误差；**演练前建议两端 NTP 同步**。若偏移仍大，T_recover 会有系统性偏差，记录时注明。
> 免密：`ssh -o BatchMode=yes` 要求已配置密钥登录；`StrictHostKeyChecking=accept-new` 首次自动接受主机键。

预期输出 `T_recover_ms` ≤10000 判 PASS。host 场景：

```bash
bash scripts/rto_drill.sh kill-and-measure http http://203.0.113.9/ drill.example.com /tmp/kill_ms
```

> host 开启 `dns-follow` 时，入口域名 A 记录会改指 B；若探测机仍打 `IP_P` 则验证的是「网关路由跟随」，若打域名则验证「DNS 跟随」（受 TTL 影响，演练建议 TTL=60 并预留传播时间，或直接用 `--resolve` 锁定 B 验证数据面）。

## 4. 场景 B：静默死亡（心跳路径，目标 T_detect≈15–20s）

模拟节点宕机但不发 RST（断电/网络分区），验证 frpc 心跳 + arpc 读超时：

```bash
# 主节点 P：丢弃到管理端的出站包（模拟静默），不 kill 进程
date +%s%3N > /tmp/kill_ms
iptables -A OUTPUT -d <panel_ip> -j DROP
# 演练结束恢复：
iptables -D OUTPUT -d <panel_ip> -j DROP
```

或 `kill -STOP <pid>` 冻结进程（不再发心跳）。跨机直接用封装：`remote-kill root@nodeP netdrop <panel_ip> /tmp/kill_ms`（网络分区）或 `remote-kill root@nodeP stop 'gostc -s .*nodeKeyP' /tmp/kill_ms`（冻结），恢复命令脚本会提示。预期 T_detect 落在心跳超时(15s)/读超时(20s)量级，T_recover 相应顺延；此场景验证「调短心跳」相对旧 90s 的收益。

## 5. 场景 C：推送丢失对账（FR4）

验证离线期间丢失的推送会被周期对账补回：

```bash
# 1. 客户端在线时，临时阻断管理端→客户端推送通道（或重启客户端引擎使其短暂未注册）
# 2. 在面板对该客户端的隧道做一次配置变更（触发推送，此时静默 return 入队）
# 3. 恢复通道，等待 <= push-reconcile-sec（演练 15s）
# 4. 确认配置生效；查 push:pending:list 缓存应被清空
```

持续失败（节点长期离线）应在累计 5 次后产生一条 `push_failed` 告警且不重复（`system_alert_logs`）。

## 6. 场景 D：就绪门回滚（FR3，可选）

人为让备节点无法注册（如 B 的 frps 端口被占 / B 暂停），触发转移：
- 预期 `waitTunnelReady` 在 `ready-timeout-sec`(8s) 内未就绪 → 回滚到 P（`gost_failover_log` `reason=readiness_timeout`）+ `failover_failed` 告警；
- 隧道 `node_code` 保持 P，**不出现半切换**（网关/DNS 未跟随到 B）。

## 7. 记录模板

| 场景 | 隧道 | kill_ms | T_detect(ms) | T_recover(ms) | 判定 | 备注 |
|---|---|---|---|---|---|---|
| A 进程kill | forward | | | | | |
| A 进程kill | host | | | | | |
| B 静默死亡 | forward | | | | | |
| C 推送对账 | — | — | — | 补回耗时 | | |
| D 就绪回滚 | host | — | — | — | 回滚成功? | |

## 8. 未达标排查

- **T_recover 偏大**：检查就绪门轮询（`ready-poll-ms`）、备节点注册是否真就绪（`probeReady` regHint）、host DNS TTL 传播、`entryfollow` 同端口约束是否满足导致放弃转移。
- **T_detect 偏大（静默场景）**：确认客户端/节点**已升级一期二进制**（旧二进制仍 30s/90s 心跳）；`read-timeout-sec`/`heartbeat-timeout-sec` 是否下发。
- **未触发转移**：`health.enable` 是否 true、隧道 `failoverEnable=1`、B 是否在线且容量未满、是否在 5min 冷却期内（`failover:cooldown` 缓存）。
- **半切换/丢配置**：查 `push_failed` 告警与 `push:pending:list`；确认对账 cron 已注册（`push-reconcile-sec`）。
