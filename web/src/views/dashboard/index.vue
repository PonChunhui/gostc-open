<script setup>
import {resizeDirective} from '../../utils/resize.js'
import {computed, onBeforeMount, ref, watch} from "vue";
import {appStore} from "../../store/app.js";
import AppCard from "../../layout/components/AppCard.vue";
import Obs from "../../components/Obs.vue";
import {apiNormalSystemNoticeList} from "../../api/normal/system_notice.js";
import {localStore} from "../../store/local.js";
import Modal from "../../components/Modal.vue";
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
import {NButton, NPopconfirm} from "naive-ui";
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
import Online from "../../icon/online.vue";
import DatePicker from "../../components/DatePicker.vue";

const vResize = resizeDirective

const state = ref({
  baseUrl: window.location.protocol + '//' + window.location.host,
  userInfo: {},
  gost: {},
  notices: [],
  checkinLoading: false,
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

const cardStyleComputed = computed(() => {
  return {
    borderColor: 'var(--border-color)',
    background: 'var(--card-color)',
    borderRadius: 'var(--border-radius)',
    borderWidth: '1px',
    borderStyle: 'solid',
    // border: '1px solid ' + (localStore().darkTheme ? 'rgba(255, 255, 255, 0.09)' : 'rgb(239, 239, 245)')
  }
})

const gridColsComputed = computed(() => {
  if (appStore().width > 768) {
    return 2
  }
  return 1
})

// 个人信息基本信息描述列数：宽屏双列充分利用横向空间，窄屏单列
const infoColsComputed = computed(() => (appStore().width > 768 ? 2 : 1))
// 资源统计瓦片列数：宽屏四列两行，窄屏两列
const statColsComputed = computed(() => (appStore().width > 768 ? 4 : 2))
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

const noticeListFunc = async () => {
  try {
    let res = await apiNormalSystemNoticeList()
    state.value.notices = res.data || []
  } finally {

  }
}

const countFunc = async () => {
  try {
    let res = await apiNormalDashboardCount()
    state.value.gost = res.data
  } finally {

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

const checkinFunc = async () => {
  try {
    state.value.checkinLoading = true
    await apiAuthUserCheckin()
    let res = await apiAuthUserInfo()
    state.value.userInfo = res.data
    appStore().userInfo = res.data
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
        let userRes = await apiAuthUserInfo()
        state.value.userInfo = userRes.data
        appStore().userInfo = userRes.data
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

watch(() => ({type: state.value.obsDataRange}), () => {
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
  obsUserMonthFunc()
  let date = new Date()
  clientObsDateFunc(date)
  clientHostObsDateFunc(date)
  clientForwardObsDateFunc(date)
  clientTunnelObsDateFunc(date)
})

const alertSystemConfigBaseUrl = computed(() => {
  if (appStore().userInfo.admin === 1) {
    return appStore().siteConfig.baseUrl !== state.value.baseUrl;
  } else {
    return false
  }
})

const heightSync = ref(0)
const userInfoResize = (arg) => {
  heightSync.value = arg.height
}

</script>

<template>
  <div>
    <AppCard :show-border="false" no-padding>
      <n-grid :cols="gridColsComputed" :x-gap="12" :y-gap="12">
        <n-grid-item>
          <n-el tag="div" :style="cardStyleComputed" class="dash-card">
            <div v-resize="userInfoResize">
              <n-h4 style="font-weight: bold">个人信息</n-h4>
              <n-descriptions :column="infoColsComputed" label-placement="left" label-class="userinfo-label">
                <n-descriptions-item label="账号">{{ state.userInfo.account }}</n-descriptions-item>
                <n-descriptions-item label="积分">{{ state.userInfo.amount }}</n-descriptions-item>
                <n-descriptions-item label="会员套餐">
                  <template v-if="state.userInfo.groupName">
                    {{ state.userInfo.groupName }}
                    <n-tag size="small" :bordered="false" type="info" style="margin-left: 6px">
                      {{ state.userInfo.groupExpAt ? `至 ${state.userInfo.groupExpAt}` : '永久' }}
                    </n-tag>
                  </template>
                  <template v-else>默认</template>
                </n-descriptions-item>
                <n-descriptions-item label="注册时间">{{ state.userInfo.createdAt }}</n-descriptions-item>
                <n-descriptions-item label="邮箱" v-if="state.userInfo.email!==''">
                  {{ state.userInfo.email }}
                  <n-popconfirm
                      :on-positive-click="unBindEmailFunc"
                      :positive-button-props="{loading:state.unBindEmailLoading}">
                    <template #trigger>
                      <n-button text type="info" :focusable="false" size="small">解绑</n-button>
                    </template>
                    确认解绑吗？
                  </n-popconfirm>
                </n-descriptions-item>
                <n-descriptions-item label="邮箱" v-if="state.userInfo.email===''">
                  <n-button text type="info" :focusable="false" size="small" @click="openBindEmailModal">绑定</n-button>
                </n-descriptions-item>
                <n-descriptions-item label="手机号" v-if="state.userInfo.phone">
                  {{ state.userInfo.phone }}
                  <n-button text type="info" :focusable="false" size="small" @click="openBindPhoneModal">更换</n-button>
                </n-descriptions-item>
                <n-descriptions-item label="手机号" v-else>
                  <n-button text type="info" :focusable="false" size="small" @click="openBindPhoneModal">绑定</n-button>
                </n-descriptions-item>
              </n-descriptions>

              <n-space vertical :size="10" style="margin-top: 14px">
                <n-spin v-if="appStore().siteConfig.checkIn==='1'" :show="state.checkinLoading">
                  <n-tag type="info" :bordered="false" v-if="state.userInfo.checkinAmount!=='0'">
                    今日已签到，获取{{ state.userInfo?.checkinAmount }}积分
                  </n-tag>
                  <n-alert type="info" v-else>
                    {{
                      `今日还未进行签到，签到可随机获得${appStore().siteConfig.checkInStart}-${appStore().siteConfig.checkInEnd}积分，`
                    }}
                    <n-button
                        text
                        type="info"
                        size="small"
                        :focusable="false"
                        @click="checkinFunc">
                      点击
                    </n-button>
                    进行签到
                  </n-alert>
                </n-spin>
                <div>
                  <n-button type="info" size="small" :focusable="false" @click="openCdkModal">兑换卡密</n-button>
                </div>
              </n-space>

              <n-divider title-placement="left" style="margin: 18px 0 12px">
                <span class="section-title">资源统计</span>
              </n-divider>
              <n-grid :cols="statColsComputed" :x-gap="8" :y-gap="8">
                <n-grid-item v-for="s in statItems" :key="s.label">
                  <div class="stat-tile">
                    <div class="stat-value">{{ s.value }}</div>
                    <div class="stat-label">{{ s.label }}</div>
                  </div>
                </n-grid-item>
              </n-grid>

              <n-alert
                  v-if="state.gost.groupName"
                  type="info"
                  :bordered="false"
                  style="margin-top: 12px"
                  title="我的权益"
              >
                <n-space vertical :size="4">
                  <span>会员套餐：{{ state.gost.groupName || '免费（不限）' }}</span>
                  <span v-if="state.userInfo.groupExpAt">到期时间：{{ state.userInfo.groupExpAt }}（续费会员自动恢复隧道）</span>
                  <span>隧道数量：{{ state.gost.tunnelUsed }} / {{ state.gost.tunnelLimit > 0 ? state.gost.tunnelLimit + ' 条' : '不限' }}</span>
                  <span>每月流量(近30天)：{{ flowFormat(state.gost.monthTrafficUsed) }} / {{ state.gost.monthTrafficLimit > 0 ? state.gost.monthTrafficLimit + ' GB' : '不限' }}</span>
                  <span v-if="state.userInfo.membership && state.userInfo.membership.packGB > 0">流量包：+{{ state.userInfo.membership.packGB }} GB（到期作废）</span>
                  <n-space :size="4">
                    <n-button size="tiny" type="primary" quaternary :focusable="false" @click="$router.push('/normal/pay')">购买会员/续费</n-button>
                    <n-button size="tiny" type="primary" quaternary :focusable="false" @click="$router.push('/normal/pay?tab=traffic')">加购流量包</n-button>
                  </n-space>
                </n-space>
              </n-alert>
            </div>
          </n-el>
        </n-grid-item>
        <n-grid-item>
          <n-el tag="div" :style="cardStyleComputed" class="dash-card">
              <n-h4 style="font-weight: bold">通知公告</n-h4>
              <n-scrollbar :style="{maxHeight:heightSync-44+'px'}">
                <n-alert style="margin-bottom: 8px" type="info" v-for="(item,index) in state.notices" :key="item.code"
                         :bordered="false">
                  <template #header>
                    <div style="display: flex;justify-content: space-between;flex-direction: column;line-height: 1.5">
                      <span style="font-weight: bold">{{ item.title }}</span>
                      <span style="font-size: 0.8em">{{ item.date }}</span>
                    </div>
                  </template>
                  <span v-for="(content,contentIndex) in item.content.split('\n')" :key="contentIndex">
                    <br v-if="contentIndex!==0">
                    {{ content }}
                  </span>
                </n-alert>
              </n-scrollbar>
          </n-el>
        </n-grid-item>

        <n-grid-item>
          <n-el tag="div" :style="cardStyleComputed">
            <n-card size="small" :content-style="{padding:'6px 16px !important'}">
              <template #header>
                <n-space justify="space-between" align="center">
                  <span>客户端流量排行 ( IN | OUT )</span>
                  <DatePicker :max-value="new Date()" @on-before="args => clientObsDateFunc(args)"
                              @on-after="args => clientObsDateFunc(args)"></DatePicker>
                </n-space>
              </template>
              <n-scrollbar style="height: 300px">
                <n-list v-if="state.clientObsDate?.length">
                  <n-list-item v-for="(obs,index) in state.clientObsDate">
                    <div style="display: flex;justify-content: space-between;align-items: center">
                      <div style="width: 50px">{{ index + 1 }}</div>
                      <div style="flex: 1">
                        <Online :online="obs.online === 1"></Online>
                        {{ obs.name }}
                      </div>
                      <div>
                        <span>{{ flowFormat(obs.inputBytes) }}</span>
                        <n-divider vertical></n-divider>
                        <span>{{ flowFormat(obs.outputBytes) }}</span>
                      </div>
                    </div>
                  </n-list-item>
                </n-list>
                <n-empty v-else style="width: 100%;" description="暂无数据"></n-empty>
              </n-scrollbar>
            </n-card>
          </n-el>
        </n-grid-item>

        <n-grid-item>
          <n-el tag="div" :style="cardStyleComputed">
            <n-card size="small" :content-style="{padding:'6px 16px !important'}">
              <template #header>
                <n-space justify="space-between" align="center">
                  <span>域名解析流量排行 ( IN | OUT )</span>
                  <DatePicker :max-value="new Date()" @on-before="args => clientHostObsDateFunc(args)"
                              @on-after="args => clientHostObsDateFunc(args)"></DatePicker>
                </n-space>
              </template>
              <n-scrollbar style="height: 300px">
                <n-list v-if="state.clientHostObsDate?.length">
                  <n-list-item v-for="(obs,index) in state.clientHostObsDate">
                    <div style="display: flex;justify-content: space-between;align-items: center">
                      <div style="width: 50px">{{ index + 1 }}</div>
                      <div style="flex: 1">
                        {{ obs.name }}
                      </div>
                      <div>
                        <span>{{ flowFormat(obs.inputBytes) }}</span>
                        <n-divider vertical></n-divider>
                        <span>{{ flowFormat(obs.outputBytes) }}</span>
                      </div>
                    </div>
                  </n-list-item>
                </n-list>
                <n-empty v-else style="width: 100%;" description="暂无数据"></n-empty>
              </n-scrollbar>
            </n-card>
          </n-el>
        </n-grid-item>

        <n-grid-item>
          <n-el tag="div" :style="cardStyleComputed">
            <n-card size="small" :content-style="{padding:'6px 16px !important'}">
              <template #header>
                <n-space justify="space-between" align="center">
                  <span>端口转发流量排行 ( IN | OUT )</span>
                  <DatePicker :max-value="new Date()" @on-before="args => clientForwardObsDateFunc(args)"
                              @on-after="args => clientForwardObsDateFunc(args)"></DatePicker>
                </n-space>
              </template>
              <n-scrollbar style="height: 300px">
                <n-list v-if="state.clientForwardObsDate?.length">
                  <n-list-item v-for="(obs,index) in state.clientForwardObsDate">
                    <div style="display: flex;justify-content: space-between;align-items: center">
                      <div style="width: 50px">{{ index + 1 }}</div>
                      <div style="flex: 1">
                        {{ obs.name }}
                      </div>
                      <div>
                        <span>{{ flowFormat(obs.inputBytes) }}</span>
                        <n-divider vertical></n-divider>
                        <span>{{ flowFormat(obs.outputBytes) }}</span>
                      </div>
                    </div>
                  </n-list-item>
                </n-list>
                <n-empty v-else style="width: 100%;" description="暂无数据"></n-empty>
              </n-scrollbar>
            </n-card>
          </n-el>
        </n-grid-item>

        <n-grid-item>
          <n-el tag="div" :style="cardStyleComputed">
            <n-card size="small" :content-style="{padding:'6px 16px !important'}">
              <template #header>
                <n-space justify="space-between" align="center">
                  <span>私有隧道流量排行 ( IN | OUT )</span>
                  <DatePicker :max-value="new Date()" @on-before="args => clientTunnelObsDateFunc(args)"
                              @on-after="args => clientTunnelObsDateFunc(args)"></DatePicker>
                </n-space>
              </template>
              <n-scrollbar style="height: 300px">
                <n-list v-if="state.clientTunnelObsDate?.length">
                  <n-list-item v-for="(obs,index) in state.clientTunnelObsDate">
                    <div style="display: flex;justify-content: space-between;align-items: center">
                      <div style="width: 50px">{{ index + 1 }}</div>
                      <div style="flex: 1">
                        {{ obs.name }}
                      </div>
                      <div>
                        <span>{{ flowFormat(obs.inputBytes) }}</span>
                        <n-divider vertical></n-divider>
                        <span>{{ flowFormat(obs.outputBytes) }}</span>
                      </div>
                    </div>
                  </n-list-item>
                </n-list>
                <n-empty v-else style="width: 100%;" description="暂无数据"></n-empty>
              </n-scrollbar>
            </n-card>
          </n-el>
        </n-grid-item>

        <n-grid-item :span="gridColsComputed">
          <n-el tag="div" :style="cardStyleComputed" class="dash-card trend-card">
              <n-space justify="space-between">
                <n-h4 style="font-weight: bold">最近{{ state.obsDataRange === 1 ? '7' : '30' }}天流量使用趋势</n-h4>
                <n-radio-group size="small" v-model:value="state.obsDataRange">
                  <n-radio-button :value="1">最近7天</n-radio-button>
                  <n-radio-button :value="2">最近30天</n-radio-button>
                </n-radio-group>
              </n-space>
              <Obs flat :data="state.obsData" :loading="state.obsLoading" :dark="localStore().darkTheme"
                   style="width: 100%"></Obs>
          </n-el>
        </n-grid-item>
      </n-grid>
    </AppCard>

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
.dash-card {
  height: 100%;
  padding: 12px 16px;
  box-sizing: border-box;
}

.trend-card {
  min-height: 300px;
}

:deep(.userinfo-label) {
  font-weight: bold !important;
  font-size: 14px !important;
}
:deep(.n-card){
  border: none;
}
.section-title {
  font-size: 13px;
  font-weight: 600;
  opacity: 0.7;
}
.stat-tile {
  padding: 8px 12px;
  border-radius: 6px;
  background: var(--action-color, rgba(128, 128, 128, 0.06));
}
.stat-value {
  font-size: 18px;
  font-weight: 600;
  line-height: 1.3;
  font-variant-numeric: tabular-nums;
}
.stat-label {
  margin-top: 2px;
  font-size: 12px;
  opacity: 0.65;
}
</style>