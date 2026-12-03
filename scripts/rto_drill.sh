#!/usr/bin/env bash
# 一期「节点故障秒级自愈」RTO 演练脚本
# 配套文档：docs/product/一期RTO演练手册.md
#
# 用途：在真实多节点环境测量两类 RTO——
#   T_detect  节点宕机 → 管理端判定离线/触发故障转移 的时间
#   T_recover 节点宕机 → 经备节点「新连接」首次成功 的时间（用户视角恢复）
#
# 依赖：bash4+、GNU date（date +%s%3N 毫秒）、curl；TCP 探测用 /dev/tcp。
# 仅在演练/灰度环境使用，勿对生产节点直接 kill。
set -euo pipefail

now_ms() { date +%s%3N; }

usage() {
  cat <<'EOF'
用法:
  rto_drill.sh probe <tcp|http> <target> [host_header] [interval_ms] [outfile]
      持续探测入口，写 CSV: epoch_ms,ok(1/0),detail
      tcp  target=IP:PORT          例: 203.0.113.9:38080
      http target=http://IP:PORT/path  host_header=隧道域名（经网关 Host 路由）
      interval_ms 默认 200；outfile 默认 rto_probe.csv

  rto_drill.sh analyze <csv> <kill_epoch_ms> [recover_timeout_ms]
      从 CSV 计算 T_recover = kill 之后首次 ok=1 的时间 - kill_epoch_ms
      recover_timeout_ms 默认 30000；超时未恢复则报 FAIL

  rto_drill.sh kill-and-measure <tcp|http> <target> <kill_epoch_ms_file> [host_header]
      集成演练：先建立基线，读取 kill 时间戳文件（由 kill 步骤写入），
      持续探测直到恢复或超时，直接打印 T_recover。

  rto_drill.sh remote-kill <ssh_target> <method> <arg> [kill_epoch_ms_file]
      跨机 SSH 远程 kill 主节点，并把 kill 时刻（校正到本机时钟）写入 kill_file，
      供 kill-and-measure / analyze 使用。ssh_target=user@host。
      method:
        kill9    <pgrep_pattern>   kill -9 匹配进程（瞬时 RST，场景A）
        stop     <pgrep_pattern>   kill -STOP 冻结进程（静默死亡，场景B）
        systemd  <unit>            systemctl stop <unit>（场景A）
        netdrop  <panel_ip>        iptables OUTPUT DROP 到管理端（静默死亡，场景B）
      例:
        rto_drill.sh remote-kill root@nodeP kill9 'gostc -s .*nodeKeyP' /tmp/kill_ms
        rto_drill.sh remote-kill root@nodeP systemd gostc-node-P /tmp/kill_ms
      注：跨机时钟偏移用一次 ssh 往返中点估算并校正；建议两端先 NTP 同步以减小误差。
EOF
}

# 单次探测：成功返回 0 并 echo detail；失败返回 1
probe_once() {
  local mode="$1" target="$2" host_header="${3:-}"
  case "$mode" in
    tcp)
      local ip="${target%%:*}" port="${target##*:}"
      if timeout 2 bash -c "echo > /dev/tcp/${ip}/${port}" 2>/dev/null; then
        echo "tcp_connect_ok"; return 0
      fi
      echo "tcp_connect_fail"; return 1
      ;;
    http)
      local code
      if [[ -n "$host_header" ]]; then
        code=$(curl -s -o /dev/null -m 3 -w '%{http_code}' -H "Host: ${host_header}" "$target" 2>/dev/null || echo 000)
      else
        code=$(curl -s -o /dev/null -m 3 -w '%{http_code}' "$target" 2>/dev/null || echo 000)
      fi
      # 2xx/3xx 视为后端可达；frp 自身 404 页/5xx/000 视为未恢复
      if [[ "$code" =~ ^[23] ]]; then echo "http_${code}"; return 0; fi
      echo "http_${code}"; return 1
      ;;
    *) echo "bad_mode"; return 1 ;;
  esac
}

cmd_probe() {
  local mode="$1" target="$2" host_header="${3:-}" interval_ms="${4:-200}" out="${5:-rto_probe.csv}"
  echo "epoch_ms,ok,detail" > "$out"
  echo "[probe] mode=$mode target=$target host=${host_header:-<none>} interval=${interval_ms}ms -> $out (Ctrl-C 停止)"
  local sleep_s
  sleep_s=$(awk "BEGIN{printf \"%.3f\", ${interval_ms}/1000}")
  while true; do
    local t ok detail
    t=$(now_ms)
    if detail=$(probe_once "$mode" "$target" "$host_header"); then ok=1; else ok=0; fi
    echo "${t},${ok},${detail}" >> "$out"
    sleep "$sleep_s"
  done
}

cmd_analyze() {
  local csv="$1" kill_ms="$2" timeout_ms="${3:-30000}"
  [[ -f "$csv" ]] || { echo "csv 不存在: $csv" >&2; exit 2; }
  # kill 之后首次 ok=1
  local first_ok
  first_ok=$(awk -F, -v k="$kill_ms" 'NR>1 && $2==1 && $1>=k {print $1; exit}' "$csv")
  if [[ -z "$first_ok" ]]; then
    echo "T_recover=FAIL (kill 后 ${timeout_ms}ms 内无成功新连接)"
    exit 1
  fi
  local rto=$(( first_ok - kill_ms ))
  echo "kill_epoch_ms=${kill_ms}"
  echo "first_ok_epoch_ms=${first_ok}"
  echo "T_recover_ms=${rto}"
  if (( rto <= 10000 )); then echo "判定: PASS (host/forward 新连接恢复 <=10s 目标)";
  else echo "判定: WARN (>10s，检查就绪门/探测周期/DNS TTL)"; fi
  if (( rto > timeout_ms )); then echo "判定: FAIL (超过 recover_timeout)"; exit 1; fi
}

cmd_kill_and_measure() {
  local mode="$1" target="$2" kill_file="$3" host_header="${4:-}"
  local timeout_ms=30000 interval_ms=200
  echo "[1/3] 建立基线（连续 5 次成功才继续）..."
  local streak=0
  while (( streak < 5 )); do
    if probe_once "$mode" "$target" "$host_header" >/dev/null; then streak=$((streak+1)); else streak=0; fi
    sleep 0.2
  done
  echo "      基线 OK。请在另一终端 kill 主节点，并把 kill 时刻毫秒写入: $kill_file"
  echo "      例: date +%s%3N > $kill_file   （与 kill 命令同一行执行）"
  echo "[2/3] 等待 kill 时间戳文件..."
  while [[ ! -s "$kill_file" ]]; do sleep 0.1; done
  local kill_ms; kill_ms=$(tr -dc '0-9' < "$kill_file")
  echo "      kill_epoch_ms=${kill_ms}"
  echo "[3/3] 持续探测直到恢复或 ${timeout_ms}ms 超时..."
  local start; start=$(now_ms)
  while true; do
    local t; t=$(now_ms)
    if probe_once "$mode" "$target" "$host_header" >/dev/null; then
      local rto=$(( t - kill_ms ))
      echo "T_recover_ms=${rto}"
      if (( rto <= 10000 )); then echo "判定: PASS (<=10s)"; else echo "判定: WARN (>10s)"; fi
      return 0
    fi
    if (( t - start > timeout_ms )); then echo "T_recover=FAIL (超时未恢复)"; return 1; fi
    sleep 0.2
  done
}

# 跨机 SSH 远程 kill：在远端采集 kill 时刻，校正到本机时钟后写入 kill_file。
# 时钟偏移估算：单独一次轻量 ssh 往返，offset ≈ remote_now - (local_before+local_after)/2。
cmd_remote_kill() {
  local target="$1" method="$2" arg="$3" kill_file="${4:-/tmp/kill_ms}"
  local ssh_opts=(-o BatchMode=yes -o ConnectTimeout=8 -o StrictHostKeyChecking=accept-new)

  # 1) 估算时钟偏移（轻量往返，不含 kill 延迟）
  local lb remote_now la offset
  lb=$(now_ms)
  remote_now=$(ssh "${ssh_opts[@]}" "$target" 'date +%s%3N' 2>/dev/null) || {
    echo "ssh 连接失败: $target（检查免密/网络）" >&2; exit 2; }
  la=$(now_ms)
  remote_now=$(echo "$remote_now" | tr -dc '0-9')
  offset=$(( remote_now - (lb + la) / 2 ))
  echo "[remote-kill] target=$target method=$method arg=$arg"
  echo "             估算时钟偏移 offset=${offset}ms（remote-local，建议两端 NTP 同步）"

  # 2) 远端执行 kill，同一行采集 kill 时刻（远端时钟）
  local remote_cmd remote_kill_ms
  # 排除远端 shell 自身/父进程（pgrep -f 会匹配到含 pattern 的 ssh 命令行），避免误杀/冻结导致 ssh 挂起
  case "$method" in
    kill9)
      remote_cmd="date +%s%3N; for p in \$(pgrep -f \"${arg}\"); do if [ \"\$p\" != \"\$\$\" ] && [ \"\$p\" != \"\$PPID\" ]; then kill -9 \"\$p\"; fi; done" ;;
    stop)
      remote_cmd="date +%s%3N; for p in \$(pgrep -f \"${arg}\"); do if [ \"\$p\" != \"\$\$\" ] && [ \"\$p\" != \"\$PPID\" ]; then kill -STOP \"\$p\"; fi; done" ;;
    systemd)
      remote_cmd="date +%s%3N; systemctl stop \"${arg}\"" ;;
    netdrop)
      remote_cmd="date +%s%3N; iptables -A OUTPUT -d ${arg} -j DROP" ;;
    *) echo "未知 method: $method" >&2; usage; exit 2 ;;
  esac
  local kill_out
  kill_out=$(ssh "${ssh_opts[@]}" "$target" "$remote_cmd" 2>/dev/null || true)
  remote_kill_ms=$(printf '%s\n' "$kill_out" | sed -n '1p' | tr -dc '0-9')
  if [[ -z "$remote_kill_ms" ]]; then
    echo "远端 kill 未返回时间戳（检查 pattern/unit/权限）" >&2; exit 1
  fi

  # 3) 校正到本机时钟并写入 kill_file
  local local_kill_ms=$(( remote_kill_ms - offset ))
  echo "$local_kill_ms" > "$kill_file"
  echo "             remote_kill_ms=${remote_kill_ms} -> local_kill_ms=${local_kill_ms} 写入 ${kill_file}"
  if [[ "$method" == "netdrop" ]]; then
    echo "             恢复: ssh $target 'iptables -D OUTPUT -d ${arg} -j DROP'"
  elif [[ "$method" == "stop" ]]; then
    echo "             恢复: ssh $target 'kill -CONT \$(pgrep -f \"${arg}\")'"
  fi
}

main() {
  local sub="${1:-}"; shift || true
  case "$sub" in
    probe) cmd_probe "$@" ;;
    analyze) cmd_analyze "$@" ;;
    kill-and-measure) cmd_kill_and_measure "$@" ;;
    remote-kill) cmd_remote_kill "$@" ;;
    *) usage; exit 2 ;;
  esac
}
main "$@"
