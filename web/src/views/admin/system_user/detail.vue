<script setup>
import {computed, h, onBeforeMount, ref} from "vue";
import {useRoute} from "vue-router";
import router from "../../../router/index.js";
import {apiAdminSystemUserDetail} from "../../../api/admin/system_user.js";
import {apiAdminGostClientList} from "../../../api/admin/gost_client.js";
import {flowFormat} from "../../../utils/flow.js";
import {NButton} from "naive-ui";

const route = useRoute()
const userCode = route.query.code || ''

const state = ref({
  loading: false,
  clientsLoading: false,
  error: '',
  detail: null,
  clients: [],
})

const loadDetail = async () => {
  try {
    state.value.loading = true
    const res = await apiAdminSystemUserDetail({code: userCode})
    state.value.detail = res.data
    state.value.error = ''
  } catch (e) {
    state.value.detail = null
    state.value.error = e?.message || '获取用户详情失败'
  } finally {
    state.value.loading = false
  }
}

const loadClients = async () => {
  try {
    state.value.clientsLoading = true
    const res = await apiAdminGostClientList({userCode})
    state.value.clients = res.data || []
  } catch (e) {
    state.value.clients = []
  } finally {
    state.value.clientsLoading = false
  }
}

const refresh = () => {
  loadDetail()
  loadClients()
}

const back = () => {
  router.back()
}

const openLogger = (row) => {
  router.push({name: 'AdminGostClientLogger', query: {clientCode: row.code}})
}

const d = computed(() => state.value.detail || {})
const quota = computed(() => d.value.quota || {})

const initial = computed(() => (d.value.account || 'U').trim().charAt(0).toUpperCase())
const banned = computed(() => d.value.status === 2)

// 配额文案与列表页配额弹窗一致：-1=继承会员套餐，0=不限制，>0=显式上限。
const limitText = (v) => {
  if (v === -1) return '继承会员套餐'
  if (v === 0 || v === undefined || v === null) return '不限'
  return String(v)
}
const trafficText = (v) => {
  if (v === -1) return '继承会员套餐'
  if (v === 0 || v === undefined || v === null) return '不限'
  return v + ' GB'
}
// 白名单文案：空=继承会员套餐，*=全部，逗号分隔=覆盖。
const codesText = (s) => {
  if (s === '*') return '全部'
  return s || '继承会员套餐'
}

// 登录设备：从 User-Agent 粗略解析为「浏览器 · 系统」，完整 UA 通过 title 展示。
const deviceText = (ua) => {
  if (!ua) return '—'
  const s = String(ua)
  let os = ''
  if (/Windows/i.test(s)) os = 'Windows'
  else if (/iPad/i.test(s)) os = 'iPadOS'
  else if (/iPhone|iPod/i.test(s)) os = 'iOS'
  else if (/Android/i.test(s)) os = 'Android'
  else if (/Mac OS X|Macintosh/i.test(s)) os = 'macOS'
  else if (/Linux/i.test(s)) os = 'Linux'
  let browser = ''
  if (/Edg\//i.test(s)) browser = 'Edge'
  else if (/OPR\/|Opera/i.test(s)) browser = 'Opera'
  else if (/Chrome\//i.test(s)) browser = 'Chrome'
  else if (/Firefox\//i.test(s)) browser = 'Firefox'
  else if (/Safari\//i.test(s)) browser = 'Safari'
  else if (/curl|wget|python|Go-http/i.test(s)) browser = 'API 客户端'
  return [browser, os].filter(Boolean).join(' · ') || s.slice(0, 40)
}

// 资源与流量：与仪表盘资源统计保持一致的口径
const resourceItems = computed(() => [
  {label: '客户端', value: d.value.clientCount ?? 0},
  {label: '域名解析', value: d.value.hostCount ?? 0},
  {label: '端口转发', value: d.value.forwardCount ?? 0},
  {label: '私有隧道', value: d.value.tunnelCount ?? 0},
  {label: '代理隧道', value: d.value.proxyCount ?? 0},
  {label: 'P2P隧道', value: d.value.p2pCount ?? 0},
  {label: '下行流量', value: flowFormat(d.value.inputBytes ?? 0)},
  {label: '上行流量', value: flowFormat(d.value.outputBytes ?? 0)},
])

const clientColumns = [
  {title: '名称', key: 'name', minWidth: 200, ellipsis: {tooltip: true}},
  {title: '编号', key: 'code', minWidth: 300, ellipsis: {tooltip: true}},
  {
    title: '操作',
    key: 'operator',
    width: 100,
    fixed: 'right',
    render(row) {
      return h(NButton, {
        size: 'small',
        type: 'info',
        focusable: false,
        onClick() {
          openLogger(row)
        },
      }, {
        default: () => '日志',
      })
    }
  },
]

onBeforeMount(() => {
  if (!userCode) {
    state.value.error = '缺少用户参数'
    return
  }
  refresh()
})
</script>

<template>
  <div class="user-detail">
    <!-- 身份页头 -->
    <section class="panel page-head">
      <div class="identity">
        <div class="avatar" v-if="state.detail">{{ initial }}</div>
        <div class="identity-main">
          <div class="identity-line">
            <span class="identity-account">{{ d.account || '用户详情' }}</span>
            <template v-if="state.detail">
              <n-tag size="small" :bordered="false" :type="d.admin === 1 ? 'success' : 'default'">
                {{ d.admin === 1 ? '管理员' : '普通用户' }}
              </n-tag>
              <n-tag size="small" :bordered="false" :type="banned ? 'error' : 'success'">
                {{ banned ? '已封禁' : '正常' }}
              </n-tag>
              <n-tag v-if="d.groupName" size="small" :bordered="false" type="info">{{ d.groupName }}</n-tag>
            </template>
          </div>
          <div class="identity-meta" v-if="state.detail">
            <span class="mono">{{ d.code }}</span>
          </div>
          <div class="ban-note" v-if="banned">封禁原因：{{ d.banReason || '已被管理员封禁' }}</div>
        </div>
      </div>
      <div class="page-actions">
        <n-button size="small" :focusable="false" @click="back">返回</n-button>
        <n-button size="small" type="primary" :loading="state.loading" :focusable="false" @click="refresh">刷新</n-button>
      </div>
    </section>

    <template v-if="state.detail">
      <!-- 账号信息 + 绑定与安全 -->
      <n-grid cols="1 m:2" :x-gap="12" :y-gap="12" responsive="screen">
        <n-grid-item>
          <section class="panel">
            <header class="panel-header">
              <span class="panel-title">账号信息</span>
            </header>
            <n-grid cols="1 s:2" :x-gap="16" :y-gap="12" responsive="screen">
              <n-grid-item>
                <div class="kv">
                  <div class="kv-label">积分</div>
                  <div class="kv-value">{{ d.amount ?? '-' }}</div>
                </div>
              </n-grid-item>
              <n-grid-item>
                <div class="kv">
                  <div class="kv-label">更新时间</div>
                  <div class="kv-value">{{ d.updatedAt || '-' }}</div>
                </div>
              </n-grid-item>
              <n-grid-item>
                <div class="kv">
                  <div class="kv-label">注册时间</div>
                  <div class="kv-value">{{ d.createdAt || '-' }}</div>
                </div>
              </n-grid-item>
              <n-grid-item>
                <div class="kv">
                  <div class="kv-label">备注</div>
                  <div class="kv-value">{{ d.remark || '-' }}</div>
                </div>
              </n-grid-item>
            </n-grid>
          </section>
        </n-grid-item>

        <n-grid-item>
          <section class="panel">
            <header class="panel-header">
              <span class="panel-title">绑定与安全</span>
            </header>
            <n-grid cols="1" :y-gap="12" responsive="screen">
              <n-grid-item>
                <div class="kv">
                  <div class="kv-label">邮箱</div>
                  <div class="kv-value kv-wrap" :class="{ 'kv-muted': !d.email }">{{ d.email || '未绑定' }}</div>
                </div>
              </n-grid-item>
              <n-grid-item>
                <div class="kv">
                  <div class="kv-label">手机号</div>
                  <div class="kv-value" :class="{ 'kv-muted': !d.phone }">{{ d.phone || '未绑定' }}</div>
                </div>
              </n-grid-item>
              <n-grid-item>
                <div class="kv">
                  <div class="kv-label">两步验证</div>
                  <div class="kv-value">
                    <n-tag size="small" :bordered="false" :type="d.otp === 1 ? 'success' : 'default'">
                      {{ d.otp === 1 ? '已开启' : '未开启' }}
                    </n-tag>
                  </div>
                </div>
              </n-grid-item>
            </n-grid>
          </section>
        </n-grid-item>
      </n-grid>

      <!-- 登录信息 -->
      <section class="panel">
        <header class="panel-header">
          <span class="panel-title">登录信息</span>
          <span class="panel-sub">最近一次与上上次成功登录</span>
        </header>
        <n-grid cols="1 s:2 l:3" :x-gap="16" :y-gap="12" responsive="screen">
          <n-grid-item>
            <div class="kv">
              <div class="kv-label">登录时间</div>
              <div class="kv-value">{{ d.loginAt || '—' }}</div>
            </div>
          </n-grid-item>
          <n-grid-item>
            <div class="kv">
              <div class="kv-label">登录 IP</div>
              <div class="kv-value">{{ d.loginIp || '—' }}</div>
            </div>
          </n-grid-item>
          <n-grid-item>
            <div class="kv">
              <div class="kv-label">登录设备</div>
              <div class="kv-value" :title="d.loginUa || ''">{{ deviceText(d.loginUa) }}</div>
            </div>
          </n-grid-item>
          <n-grid-item>
            <div class="kv">
              <div class="kv-label">上次登录时间</div>
              <div class="kv-value">{{ d.prevLoginAt || '—' }}</div>
            </div>
          </n-grid-item>
          <n-grid-item>
            <div class="kv">
              <div class="kv-label">上次登录 IP</div>
              <div class="kv-value">{{ d.prevLoginIp || '—' }}</div>
            </div>
          </n-grid-item>
        </n-grid>
      </section>

      <!-- 会员与配额 -->
      <section class="panel">
        <header class="panel-header">
          <span class="panel-title">会员与配额</span>
          <span class="panel-sub">生效上限由「用户覆盖 → 会员套餐 → 组基线」逐级决定</span>
        </header>

        <div class="quota-grid">
          <div class="quota-card">
            <div class="quota-label">生效隧道数量上限</div>
            <div class="quota-value">{{ limitText(quota.effectiveTunnelLimit) }}</div>
            <div class="quota-hint">
              用户覆盖 {{ limitText(quota.tunnelLimit) }} · 组基线 {{ limitText(quota.groupTunnelLimit) }}
            </div>
          </div>
          <div class="quota-card">
            <div class="quota-label">生效每月流量上限</div>
            <div class="quota-value">{{ trafficText(quota.effectiveMonthTraffic) }}</div>
            <div class="quota-hint">
              用户覆盖 {{ trafficText(quota.monthTraffic) }} · 组基线 {{ trafficText(quota.groupMonthTraffic) }}
            </div>
          </div>
        </div>

        <n-grid cols="1 s:2 l:3" :x-gap="16" :y-gap="12" responsive="screen">
          <n-grid-item>
            <div class="kv">
              <div class="kv-label">会员套餐</div>
              <div class="kv-value">{{ d.groupName || '无组' }}</div>
            </div>
          </n-grid-item>
          <n-grid-item>
            <div class="kv">
              <div class="kv-label">当前生效会员</div>
              <div class="kv-value">{{ quota.effectiveName || '默认免费' }}</div>
            </div>
          </n-grid-item>
          <n-grid-item>
            <div class="kv">
              <div class="kv-label">到期时间</div>
              <div class="kv-value">{{ d.groupExpAt || '永久' }}</div>
            </div>
          </n-grid-item>
          <n-grid-item>
            <div class="kv">
              <div class="kv-label">到期回落组</div>
              <div class="kv-value">{{ d.prevGroupName || '平台默认免费组' }}</div>
            </div>
          </n-grid-item>
          <n-grid-item>
            <div class="kv">
              <div class="kv-label">节点白名单</div>
              <div class="kv-value kv-wrap">{{ codesText(quota.nodeCodes) }}</div>
            </div>
          </n-grid-item>
          <n-grid-item>
            <div class="kv">
              <div class="kv-label">套餐白名单</div>
              <div class="kv-value kv-wrap">{{ codesText(quota.configCodes) }}</div>
            </div>
          </n-grid-item>
          <n-grid-item span="1 s:2 l:3">
              <div class="kv">
                <div class="kv-label">配额备注</div>
                <div class="kv-value">{{ quota.remark || '-' }}</div>
              </div>
          </n-grid-item>
        </n-grid>
      </section>

      <!-- 资源与流量 -->
      <section class="panel">
        <header class="panel-header">
          <span class="panel-title">资源与流量</span>
          <span class="panel-sub">流量为近 30 天累计</span>
        </header>
        <n-grid cols="2 m:4 l:8" :x-gap="8" :y-gap="8" responsive="screen">
          <n-grid-item v-for="item in resourceItems" :key="item.label">
            <div class="stat-tile">
              <div class="stat-value">{{ item.value }}</div>
              <div class="stat-label">{{ item.label }}</div>
            </div>
          </n-grid-item>
        </n-grid>
      </section>

      <!-- 客户端列表 -->
      <section class="panel">
        <header class="panel-header">
          <span class="panel-title">客户端列表</span>
          <span class="panel-sub" v-if="state.clients.length">{{ state.clients.length }} 个</span>
        </header>
        <n-data-table
            :columns="clientColumns"
            :data="state.clients"
            :loading="state.clientsLoading"
            :bordered="false"
            :scroll-x="640"
            :row-key="row => row.code"
        >
          <template #empty>
            <n-empty size="small" description="暂无客户端" style="padding: 24px 0"/>
          </template>
        </n-data-table>
      </section>
    </template>

    <section class="panel" v-else-if="state.loading">
      <n-skeleton text :repeat="8"></n-skeleton>
    </section>

    <section class="panel" v-else>
      <n-empty :description="state.error || '暂无用户信息'" style="padding: 32px 0"></n-empty>
    </section>
  </div>
</template>

<style scoped lang="scss">
.user-detail {
  margin: 20px;
  width: calc(100% - 40px);
  display: flex;
  flex-direction: column;
  gap: 12px;
  box-sizing: border-box;
}

.panel {
  box-sizing: border-box;
  height: 100%;
  padding: 14px 16px;
  background: var(--card-color, #fff);
  border: 1px solid var(--border-color, #f0f0f0);
  border-radius: 10px;
  box-shadow: 0 1px 2px rgba(0, 0, 0, .04), 0 2px 6px rgba(0, 0, 0, .03);
}

/* 非栅格容器里的面板按内容高度，不与整页等高 */
.user-detail > .panel {
  height: auto;
}

.panel-header {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
  margin-bottom: 12px;
}

.panel-title {
  font-size: 14px;
  font-weight: 600;
  line-height: 22px;
  color: var(--text-color-1, #1f2225);
}

.panel-sub {
  font-size: 12px;
  font-weight: 400;
  color: var(--text-color-3, #999);
}

/* ---- 身份页头 ---- */
.page-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.identity {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
}

.avatar {
  flex-shrink: 0;
  width: 44px;
  height: 44px;
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
  background: var(--primary-color, #2299dd);
  color: #fff;
  font-size: 18px;
  font-weight: 700;
}

.identity-main {
  min-width: 0;
}

.identity-line {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.identity-account {
  font-size: 18px;
  font-weight: 600;
  line-height: 26px;
  color: var(--text-color-1, #1f2225);
  word-break: break-all;
}

.identity-meta {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
  margin-top: 2px;
  font-size: 12px;
  line-height: 18px;
  color: var(--text-color-3, #999);
}

.ban-note {
  margin-top: 4px;
  font-size: 12px;
  line-height: 18px;
  color: var(--error-color, #d03050);
  word-break: break-word;
}

.page-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
}

/* ---- 键值信息 ---- */
.kv {
  min-width: 0;
}

.kv-label {
  font-size: 12px;
  line-height: 18px;
  color: var(--text-color-3, #999);
}

.kv-value {
  margin-top: 2px;
  font-size: 13px;
  line-height: 20px;
  color: var(--text-color-1, #1f2225);
  overflow-wrap: anywhere;
}

.kv-wrap {
  word-break: break-all;
}

.kv-muted {
  color: var(--text-color-3, #999);
}

.mono {
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  word-break: break-all;
}

/* ---- 配额 ---- */
.quota-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
  gap: 12px;
  margin-bottom: 14px;
}

.quota-card {
  padding: 12px 14px;
  border-radius: 8px;
  background: var(--action-color, #f5f7fa);
}

.quota-label {
  font-size: 12px;
  line-height: 18px;
  color: var(--text-color-3, #999);
}

.quota-value {
  margin-top: 2px;
  font-size: 20px;
  font-weight: 600;
  line-height: 26px;
  color: var(--text-color-1, #1f2225);
  font-variant-numeric: tabular-nums;
}

.quota-hint {
  margin-top: 4px;
  font-size: 12px;
  line-height: 18px;
  color: var(--text-color-3, #999);
  word-break: break-word;
}

/* ---- 资源瓦片 ---- */
.stat-tile {
  height: 100%;
  box-sizing: border-box;
  padding: 10px 12px;
  border-radius: 8px;
  background: var(--action-color, #f5f7fa);
}

.stat-value {
  font-size: 20px;
  font-weight: 600;
  line-height: 26px;
  color: var(--text-color-1, #1f2225);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.stat-label {
  margin-top: 2px;
  font-size: 12px;
  line-height: 18px;
  color: var(--text-color-3, #999);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

@media (max-width: 640px) {
  .panel {
    padding: 12px;
  }

  .stat-value {
    font-size: 18px;
  }

  .identity-account {
    font-size: 16px;
  }
}
</style>
