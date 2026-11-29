#!/usr/bin/env bash
# publish-release.sh — 把 GitHub Release 的安装包同步到 Gitee 发行版，并上报管理端发布接口。
#
# 由 .github/workflows/build.yml 的 publish job 调用（ubuntu-latest）。
# 逻辑全部版本化在本仓库；GitHub Release 为事实源，Gitee 仅作下载镜像，管理端据 manifest upsert。
#
# 必需环境变量：
#   TAG              发布标签（如 v2.0.13 / v2.0.14-rc1）
#   GITEE_TOKEN      Gitee 私人令牌（附件读写）
#   GOSTC_API_KEY    管理端开放接口 API Key（对应基础配置 apiKey）
#   GOSTC_API_URL    管理端基址（如 https://gostc.shop，无尾斜杠）
#   GH_TOKEN         GitHub 令牌（gh release download/view 用；Actions 传 secrets.GITHUB_TOKEN）
#   GITHUB_REPOSITORY  GitHub 仓库 owner/repo（Actions 自动注入）
#
# 可选环境变量（本地调试）：
#   MAP_FILE         映射文件路径（默认 scripts/release-map.json）
#   ASSET_DIR        资产目录（默认 ./release-assets）
#   SKIP_DOWNLOAD=1  跳过 gh 下载，直接用 ASSET_DIR 中已有文件
#   DRY_RUN=1        只组装并打印 manifest，不上传 Gitee、不上报管理端
#   DMG_WAIT_SECONDS 覆盖 macOS dmg 轮询等待秒数
#   GH_PROXY         GitHub 下载镜像前缀（如 https://gh-proxy.com），国内 runner 用；留空直连
#
# 依赖：bash、jq、curl、tar、unzip、sha256sum（ubuntu-latest 均预装；国内 self-hosted runner 需装 jq/unzip）。
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
MAP_FILE="${MAP_FILE:-$SCRIPT_DIR/release-map.json}"
ASSET_DIR="${ASSET_DIR:-$PWD/release-assets}"
GITEE_API="https://gitee.com/api/v5"
GOSTC_API_URL="${GOSTC_API_URL:-}"
GOSTC_API_URL="${GOSTC_API_URL%/}"

log()  { printf '%s\n' "$*" >&2; }
die()  { printf '错误: %s\n' "$*" >&2; exit 1; }

[ -f "$MAP_FILE" ] || die "映射文件不存在: $MAP_FILE"
command -v jq   >/dev/null || die "缺少 jq"
command -v curl >/dev/null || die "缺少 curl"

GITEE_REPO="$(jq -r '.giteeRepo' "$MAP_FILE")"
MAX_BYTES="$(jq -r '.maxAttachmentBytes // 104857600' "$MAP_FILE")"
DMG_WAIT="${DMG_WAIT_SECONDS:-$(jq -r '.dmgWaitSeconds // 600' "$MAP_FILE")}"

# ---- 通道判定：tag 含 beta/rc 视为 beta，否则 stable ----
channel_of() {
  case "$1" in
    *beta*|*rc*) printf 'beta' ;;
    *)           printf 'stable' ;;
  esac
}

# ---- Gitee：查/建发行版，返回 release id ----
gitee_release_id() {
  local tag="$1" resp id
  if resp="$(curl -fsS --connect-timeout 20 --max-time 60 "$GITEE_API/repos/$GITEE_REPO/releases/tags/$tag?access_token=$GITEE_TOKEN" 2>/dev/null)"; then
    id="$(printf '%s' "$resp" | jq -r '.id // empty')"
    if [ -n "$id" ]; then printf '%s' "$id"; return 0; fi
  fi
  log "Gitee 无 $tag 发行版，创建…"
  jq -n --arg t "$tag" --arg b "$RELEASE_NOTE" --arg k "$GITEE_TOKEN" \
        '{access_token:$k, tag_name:$t, name:$t, body:$b, target_commitish:"main"}' \
    | curl -fsS --connect-timeout 20 --max-time 90 -X POST "$GITEE_API/repos/$GITEE_REPO/releases" \
        -H 'Content-Type: application/json' --data-binary @- \
    | jq -r '.id'
}

# ---- Gitee：先上传新附件成功后再删同名旧附件（上传失败不删旧，避免下载链接中断；3 次重试）----
gitee_upload() {
  local release_id="$1" file="$2" name="$3" attempt resp new_id oid
  # Windows(Git Bash) 下原生 curl 不识别 MSYS /tmp 路径，转成 Windows 路径；Linux CI 无 cygpath 保持原样。
  local file_arg="$file"
  if command -v cygpath >/dev/null 2>&1; then file_arg="$(cygpath -w "$file")"; fi
  log "上传 $name 到 Gitee…"
  resp=""
  for attempt in 1 2 3; do
    if resp="$(curl -fsS --connect-timeout 30 --max-time 300 -X POST "$GITEE_API/repos/$GITEE_REPO/releases/$release_id/attach_files" \
        -F "access_token=$GITEE_TOKEN" -F "file=@$file_arg;filename=$name")"; then
      break
    fi
    resp=""
    log "上传 $name 第 $attempt 次失败，5s 后重试…"
    sleep 5
  done
  [ -n "$resp" ] || return 1
  new_id="$(printf '%s' "$resp" | jq -r '.id // empty' | tr -d '\r')"
  # 上传成功后清理同名旧附件（保留刚上传的 new_id），Gitee 允许同名附件故可安全先传后删。
  if [ -n "$new_id" ]; then
    while IFS= read -r oid; do
      [ -n "$oid" ] || continue
      log "删除同名旧附件 $name (id=$oid)"
      curl -fsS --connect-timeout 20 --max-time 60 -X DELETE "$GITEE_API/repos/$GITEE_REPO/releases/$release_id/attach_files/$oid?access_token=$GITEE_TOKEN" >/dev/null || true
    done < <(curl -fsS --connect-timeout 20 --max-time 60 "$GITEE_API/repos/$GITEE_REPO/releases/$release_id/attach_files?access_token=$GITEE_TOKEN" \
      | jq -r --arg n "$name" --argjson nid "$new_id" '.[]? | select(.name==$n and .id!=$nid) | .id' | tr -d '\r')
  fi
  return 0
}

# ---- 从归档解出指定二进制；裸文件直接复制 ----
extract_binary() {
  local asset="$1" want="$2" out="$3" tmp found
  if [ -z "$want" ]; then
    cp "$asset" "$out"
    return 0
  fi
  tmp="$(mktemp -d)"
  case "$asset" in
    *.zip)    unzip -oq "$asset" -d "$tmp" ;;
    *.tar.gz) tar -xzf "$asset" -C "$tmp" ;;
    *)        die "未知归档类型: $asset" ;;
  esac
  found="$(find "$tmp" -type f -name "$want" | head -1)"
  [ -n "$found" ] || { rm -rf "$tmp"; die "$asset 中未找到 $want"; }
  cp "$found" "$out"
  rm -rf "$tmp"
}

# ============================ 主流程 ============================
[ -n "${TAG:-}" ] || die "缺少 TAG"
CHANNEL="$(channel_of "$TAG")"

# 未配置 Gitee 令牌时优雅跳过（配置 secrets 后重跑本 job 即可），避免拖红整条流水线。
if [ "${DRY_RUN:-0}" != "1" ] && [ -z "${GITEE_TOKEN:-}" ]; then
  log "未配置 GITEE_TOKEN，跳过发布同步。"
  exit 0
fi

mkdir -p "$ASSET_DIR"
shopt -s nullglob

# ---- 下载 GitHub Release 资产（仅映射所需，避免拉取全部 24 目标归档）----
# 清单经 api.github.com 获取（国内可达）；二进制经 GH_PROXY 镜像下载（github.com 直连在国内不可达）。
# GH_PROXY 形如 https://gh-proxy.com（前缀拼完整 github.com URL）；留空则直连（GitHub 托管 runner 用）。
GH_PROXY="${GH_PROXY:-}"; if [ -n "$GH_PROXY" ]; then GH_PROXY="${GH_PROXY%/}/"; fi
release_meta=""
fetch_meta() {
  curl -fsS --connect-timeout 20 --max-time 60 \
    -H "Authorization: Bearer ${GH_TOKEN:-}" -H 'Accept: application/vnd.github+json' \
    "https://api.github.com/repos/$GITHUB_REPOSITORY/releases/tags/$TAG"
}
# 按资产名下载（browser_download_url 前拼镜像）；公共仓库资产无需鉴权，令牌只发给 api.github.com。
download_asset() {
  local aname="$1" url esize
  url="$(printf '%s' "$release_meta" | jq -r --arg n "$aname" '.assets[]? | select(.name==$n) | .browser_download_url' | head -1 | tr -d '\r')"
  [ -n "$url" ] || return 1
  esize="$(printf '%s' "$release_meta" | jq -r --arg n "$aname" '.assets[]? | select(.name==$n) | .size' | head -1 | tr -d '\r')"
  # 已完整下载则跳过（重跑/断点续传友好，避免对完整文件续传触发 416）
  if [ -n "$esize" ] && [ -f "$ASSET_DIR/$aname" ] && [ "$(stat -c %s "$ASSET_DIR/$aname" 2>/dev/null)" = "$esize" ]; then
    return 0
  fi
  # -C - 断点续传：慢镜像超时后重试可接着下；--max-time 600 容纳大资产（GUI 约 38MB）
  curl -fsSL -C - --connect-timeout 20 --max-time 600 -o "$ASSET_DIR/$aname" "${GH_PROXY}${url}"
}
if [ "${SKIP_DOWNLOAD:-0}" != "1" ]; then
  : "${GITHUB_REPOSITORY:?缺少 GITHUB_REPOSITORY}"
  log "获取 $GITHUB_REPOSITORY@$TAG 资产清单…"
  for attempt in 1 2 3; do
    if release_meta="$(fetch_meta)"; then break; fi
    [ "$attempt" = 3 ] && die "获取 GitHub 发布清单失败"
    log "获取清单失败，10s 后重试…"; sleep 10
  done
  RELEASE_NOTE="$(printf '%s' "$release_meta" | jq -r '.body // ""')"
  log "下载映射资产（镜像: ${GH_PROXY:-直连}）…"
  while IFS= read -r pat; do
    [ -n "$pat" ] || continue
    matched=0
    while IFS= read -r aname; do
      [ -n "$aname" ] || continue
      case "$aname" in
        $pat)
          for attempt in 1 2 3; do
            if download_asset "$aname"; then matched=1; log "已下载 $aname"; break; fi
            log "下载 $aname 第 $attempt 次失败，5s 后重试…"; sleep 5
          done
          ;;
      esac
    done < <(printf '%s' "$release_meta" | jq -r '.assets[].name' | tr -d '\r')
    if [ "$matched" = 0 ] && [[ "$pat" != *'*'* ]]; then
      die "Release 中缺少必需资产: $pat"
    fi
  done < <(jq -r '.items[].asset' "$MAP_FILE" | tr -d '\r')
else
  RELEASE_NOTE="${RELEASE_NOTE:-}"
  log "SKIP_DOWNLOAD=1，使用本地资产目录 $ASSET_DIR"
fi

# ---- macOS dmg 由独立 workflow 产出，轮询等待（超时则跳过并告警）----
dmg_pat="$(jq -r '.items[] | select(.asset | test("\\*")) | .asset' "$MAP_FILE" | head -1 | tr -d '\r')"
if [ -n "$dmg_pat" ]; then
  dmg_matches=( "$ASSET_DIR"/$dmg_pat )
  if [ ${#dmg_matches[@]} -eq 0 ] && [ "${SKIP_DOWNLOAD:-0}" != "1" ]; then
    log "等待 macOS dmg（最多 ${DMG_WAIT}s）…"
    waited=0
    while [ "$waited" -lt "$DMG_WAIT" ]; do
      sleep 30; waited=$((waited + 30))
      release_meta="$(fetch_meta || printf '%s' "$release_meta")"
      while IFS= read -r aname; do
        [ -n "$aname" ] || continue
        case "$aname" in $dmg_pat) download_asset "$aname" && break ;; esac
      done < <(printf '%s' "$release_meta" | jq -r '.assets[].name' | tr -d '\r')
      dmg_matches=( "$ASSET_DIR"/$dmg_pat )
      [ ${#dmg_matches[@]} -gt 0 ] && break
    done
    dmg_matches=( "$ASSET_DIR"/$dmg_pat )
    if [ ${#dmg_matches[@]} -eq 0 ]; then
      log "警告: ${DMG_WAIT}s 内未等到 macOS dmg，先发布其余安装包；可重跑本 job 补齐。"
    fi
  fi
fi

# ---- Gitee 发行版（DRY_RUN 跳过）----
RELEASE_ID=""
if [ "${DRY_RUN:-0}" != "1" ]; then
  : "${GITEE_TOKEN:?缺少 GITEE_TOKEN}"
  RELEASE_ID="$(gitee_release_id "$TAG")"
  [ -n "$RELEASE_ID" ] || die "无法获取/创建 Gitee 发行版"
  log "Gitee 发行版 id=$RELEASE_ID"
fi

# ---- 逐条处理映射：解包→重命名→sha256→上传→累计 manifest ----
STAGE_DIR="$(mktemp -d)"
trap 'rm -rf "$STAGE_DIR"' EXIT
manifest_items='[]'
ITEM_COUNT="$(jq '.items | length' "$MAP_FILE")"
processed=0
for ((i = 0; i < ITEM_COUNT; i++)); do
  asset_pat="$(jq -r ".items[$i].asset" "$MAP_FILE")"
  extract="$(jq -r ".items[$i].extract" "$MAP_FILE")"
  name="$(jq -r ".items[$i].name" "$MAP_FILE")"
  platform="$(jq -r ".items[$i].platform" "$MAP_FILE")"
  arch="$(jq -r ".items[$i].arch" "$MAP_FILE")"
  cv="$(jq -r ".items[$i].cvEnable" "$MAP_FILE")"
  desc="$(jq -r ".items[$i].desc" "$MAP_FILE")"

  matches=( "$ASSET_DIR"/$asset_pat )
  if [ ${#matches[@]} -eq 0 ]; then
    if [[ "$asset_pat" == *'*'* ]]; then
      log "跳过缺失的可选资产: $asset_pat"
      continue
    fi
    die "缺少必需资产: $asset_pat"
  fi
  asset="${matches[0]}"

  out="$STAGE_DIR/$name"
  extract_binary "$asset" "$extract" "$out"
  size="$(wc -c < "$out" | tr -d ' ')"
  sha="$(sha256sum "$out" | awk '{print $1}')"
  if [ "$size" -gt "$MAX_BYTES" ]; then
    die "$name 大小 $size 超过 Gitee 单附件上限 $MAX_BYTES"
  fi
  url="https://gitee.com/$GITEE_REPO/releases/download/$TAG/$name"

  if [ "${DRY_RUN:-0}" != "1" ]; then
    gitee_upload "$RELEASE_ID" "$out" "$name" || die "上传 $name 到 Gitee 失败"
    log "已上传 $name（$size 字节）"
  fi

  manifest_items="$(jq -c \
    --arg name "$name" --arg url "$url" --argjson size "$size" \
    --arg sha "$sha" --arg desc "$desc" --argjson cv "$cv" \
    --arg platform "$platform" --arg arch "$arch" \
    '. + [{name:$name, url:$url, size:$size, sha256:$sha, desc:$desc, cvEnable:$cv, platform:$platform, arch:$arch}]' \
    <<<"$manifest_items")"
  processed=$((processed + 1))
done

[ "$processed" -gt 0 ] || die "没有任何可发布的资产"

manifest="$(jq -n --arg tag "$TAG" --arg version "$TAG" --arg channel "$CHANNEL" \
  --arg note "$RELEASE_NOTE" --argjson items "$manifest_items" \
  '{tag:$tag, version:$version, channel:$channel, releaseNote:$note, items:$items}')"

if [ "${DRY_RUN:-0}" = "1" ]; then
  log "DRY_RUN：manifest 如下（未上传/未上报）"
  printf '%s\n' "$manifest" | jq .
  exit 0
fi

# ---- 上报管理端：先 preview 再 publish ----
: "${GOSTC_API_KEY:?缺少 GOSTC_API_KEY}"
: "${GOSTC_API_URL:?缺少 GOSTC_API_URL}"
api_post() {
  # 经 stdin 传 body（--data-binary @-），避免 Windows 原生 curl 把 -d 参数按 GBK 转码导致中文乱码。
  printf '%s' "$2" | curl -fsS --connect-timeout 20 --max-time 120 -X POST "$GOSTC_API_URL$1" -H "key: $GOSTC_API_KEY" -H 'Content-Type: application/json' --data-binary @-
}
log "预演发布…"
preview_resp="$(api_post /api/v1/open/release/preview "$manifest")" || die "preview 请求失败"
printf '%s\n' "$preview_resp" | jq -e '.code == 0' >/dev/null || die "preview 失败: $preview_resp"
log "预演结果: $(printf '%s' "$preview_resp" | jq -c '.data')"

log "正式上报发布…"
publish_resp="$(api_post /api/v1/open/release/publish "$manifest")" || die "publish 请求失败"
printf '%s\n' "$publish_resp" | jq -e '.code == 0' >/dev/null || die "publish 失败: $publish_resp"
log "发布完成: $(printf '%s' "$publish_resp" | jq -c '.data')"
log "Gitee 发行版: https://gitee.com/$GITEE_REPO/releases/tag/$TAG"
