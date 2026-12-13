<script setup>
import {computed, h, onBeforeMount, ref} from "vue";
import {useRoute} from "vue-router";
import router from "../../../router/index.js";
import {apiAdminSystemUserDetail} from "../../../api/admin/system_user.js";
import {apiAdminGostClientList} from "../../../api/admin/gost_client.js";
import AppCard from "../../../layout/components/AppCard.vue";
import SearchCard from "../../../layout/components/SearchCard.vue";
import SearchItem from "../../../layout/components/SearchItem.vue";
import Empty from "../../../components/Empty.vue";
import {flowFormat} from "../../../utils/flow.js";
import {NButton} from "naive-ui";

const route = useRoute()
const userCode = route.query.code || ''

const state = ref({
  loading: false,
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
    const res = await apiAdminGostClientList({userCode})
    state.value.clients = res.data || []
  } catch (e) {
    state.value.clients = []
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

// 配额文案与列表页配额弹窗一致：-1=继承会员套餐，0=不限制，>0=显式上限。
const limitText = (v) => {
  if (v === -1) return '继承会员套餐'
  if (v === 0) return '不限'
  return String(v)
}
const trafficText = (v) => {
  if (v === -1) return '继承会员套餐'
  if (v === 0) return '不限'
  return v + ' GB'
}
// 白名单文案：空=继承会员套餐，*=全部，逗号分隔=覆盖。
const codesText = (s) => {
  if (s === '*') return '全部'
  return s || '继承会员套餐'
}

const clientColumns = [
  {title: '名称', key: 'name', ellipsis: {tooltip: true}},
  {title: '编号', key: 'code', ellipsis: {tooltip: true}},
  {
    title: '操作',
    key: 'operator',
    width: 100,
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
  <div>
    <SearchCard :show-border="false" space>
      <SearchItem type="custom">
        <n-space align="center">
          <n-button type="info" :focusable="false" @click="back">返回</n-button>
          <span v-if="d.account" style="font-weight: bold">{{ d.account }} 的用户详情</span>
        </n-space>
      </SearchItem>
      <SearchItem type="custom">
        <n-button type="info" :focusable="false" :loading="state.loading" @click="refresh">刷新</n-button>
      </SearchItem>
    </SearchCard>

    <AppCard :loading="state.loading">
      <Empty v-if="!state.detail && !state.loading" border
             :description="state.error || '暂无用户信息'"></Empty>
      <template v-else-if="state.detail">
        <n-divider title-placement="left">基本信息</n-divider>
        <n-descriptions :column="2" label-placement="left" bordered>
          <n-descriptions-item label="账号">{{ d.account }}</n-descriptions-item>
          <n-descriptions-item label="用户编号">{{ d.code }}</n-descriptions-item>
          <n-descriptions-item label="角色">
            <n-tag size="small" :type="d.admin === 1 ? 'success' : ''">{{ d.admin === 1 ? '管理员' : '普通用户' }}</n-tag>
          </n-descriptions-item>
          <n-descriptions-item label="状态">
            <n-tooltip v-if="d.status === 2">
              <template #trigger>
                <n-tag size="small" type="error">已封禁</n-tag>
              </template>
              {{ d.banReason || '已被管理员封禁' }}
            </n-tooltip>
            <n-tag v-else size="small" type="success">正常</n-tag>
          </n-descriptions-item>
          <n-descriptions-item label="积分">{{ d.amount }}</n-descriptions-item>
          <n-descriptions-item label="备注">{{ d.remark || '-' }}</n-descriptions-item>
          <n-descriptions-item label="注册时间">{{ d.createdAt }}</n-descriptions-item>
          <n-descriptions-item label="更新时间">{{ d.updatedAt }}</n-descriptions-item>
        </n-descriptions>

        <n-divider title-placement="left">绑定与安全</n-divider>
        <n-descriptions :column="2" label-placement="left" bordered>
          <n-descriptions-item label="邮箱">{{ d.email || '未绑定' }}</n-descriptions-item>
          <n-descriptions-item label="手机号">{{ d.phone || '未绑定' }}</n-descriptions-item>
          <n-descriptions-item label="OTP两步验证">
            <n-tag size="small" :type="d.otp === 1 ? 'success' : ''">{{ d.otp === 1 ? '已开启' : '未开启' }}</n-tag>
          </n-descriptions-item>
        </n-descriptions>

        <n-divider title-placement="left">会员与配额</n-divider>
        <n-descriptions :column="2" label-placement="left" bordered>
          <n-descriptions-item label="会员套餐">
            <n-tag size="small" :type="d.groupCode ? 'info' : ''">{{ d.groupName || '无组' }}</n-tag>
          </n-descriptions-item>
          <n-descriptions-item label="到期时间">{{ d.groupExpAt || '永久' }}</n-descriptions-item>
          <n-descriptions-item label="到期回落组">{{ d.prevGroupName || '平台默认免费组' }}</n-descriptions-item>
          <n-descriptions-item label="当前生效会员">{{ quota.effectiveName || '-' }}</n-descriptions-item>
          <n-descriptions-item label="组基线隧道数">{{ limitText(quota.groupTunnelLimit) }}</n-descriptions-item>
          <n-descriptions-item label="组基线月流量">{{ trafficText(quota.groupMonthTraffic) }}</n-descriptions-item>
          <n-descriptions-item label="用户覆盖隧道数">{{ limitText(quota.tunnelLimit) }}</n-descriptions-item>
          <n-descriptions-item label="用户覆盖月流量">{{ trafficText(quota.monthTraffic) }}</n-descriptions-item>
          <n-descriptions-item label="节点白名单">{{ codesText(quota.nodeCodes) }}</n-descriptions-item>
          <n-descriptions-item label="套餐白名单">{{ codesText(quota.configCodes) }}</n-descriptions-item>
          <n-descriptions-item label="当前生效隧道数">{{ limitText(quota.effectiveTunnelLimit) }}</n-descriptions-item>
          <n-descriptions-item label="当前生效月流量">{{ trafficText(quota.effectiveMonthTraffic) }}</n-descriptions-item>
          <n-descriptions-item label="配额备注" :span="2">{{ quota.remark || '-' }}</n-descriptions-item>
        </n-descriptions>

        <n-divider title-placement="left">流量与资源</n-divider>
        <n-descriptions :column="2" label-placement="left" bordered>
          <n-descriptions-item label="近30天流量(IN|OUT)">
            {{ flowFormat(d.inputBytes) }} | {{ flowFormat(d.outputBytes) }}
          </n-descriptions-item>
          <n-descriptions-item label="客户端数量">{{ d.clientCount }}</n-descriptions-item>
          <n-descriptions-item label="域名解析数量">{{ d.hostCount }}</n-descriptions-item>
          <n-descriptions-item label="端口转发数量">{{ d.forwardCount }}</n-descriptions-item>
          <n-descriptions-item label="私有隧道数量">{{ d.tunnelCount }}</n-descriptions-item>
          <n-descriptions-item label="代理隧道数量">{{ d.proxyCount }}</n-descriptions-item>
          <n-descriptions-item label="P2P数量">{{ d.p2pCount }}</n-descriptions-item>
        </n-descriptions>
      </template>
    </AppCard>

    <AppCard v-if="state.detail">
      <n-divider title-placement="left">客户端列表</n-divider>
      <Empty v-if="state.clients.length === 0" border description="暂无客户端"></Empty>
      <n-data-table
          v-else
          :columns="clientColumns"
          :data="state.clients"
          :bordered="false"
          :scroll-x="600"
      />
    </AppCard>
  </div>
</template>

<style scoped lang="scss">

</style>
