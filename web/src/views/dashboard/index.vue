<script setup>
import {computed, onBeforeMount, ref, watch} from "vue";
import {appStore} from "../../store/app.js";
import {localStore} from "../../store/local.js";
import Modal from "../../components/Modal.vue";
import DatePicker from "../../components/DatePicker.vue";
import RankList from "../../components/RankList.vue";
import Obs from "../../components/Obs.vue";
import {apiNormalSystemNoticeList} from "../../api/normal/system_notice.js";
import {requiredRule} from "../../utils/formDataRule.js";
import {
  apiAuthBindEmail,
  apiAuthBindPhone,
  apiAuthCdkRedeem,
  apiAuthGenBindEmailCode,
  apiAuthGenBindPhoneCode,
  apiAuthUnBindEmail,
  apiAuthUserCheckin,
  apiAuthUserInfo
} from "../../api/auth/index.js";
import {flowFormat} from "../../utils/flow.js";
import moment from "moment";
import {apiNormalGostObsUserMonth} from "../../api/normal/gost_obs.js";
import {
  apiNormalDashboardClientForwardObsDate,
  apiNormalDashboardClientHostObsDate,
  apiNormalDashboardClientObsDate,
  apiNormalDashboardClientTunnelObsDate,
  apiNormalDashboardCount
} from "../../api/normal/dashboard.js";

const state = ref({
  userInfo: {},
  gost: {},
  notices: [],
  checkinLoading: false,
  refreshing: false,
  loading: {
    count: false,
    notices: false,
  },
  cdk: {
    open: false,
    loading: false,
    data: {
      secret: '',
    },
    dataRules: {
      secret: requiredRule('请输入卡密'),
    },
  },
  obsDataRange: 1,
  obsLoading: false,
  obsData: [],
  rankDate: new Date(),
  rankLoading: false,
  bindEmail: {
    open: false,
    loading: false,
    genLoading: false,
    data: {
      target: '',
      key: '',
      code: '',
    },
    dataRules: {
      target: requiredRule('请输入绑定的邮箱'),
      code: requiredRule('请输入验证码'),
    },
  },
  unBindEmailLoading: false,
  bindPhone: {
    open: false,
    loading: false,
    genLoading: false,
    data: {
      target: '',
      key: '',
      code: '',
    },
    dataRules: {
      target: [
        requiredRule('请输入绑定的手机号'),
        {
          trigger: ['blur', 'input'],
          validator: (rule, value) => {
            if (value && !/^1\d{10}$/.test(value)) {
              return new Error('手机号格式错误')
            }
            return true
          }
        }
      ],
      code: requiredRule('请输入验证码'),
    },
  },
  clientObsDate: [],
  clientHostObsDate: [],
  clientForwardObsDate: [],
  clientTunnelObsDate: [],
})

// 资源统计项（数值在上、标签在下，紧凑展示）
const statItems = computed(() => {
  const g = state.value.gost || {}
  return [
    {label: '客户端', value: g.client ?? 0},
    {label: '域名解析', value: g.host ?? 0},
    {label: '端口转发', value: g.forward ?? 0},
    {label: '私有隧道', value: g.tunnel ?? 0},
    {label: '代理隧道', value: g.proxy ?? 0},
    {label: 'P2P隧道', value: g.p2p ?? 0},
    {label: '下行流量', value: flowFormat(g.inputBytes ?? 0)},
    {label: '上行流量', value: flowFormat(g.outputBytes ?? 0)},
  ]
})

// 会员权益：接口未返回时按“默认套餐（不限）”兜底
const membership = computed(() => state.value.userInfo?.membership || {free: true})
const checkedIn = computed(() => Number(state.value.userInfo?.checkinAmount) > 0)

const percentOf = (used, limit) => {
  if (!limit || limit <= 0) {
    return 0
  }
  return Math.min(100, Math.max(0, Math.round(used / limit * 100)))
}
const tunnelPercent = computed(() => percentOf(
    Number(membership.value.tunnelUsed || 0),
    Number(membership.value.tunnelLimit || 0)
))
const trafficPercent = computed(() => percentOf(
    parseFloat(membership.value.monthUsedGB || '0') || 0,
    Number(membership.value.monthTraffic || 0)
))
const progressStatus = (pct) => (pct >= 100 ? 'error' : (pct >= 90 ? 'warning' : 'default'))

const rankPanels = computed(() => [
  {key: 'client', label: '客户端', items: state.value.clientObsDate, showOnline: true},
  {key: 'host', label: '域名解析', items: state.value.clientHostObsDate, showOnline: false},
  {key: 'forward', label: '端口转发', items: state.value.clientForwardObsDate, showOnline: false},
  {key: 'tunnel', label: '私有隧道', items: state.value.clientTunnelObsDate, showOnline: false},
])

// 趋势：按近 7/30 天汇总上下行流量
const obsSummary = computed(() => {
  const list = state.value.obsData || []
  const down = list.reduce((sum, item) => sum + (item?.in || 0), 0)
  const up = list.reduce((sum, item) => sum + (item?.out || 0), 0)
  return {down: flowFormat(down), up: flowFormat(up)}
})

const syncUserInfo = async () => {
  let res = await apiAuthUserInfo()
  state.value.userInfo = res.data
  appStore().userInfo = res.data
}

const noticeListFunc = async () => {
  try {
    state.value.loading.notices = true
    let res = await apiNormalSystemNoticeList()
    state.value.notices = res.data || []
  } finally {
    state.value.loading.notices = false
  }
}

const countFunc = async () => {
  try {
    state.value.loading.count = true
    let res = await apiNormalDashboardCount()
    state.value.gost = res.data
  } finally {
    state.value.loading.count = false
  }
}


const clientObsDateFunc = async (date) => {
  try {
    if (date) {
      date = moment(date).format('yyyy-MM-DD')
    }
    let res = await apiNormalDashboardClientObsDate(date)
    state.value.clientObsDate = res.data || []
  } finally {

  }
}

const clientHostObsDateFunc = async (date) => {
  try {
    if (date) {
      date = moment(date).format('yyyy-MM-DD')
    }
    let res = await apiNormalDashboardClientHostObsDate(date)
    state.value.clientHostObsDate = res.data || []
  } finally {

  }
}

const clientForwardObsDateFunc = async (date) => {
  try {
    if (date) {
      date = moment(date).format('yyyy-MM-DD')
    }
    let res = await apiNormalDashboardClientForwardObsDate(date)
    state.value.clientForwardObsDate = res.data || []
  } finally {

  }
}

const clientTunnelObsDateFunc = async (date) => {
  try {
    if (date) {
      date = moment(date).format('yyyy-MM-DD')
    }
    let res = await apiNormalDashboardClientTunnelObsDate(date)
    state.value.clientTunnelObsDate = res.data || []
  } finally {

  }
}

// 流量排行：四类共用同一个日期
const rankFuncs = [clientObsDateFunc, clientHostObsDateFunc, clientForwardObsDateFunc, clientTunnelObsDateFunc]
const rankLoadAll = async (date) => {
  state.value.rankLoading = true
  try {
    await Promise.all(rankFuncs.map(fn => fn(date)))
  } finally {
    state.value.rankLoading = false
  }
}
const onRankDate = (date) => {
  state.value.rankDate = date
  rankLoadAll(date)
}
// 窄屏下排行列表降低高度，避免页面过长
const rankListHeight = computed(() => (appStore().width < 640 ? 240 : 320))

const checkinFunc = async () => {
  try {
    state.value.checkinLoading = true
    await apiAuthUserCheckin()
    await syncUserInfo()
  } finally {
    state.value.checkinLoading = false
  }
}

const openCdkModal = () => {
  state.value.cdk.data.secret = ''
  state.value.cdk.open = true
}

const closeCdkModal = () => {
  state.value.cdk.open = false
}

const cdkRef = ref()
const cdkFunc = () => {
  cdkRef.value.validate(async valid => {
    if (!valid) {
      try {
        state.value.cdk.loading = true
        const res = await apiAuthCdkRedeem({secret: state.value.cdk.data.secret})
        await syncUserInfo()
        const grant = res.data || {}
        const parts = []
        if (parseFloat(grant.amount) > 0) {
          parts.push(`积分 +${grant.amount}`)
        }
        if (grant.packGB > 0) {
          parts.push(`流量包 +${grant.packGB}GB`)
        }
        if (grant.groupName) {
          const exp = grant.groupExpAt ? `至 ${grant.groupExpAt}` : '永久'
          parts.push(`会员套餐「${grant.groupName}」（${exp}）`)
        }
        $message.create(parts.length ? `兑换成功：${parts.join('，')}` : '兑换成功', {
          type: 'success',
          closable: true,
          duration: 5000,
        })
        closeCdkModal()
      } finally {
        state.value.cdk.loading = false
      }
    }
  })
}

watch(() => state.value.obsDataRange, () => {
  obsUserMonthFunc()
})

const obsUserMonthFunc = async () => {
  try {
    state.value.obsLoading = true
    let data = {
      start: moment().add(-29, 'days').format('yyyy-MM-DD'),
      end: moment().format('yyyy-MM-DD')
    }
    if (state.value.obsDataRange === 1) {
      data = {
        start: moment().add(-6, 'days').format('yyyy-MM-DD'),
        end: moment().format('yyyy-MM-DD')
      }
    }
    let res = await apiNormalGostObsUserMonth(data)
    state.value.obsData = res.data || []
  } finally {
    state.value.obsLoading = false
  }
}

const refreshAll = async () => {
  try {
    state.value.refreshing = true
    await Promise.all([
      syncUserInfo(),
      countFunc(),
      noticeListFunc(),
      rankLoadAll(state.value.rankDate || new Date()),
      obsUserMonthFunc(),
    ])
  } catch (e) {
    // 错误提示由请求拦截器统一处理
  } finally {
    state.value.refreshing = false
  }
}

const openBindEmailModal = () => {
  state.value.bindEmail.data = {
    target: '',
    key: '',
    code: ''
  }
  state.value.bindEmail.open = true
}

const closeBindEmailModal = () => {
  state.value.bindEmail.open = false
}

const genBindEmailCodeFunc = () => {
  bindEmailRef.value.validate(async valid => {
    if (!valid) {
      try {
        state.value.bindEmail.genLoading = true
        state.value.bindEmail.data.code = ''
        let res = await apiAuthGenBindEmailCode(state.value.bindEmail.data)
        state.value.bindEmail.data.key = res.data
      } finally {
        state.value.bindEmail.genLoading = false
      }
    }
  })
}

const bindEmailRef = ref()
const bindEmailFunc = () => {
  if (state.value.bindEmail.data.key === '') {
    $message.create('请先发送验证码', {
      type: "warning",
      closable: true,
      duration: 1500,
    })
    return
  }
  if (state.value.bindEmail.data.code === '') {
    $message.create('请输入验证码', {
      type: "warning",
      closable: true,
      duration: 1500,
    })
    return
  }
  bindEmailRef.value.validate(async valid => {
    if (!valid) {
      try {
        state.value.bindEmail.loading = true
        await apiAuthBindEmail(state.value.bindEmail.data)
        window.location.reload()
      } finally {
        state.value.bindEmail.loading = false
      }
    }
  })
}

const unBindEmailFunc = async () => {
  try {
    await apiAuthUnBindEmail()
    window.location.reload()
  } finally {

  }
}

const openBindPhoneModal = () => {
  state.value.bindPhone.data = {
    target: '',
    key: '',
    code: ''
  }
  state.value.bindPhone.open = true
}

const closeBindPhoneModal = () => {
  state.value.bindPhone.open = false
}

const genBindPhoneCodeFunc = () => {
  bindPhoneRef.value.validate(async valid => {
    if (!valid) {
      try {
        state.value.bindPhone.genLoading = true
        state.value.bindPhone.data.code = ''
        let res = await apiAuthGenBindPhoneCode(state.value.bindPhone.data)
        state.value.bindPhone.data.key = res.data
      } finally {
        state.value.bindPhone.genLoading = false
      }
    }
  })
}

const bindPhoneRef = ref()
const bindPhoneFunc = () => {
  if (state.value.bindPhone.data.key === '') {
    $message.create('请先发送验证码', {
      type: "warning",
      closable: true,
      duration: 1500,
    })
    return
  }
  if (state.value.bindPhone.data.code === '') {
    $message.create('请输入验证码', {
      type: "warning",
      closable: true,
      duration: 1500,
    })
    return
  }
  bindPhoneRef.value.validate(async valid => {
    if (!valid) {
      try {
        state.value.bindPhone.loading = true
        await apiAuthBindPhone(state.value.bindPhone.data)
        window.location.reload()
      } finally {
        state.value.bindPhone.loading = false
      }
    }
  })
}


onBeforeMount(() => {
  state.value.userInfo = appStore().userInfo
  noticeListFunc()
  countFunc()
  rankLoadAll(new Date())
  obsUserMonthFunc()
})

</script>

<template>
  <div class="dash-page">
    <n-grid cols="1 m:5" :x-gap="12" :y-gap="12" responsive="screen">
      <n-grid-item span="1 m:3">
        <section class="panel">
          <header class="panel-header">
            <span class="panel-title">个人信息</span>
            <n-button text type="primary" size="small" :loading="state.refreshing" :focusable="false"
                      @click="refreshAll">
              刷新
            </n-button>
          </header>

          <div class="account-row">
            <span class="account-name" :title="state.userInfo.account">{{ state.userInfo.account }}</span>
            <n-tag v-if="state.userInfo.groupName" size="small" :bordered="false" type="info">
              {{ state.userInfo.groupName }}
              <template v-if="state.userInfo.groupExpAt"> · 至 {{ state.userInfo.groupExpAt }}</template>
            </n-tag>
          </div>

          <n-grid cols="1 s:2" :x-gap="16" :y-gap="10" responsive="screen" class="kv-grid">
            <n-grid-item>
              <div class="kv-item">
                <div class="kv-label">积分</div>
                <div class="kv-value">{{ state.userInfo.amount || 0 }}</div>
              </div>
            </n-grid-item>
            <n-grid-item>
              <div class="kv-item">
                <div class="kv-label">注册时间</div>
                <div class="kv-value">{{ state.userInfo.createdAt || '—' }}</div>
              </div>
            </n-grid-item>
            <n-grid-item>
              <div class="kv-item">
                <div class="kv-label">邮箱</div>
                <div class="kv-value">
                  <span v-if="state.userInfo.email" class="kv-text" :title="state.userInfo.email">{{ state.userInfo.email }}</span>
                  <span v-else class="kv-empty">未绑定</span>
                  <n-popconfirm
                      v-if="state.userInfo.email"
                      :on-positive-click="unBindEmailFunc"
                      :positive-button-props="{loading: state.unBindEmailLoading}">
                    <template #trigger>
                      <n-button text type="info" :focusable="false" size="small">解绑</n-button>
                    </template>
                    确认解绑吗？
                  </n-popconfirm>
                  <n-button v-else text type="info" :focusable="false" size="small" @click="openBindEmailModal">绑定</n-button>
                </div>
              </div>
            </n-grid-item>
            <n-grid-item>
              <div class="kv-item">
                <div class="kv-label">手机号</div>
                <div class="kv-value">
                  <span v-if="state.userInfo.phone" class="kv-text" :title="state.userInfo.phone">{{ state.userInfo.phone }}</span>
                  <span v-else class="kv-empty">未绑定</span>
                  <n-button text type="info" :focusable="false" size="small" @click="openBindPhoneModal">
                    {{ state.userInfo.phone ? '更换' : '绑定' }}
                  </n-button>
                </div>
              </div>
            </n-grid-item>
          </n-grid>

          <div class="panel-actions">
            <div class="checkin" v-if="appStore().siteConfig.checkIn === '1'">
              <n-tag v-if="checkedIn" type="success" :bordered="false" size="small">
                今日已签到，获得 {{ state.userInfo.checkinAmount }} 积分
              </n-tag>
              <template v-else>
                <span class="checkin-text">
                  今日还未签到，签到可随机获得 {{ appStore().siteConfig.checkInStart }}-{{ appStore().siteConfig.checkInEnd }} 积分
                </span>
                <n-button size="small" type="primary" :loading="state.checkinLoading" :focusable="false"
                          @click="checkinFunc">
                  立即签到
                </n-button>
              </template>
            </div>
            <n-button size="small" :focusable="false" @click="openCdkModal">兑换卡密</n-button>
          </div>
        </section>
      </n-grid-item>

      <n-grid-item span="1 m:2">
        <section class="panel">
          <header class="panel-header">
            <span class="panel-title">通知公告</span>
            <span class="panel-sub" v-if="state.notices.length">{{ state.notices.length }} 条</span>
          </header>
          <div class="panel-body">
            <n-skeleton v-if="state.loading.notices" text :repeat="4"></n-skeleton>
            <n-scrollbar v-else-if="state.notices.length" class="notice-scroll">
              <div class="notice-item" v-for="item in state.notices" :key="item.code">
                <div class="notice-head">
                  <span class="notice-title">{{ item.title }}</span>
                  <span class="notice-date">{{ item.date }}</span>
                </div>
                <div class="notice-content">{{ item.content }}</div>
              </div>
            </n-scrollbar>
            <n-empty v-else size="small" description="暂无公告" class="notice-empty"></n-empty>
          </div>
        </section>
      </n-grid-item>
    </n-grid>

    <section class="panel">
      <header class="panel-header">
        <span class="panel-title">资源统计</span>
        <span class="panel-sub">流量为近 30 天累计</span>
      </header>
      <n-spin :show="state.loading.count">
        <n-grid cols="2 m:4 l:8" :x-gap="8" :y-gap="8" responsive="screen">
          <n-grid-item v-for="s in statItems" :key="s.label">
            <div class="stat-tile">
              <div class="stat-value">{{ s.value }}</div>
              <div class="stat-label">{{ s.label }}</div>
            </div>
          </n-grid-item>
        </n-grid>
      </n-spin>
    </section>

    <section class="panel">
      <header class="panel-header">
        <span class="panel-title">我的权益</span>
        <span class="panel-tools">
          <n-button text type="primary" size="small" :focusable="false" @click="$router.push('/normal/pay')">
            购买会员/续费
          </n-button>
          <n-button v-if="membership.monthTraffic > 0" text type="primary" size="small" :focusable="false"
                    @click="$router.push('/normal/pay?tab=traffic')">
            加购流量包
          </n-button>
        </span>
      </header>
      <div class="benefit-grid">
        <div class="benefit-item">
          <div class="benefit-label">会员套餐</div>
          <div class="benefit-value">{{ membership.free ? '默认套餐（不限）' : (membership.planName || '默认套餐') }}</div>
          <div class="benefit-hint">
            {{ membership.free ? '当前为默认权益，不限隧道与流量' : (membership.expAt ? '至 ' + membership.expAt : '长期有效') }}
          </div>
        </div>
        <div class="benefit-item">
          <div class="benefit-label">隧道数量</div>
          <div class="benefit-value" v-if="membership.tunnelLimit > 0">{{ membership.tunnelUsed || 0 }} / {{ membership.tunnelLimit }} 条</div>
          <div class="benefit-value" v-else>不限</div>
          <n-progress v-if="membership.tunnelLimit > 0" :percentage="tunnelPercent" :show-indicator="false"
                      :height="6" :status="progressStatus(tunnelPercent)"></n-progress>
          <div class="benefit-hint" v-else>当前套餐不限隧道数量</div>
        </div>
        <div class="benefit-item">
          <div class="benefit-label">本月流量（近 30 天）</div>
          <div class="benefit-value" v-if="membership.monthTraffic > 0">{{ membership.monthUsedGB || '0' }} / {{ membership.monthTraffic }} GB</div>
          <div class="benefit-value" v-else>{{ membership.monthUsedGB || '0' }} GB（不限）</div>
          <n-progress v-if="membership.monthTraffic > 0" :percentage="trafficPercent" :show-indicator="false"
                      :height="6" :status="progressStatus(trafficPercent)"></n-progress>
          <div class="benefit-hint" v-if="membership.packGB > 0">已叠加 {{ membership.packGB }} GB 流量包（到期作废）</div>
          <div class="benefit-hint" v-else-if="!membership.monthTraffic">当前套餐不限流量</div>
        </div>
      </div>
    </section>

    <div class="section-head">
      <div class="section-titles">
        <span class="section-title">流量排行</span>
        <span class="panel-sub">下行 | 上行 · 按日统计</span>
      </div>
      <div class="section-tool">
        <DatePicker :max-value="new Date()" @on-before="onRankDate" @on-after="onRankDate"></DatePicker>
      </div>
    </div>

    <n-grid cols="1 m:2" :x-gap="12" :y-gap="12" responsive="screen">
      <n-grid-item v-for="item in rankPanels" :key="item.key">
        <section class="panel">
          <header class="panel-header">
            <span class="panel-title">{{ item.label }}</span>
          </header>
          <RankList :items="item.items" name-field="name" :show-online="item.showOnline"
                    :height="rankListHeight" :loading="state.rankLoading"></RankList>
        </section>
      </n-grid-item>
    </n-grid>

    <section class="panel">
      <header class="panel-header">
        <span class="panel-title">流量使用趋势</span>
        <span class="panel-tools">
          <span class="panel-sub">最近 {{ state.obsDataRange === 1 ? 7 : 30 }} 天</span>
          <n-radio-group size="small" v-model:value="state.obsDataRange">
            <n-radio-button :value="1">7 天</n-radio-button>
            <n-radio-button :value="2">30 天</n-radio-button>
          </n-radio-group>
        </span>
      </header>
      <Obs flat :data="state.obsData" :loading="state.obsLoading" :dark="localStore().darkTheme"
           style="width: 100%"></Obs>
      <div class="panel-footer">
        <div class="footer-cell">
          <span class="footer-label">下行合计</span>
          <span class="footer-value">{{ obsSummary.down }}</span>
        </div>
        <div class="footer-cell">
          <span class="footer-label">上行合计</span>
          <span class="footer-value">{{ obsSummary.up }}</span>
        </div>
      </div>
    </section>

    <Modal
        title="绑定邮箱"
        :show="state.bindEmail.open"
        confirm-text="绑定"
        cancel-text="取消"
        width="500px"
        @on-confirm="bindEmailFunc"
        @on-cancel="closeBindEmailModal"
        :confirm-loading="state.bindEmail.loading"
    >
      <n-form ref="bindEmailRef" :rules="state.bindEmail.dataRules" :model="state.bindEmail.data">
        <n-form-item label="邮箱" path="target">
          <n-input-group>
            <n-input v-model:value="state.bindEmail.data.target" placeholder="请输入邮箱"></n-input>
            <n-button :disabled="state.bindEmail.data.target===''" type="info" @click="genBindEmailCodeFunc"
                      :loading="state.bindEmail.genLoading">
              {{ state.bindEmail.data.key === '' ? '发送' : '重新发送' }}
            </n-button>
          </n-input-group>
        </n-form-item>

        <n-form-item label="验证码" path="code" v-if="state.bindEmail.data.key!==''">
          <n-input :disabled="state.bindEmail.data.key===''" v-model:value="state.bindEmail.data.code"
                   placeholder="请输入验证码"></n-input>
        </n-form-item>
      </n-form>
      <n-alert type="info">绑定邮箱后，如果忘记密码可以通过邮箱重置密码</n-alert>
    </Modal>

    <Modal
        :title="state.userInfo.phone ? '更换手机号' : '绑定手机号'"
        :show="state.bindPhone.open"
        confirm-text="确定"
        cancel-text="取消"
        width="500px"
        @on-confirm="bindPhoneFunc"
        @on-cancel="closeBindPhoneModal"
        :confirm-loading="state.bindPhone.loading"
    >
      <n-form ref="bindPhoneRef" :rules="state.bindPhone.dataRules" :model="state.bindPhone.data">
        <n-form-item label="手机号" path="target">
          <n-input-group>
            <n-input v-model:value="state.bindPhone.data.target" placeholder="请输入手机号"></n-input>
            <n-button :disabled="state.bindPhone.data.target===''" type="info" @click="genBindPhoneCodeFunc"
                      :loading="state.bindPhone.genLoading">
              {{ state.bindPhone.data.key === '' ? '发送' : '重新发送' }}
            </n-button>
          </n-input-group>
        </n-form-item>

        <n-form-item label="验证码" path="code" v-if="state.bindPhone.data.key!==''">
          <n-input :disabled="state.bindPhone.data.key===''" v-model:value="state.bindPhone.data.code"
                   placeholder="请输入验证码"></n-input>
        </n-form-item>
      </n-form>
      <n-alert type="info">手机号可用于短信验证码登录，更换后原手机号将无法登录</n-alert>
    </Modal>

    <Modal
        :show="state.cdk.open"
        title="兑换卡密"
        confirm-text="兑换"
        cancel-text="取消"
        width="460px"
        @on-confirm="cdkFunc"
        @on-cancel="closeCdkModal"
        :confirm-loading="state.cdk.loading"
        mask-close
    >
      <n-form ref="cdkRef" :rules="state.cdk.dataRules" :model="state.cdk.data">
        <n-form-item label="卡密" path="secret">
          <n-input v-model:value.trim="state.cdk.data.secret" placeholder="请输入在发卡平台购买的卡密"></n-input>
        </n-form-item>
      </n-form>
      <n-alert type="info">兑换成功后，积分/会员套餐/流量包立即生效；限时会员到期后自动回落默认套餐。</n-alert>
    </Modal>
  </div>
</template>

<style scoped lang="scss">
.dash-page {
  margin: 20px;
  width: calc(100% - 40px);
  display: flex;
  flex-direction: column;
  gap: 12px;
  box-sizing: border-box;
}

.panel {
  display: flex;
  flex-direction: column;
  height: 100%;
  box-sizing: border-box;
  padding: 14px 16px;
  background: var(--card-color, #fff);
  border: 1px solid var(--border-color, #f0f0f0);
  border-radius: 10px;
  box-shadow: 0 1px 2px rgba(0, 0, 0, .04), 0 2px 6px rgba(0, 0, 0, .03);
}

/* 非栅格容器里的面板按内容高度，不与整页等高 */
.dash-page > .panel {
  height: auto;
}

.panel-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
  margin-bottom: 10px;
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

.panel-tools {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}

.panel-body {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
}

.account-row {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  min-width: 0;
}

.account-name {
  font-size: 16px;
  font-weight: 600;
  line-height: 24px;
  color: var(--text-color-1, #1f2225);
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.kv-grid {
  margin-top: 12px;
}

.kv-item {
  min-width: 0;
}

.kv-label {
  font-size: 12px;
  line-height: 18px;
  color: var(--text-color-3, #999);
}

.kv-value {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  font-size: 13px;
  line-height: 20px;
  color: var(--text-color-1, #1f2225);
}

.kv-value :deep(.n-button) {
  flex-shrink: 0;
}

.kv-text {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.kv-empty {
  color: var(--text-color-3, #999);
}

.panel-actions {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
  margin-top: 14px;
  padding-top: 12px;
  border-top: 1px dashed var(--border-color, #f0f0f0);
}

.checkin {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
  min-width: 0;
}

.checkin-text {
  font-size: 13px;
  line-height: 20px;
  color: var(--text-color-2, #666);
}

.notice-scroll {
  flex: 1;
  min-height: 0;
  max-height: 340px;
}

.notice-item {
  padding: 10px 0;
}

.notice-item:first-child {
  padding-top: 0;
}

.notice-item + .notice-item {
  border-top: 1px dashed var(--border-color, #f0f0f0);
}

.notice-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
}

.notice-title {
  min-width: 0;
  font-size: 13px;
  font-weight: 600;
  line-height: 20px;
  color: var(--text-color-1, #1f2225);
  word-break: break-word;
}

.notice-date {
  flex-shrink: 0;
  font-size: 12px;
  line-height: 18px;
  color: var(--text-color-3, #999);
}

.notice-content {
  margin-top: 4px;
  font-size: 13px;
  line-height: 1.7;
  color: var(--text-color-2, #666);
  white-space: pre-wrap;
  word-break: break-word;
}

.notice-empty {
  padding: 24px 0;
}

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

.benefit-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(200px, 1fr));
  gap: 12px 16px;
}

.benefit-item {
  min-width: 0;
}

.benefit-label {
  font-size: 12px;
  line-height: 18px;
  color: var(--text-color-3, #999);
}

.benefit-value {
  margin: 2px 0 6px;
  font-size: 15px;
  font-weight: 600;
  line-height: 22px;
  color: var(--text-color-1, #1f2225);
  font-variant-numeric: tabular-nums;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.benefit-hint {
  margin-top: 6px;
  font-size: 12px;
  line-height: 18px;
  color: var(--text-color-3, #999);
}

.section-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
}

.section-titles {
  display: flex;
  align-items: baseline;
  gap: 8px;
  flex-wrap: wrap;
}

.section-tool {
  flex-shrink: 0;
}

.section-tool :deep(.n-input-group) {
  width: auto;
}

.section-title {
  font-size: 14px;
  font-weight: 600;
  line-height: 22px;
  color: var(--text-color-1, #1f2225);
}

.panel-footer {
  display: flex;
  gap: 24px;
  margin-top: 8px;
  padding-top: 10px;
  border-top: 1px solid var(--border-color, #f0f0f0);
}

.footer-cell {
  display: flex;
  align-items: baseline;
  gap: 6px;
}

.footer-label {
  font-size: 12px;
  color: var(--text-color-3, #999);
}

.footer-value {
  font-size: 14px;
  font-weight: 600;
  color: var(--text-color-1, #1f2225);
  font-variant-numeric: tabular-nums;
}

@media (max-width: 640px) {
  .panel {
    padding: 12px;
  }

  .stat-value {
    font-size: 18px;
  }

  .notice-scroll {
    max-height: 300px;
  }

  .panel-footer {
    gap: 16px;
  }
}
</style>
