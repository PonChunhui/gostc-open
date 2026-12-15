<script setup>
import {h, onBeforeMount, ref} from "vue";
import {NButton, NTag} from "naive-ui";
import {
  apiAdminSystemConfigDailyLimitList,
  apiAdminSystemConfigDailyLimitRelease,
  apiAdminSystemConfigGost,
  apiAdminSystemConfigQuery
} from "../../../api/admin/system_config.js";

// 全局限速策略：后端老库无对应 key 时按缺省值归一化，前端再兜一层防首屏空值。
const defaultData = () => ({
  version: '',
  logger: '2',
  funcWeb: "2",
  funcForward: "2",
  funcTunnel: "2",
  funcP2P: "2",
  funcProxy: "2",
  funcTun: "2",
  funcNode: "2",
  custom404Page: "",
  dailyLimitEnable: "2",
  dailyLimitGB: 50,
  dailyLimitMbps: 1,
})

const state = ref({
  data: defaultData(),
  submitLoading: false,
  limit: {
    loading: false,
    actionLoading: '',
    enabled: false,
    thresholdGB: 50,
    rateMbps: 1,
    total: 0,
    keyword: '',
    list: [],
  },
})

const statusMeta = {
  limited: {label: '限速中', type: 'error'},
  released: {label: '今日已解除', type: 'success'},
  exempt: {label: '自建节点豁免', type: 'default'},
}

const mbpsText = (mbps) => mbps > 0 ? `${mbps} Mbps` : '不限'

const dailyLimitColumns = [
  {title: '账号', key: 'account', width: 150, ellipsis: {tooltip: true}},
  {title: '用户编号', key: 'userCode', width: 150, ellipsis: {tooltip: true}},
  {title: '今日流量(GB)', key: 'todayGB', width: 115},
  {
    title: '套餐速率 → 当前速率', key: 'rate', width: 175,
    render(row) {
      return `${mbpsText(row.planMbps)} → ${mbpsText(row.limitMbps)}`
    },
  },
  {title: '平台隧道', key: 'managedTunnels', width: 90},
  {
    title: '状态', key: 'status', width: 125,
    render(row) {
      const meta = statusMeta[row.status] || {label: row.status, type: 'default'}
      return h(NTag, {size: 'small', type: meta.type, bordered: false}, {default: () => meta.label})
    },
  },
  {
    title: '操作', key: 'operator', width: 120,
    render(row) {
      if (row.status === 'exempt') {
        return '—'
      }
      const release = row.status === 'limited'
      return h(NButton, {
        size: 'tiny',
        quaternary: true,
        type: release ? 'error' : 'primary',
        loading: state.value.limit.actionLoading === row.userCode,
        onClick: () => releaseDailyLimit(row, release),
      }, {default: () => release ? '解除今日' : '恢复限速'})
    },
  },
]

const submit = async () => {
  try {
    state.value.submitLoading = true
    await apiAdminSystemConfigGost(state.value.data)
    $message.success('保存成功，刷新生效', {
      showIcon: true,
      closable: true,
      duration: 1500,
    })
    await querySystemConfigFunc()
    await loadLimitUsers()
  } finally {
    state.value.submitLoading = false
  }
}

// 今日限速用户：阈值/速率取当前配置；列表为准实时（刷新按钮重新计算）。
const loadLimitUsers = async () => {
  try {
    state.value.limit.loading = true
    const res = await apiAdminSystemConfigDailyLimitList({keyword: state.value.limit.keyword})
    const data = res.data || {}
    state.value.limit.enabled = !!data.enabled
    state.value.limit.thresholdGB = data.thresholdGB || 0
    state.value.limit.rateMbps = data.rateMbps || 0
    state.value.limit.list = data.list || []
    state.value.limit.total = data.total || 0
  } finally {
    state.value.limit.loading = false
  }
}

const releaseDailyLimit = async (row, release) => {
  try {
    state.value.limit.actionLoading = row.userCode
    await apiAdminSystemConfigDailyLimitRelease({userCode: row.userCode, action: release ? 'release' : 'revoke'})
    $message.success(release ? '已解除该用户今日限速（次日 0 点后重新按阈值判定）' : '已恢复该用户限速', {
      showIcon: true,
      closable: true,
      duration: 2000,
    })
    await loadLimitUsers()
  } finally {
    state.value.limit.actionLoading = ''
  }
}

const querySystemConfigFunc = async ()=>{
  try {
    let res = await apiAdminSystemConfigQuery({kind: 'SystemConfigGost'})
    state.value.data = Object.assign(defaultData(), res.data || {})
    if (state.value.data.dailyLimitGB === undefined || state.value.data.dailyLimitGB === null || state.value.data.dailyLimitGB === '') {
      state.value.data.dailyLimitGB = 50
    }
    if (state.value.data.dailyLimitMbps === undefined || state.value.data.dailyLimitMbps === null || state.value.data.dailyLimitMbps === '') {
      state.value.data.dailyLimitMbps = 1
    }
  } finally {

  }
}

onBeforeMount(() => {
  querySystemConfigFunc()
  loadLimitUsers()
})

</script>

<template>
  <div style="padding: 20px">
    <n-card title="基础配置">
      <n-form>
        <n-form-item label="客户端版本(仅用于提示用户客户端版本)">
          <n-input v-model:value="state.data.version"></n-input>
        </n-form-item>
        <n-form-item label="功能菜单(显示/隐藏)">
          <n-space>
            <n-checkbox checked-value="1" unchecked-value="2" v-model:checked="state.data.funcWeb">域名解析</n-checkbox>
            <n-checkbox checked-value="1" unchecked-value="2" v-model:checked="state.data.funcForward">端口转发</n-checkbox>
            <n-checkbox checked-value="1" unchecked-value="2" v-model:checked="state.data.funcTunnel">私有隧道</n-checkbox>
            <n-checkbox checked-value="1" unchecked-value="2" v-model:checked="state.data.funcP2P">P2P隧道</n-checkbox>
            <n-checkbox checked-value="1" unchecked-value="2" v-model:checked="state.data.funcProxy">代理隧道</n-checkbox>
            <n-checkbox checked-value="1" unchecked-value="2" v-model:checked="state.data.funcNode">自建节点</n-checkbox>
          </n-space>
        </n-form-item>
        <n-form-item label="全局限速策略(每日流量限速)">
          <n-space vertical>
            <n-checkbox checked-value="1" unchecked-value="2" v-model:checked="state.data.dailyLimitEnable">
              启用全局限速：每位用户当天流量达到阈值后，其平台节点上的隧道限速到设定速率，次日0点恢复并重新计算
            </n-checkbox>
            <n-space align="center" :size="8">
              <span>每日流量阈值</span>
              <n-input-number :min="1" :precision="0" style="width: 150px" v-model:value="state.data.dailyLimitGB">
                <template #suffix>GB</template>
              </n-input-number>
              <span>超限后限速</span>
              <n-input-number :min="1" :precision="0" style="width: 150px" v-model:value="state.data.dailyLimitMbps">
                <template #suffix>Mbps</template>
              </n-input-number>
            </n-space>
            <span style="opacity: .65">
              说明：实际取更严格者——套餐速率更低时保持套餐速率，不做升速；1Mbps ≈ 128KB/s。
              自建节点上的隧道与管理员账号不受该策略影响；生效/恢复最迟约 1~2 分钟（期望态对账兜底）。
            </span>
          </n-space>
        </n-form-item>
        <n-form-item label="自定义404页面(访问未绑定隧道的域名时返回的HTML，留空使用frp默认页)">
          <n-input v-model:value="state.data.custom404Page" type="textarea" :rows="8" :maxlength="65536"
                   placeholder="留空使用 frp 默认页。保存后将下发全部节点并短暂重启节点 frps（约1秒，客户端自动重连）；需节点客户端为支持该功能的新版本。"/>
        </n-form-item>
        <n-button type="success" size="small" @click="submit" :loading="state.submitLoading">保存</n-button>
      </n-form>
    </n-card>

    <n-card title="今日限速用户" style="margin-top: 16px">
      <template #header-extra>
        <n-space align="center" :size="8">
          <n-input size="small" clearable placeholder="账号/用户编号" style="width: 170px"
                   v-model:value="state.limit.keyword" @keyup.enter="loadLimitUsers"/>
          <n-button size="small" type="primary" :loading="state.limit.loading" @click="loadLimitUsers">刷新</n-button>
        </n-space>
      </template>
      <n-alert v-if="!state.limit.enabled" type="info" :bordered="false">
        全局限速策略未启用。启用后，此处按「今日流量 ≥ 每日阈值」列出用户，可对单个用户解除当日限速。
      </n-alert>
      <template v-else>
        <div class="daily-limit-tip">
          阈值 {{ state.limit.thresholdGB }} GB，超限后限速 {{ state.limit.rateMbps }} Mbps；
          今日达到阈值的用户共 {{ state.limit.total }} 人。管理员与仅使用自建节点的用户不在限速范围；
          解除仅当日有效，次日 0 点后重新按阈值判定。数据来自各节点实时上报，如刚跑完流量请点「刷新」。
        </div>
        <n-data-table size="small" :columns="dailyLimitColumns" :data="state.limit.list"
                      :bordered="false" :single-line="false" :max-height="380" :loading="state.limit.loading"/>
      </template>
    </n-card>
  </div>
</template>

<style scoped lang="scss">
.daily-limit-tip {
  margin-bottom: 12px;
  opacity: .7;
  line-height: 1.6;
}
</style>
