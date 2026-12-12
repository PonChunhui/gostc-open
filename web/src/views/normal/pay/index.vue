<script setup>
import {computed, h, onBeforeMount, onBeforeUnmount, ref, watch} from "vue";
import {useI18n} from "vue-i18n";
import {NTag, NTooltip} from "naive-ui";
import QRCode from "qrcode";
import {apiNormalPayCreate, apiNormalPayQuery, apiNormalPayPage, apiNormalPayOptions} from "../../../api/normal/pay.js";
import AppCard from "../../../layout/components/AppCard.vue";
import SearchCard from "../../../layout/components/SearchCard.vue";
import SearchItem from "../../../layout/components/SearchItem.vue";
import Modal from "../../../components/Modal.vue";
import {requiredRule} from "../../../utils/formDataRule.js";
import {generateButtonGroup, generateTextButton} from "../../../utils/tableHelper.js";
import {useTableBatch, runBatch} from "../../../utils/useTableBatch.js";
import {goToUrl} from "../../../utils/browser.js";

const {t} = useI18n()
const {checkedKeys, onCheck, clear} = useTableBatch()

const providerLabels = computed(() => ({
  sandbox: 'Sandbox',
  '0qpz': t('pay.providerQqpz'),
  alipay: 'Alipay',
  wechat: 'WeChat',
  stripe: 'Stripe',
}))
const options = ref({balance: '0', providers: [], plans: [], presets: []})
const providerOptions = computed(() => options.value.providers.map(p => ({key: p, value: providerLabels.value[p] || p})))
const planOptions = computed(() => options.value.plans.map(p => ({
  key: p.code,
  value: `${p.name}（¥${p.price} / ${p.durationDays > 0 ? t('pay.planDays', {n: p.durationDays}) : t('pay.planPermanent')}）`,
})))
const kindOptions = computed(() => [
  {key: 'recharge', value: t('pay.kindRecharge')},
  {key: 'group', value: t('pay.kindGroup')},
])
const channelOptions = computed(() => [
  {key: 'wxpay', value: t('pay.channelWxpay')},
  {key: 'alipay', value: t('pay.channelAlipay')},
])
const statusOptions = computed(() => [
  {key: 0, value: t('pay.statusPending')},
  {key: 1, value: t('pay.statusPaid')},
  {key: 2, value: t('pay.statusClosed')},
  {key: 3, value: t('pay.statusFailed')},
  {key: 4, value: t('pay.statusRefunded')},
])
const statusMap = () => ({
  0: {type: 'warning', text: t('pay.statusPending')},
  1: {type: 'success', text: t('pay.statusPaid')},
  2: {type: 'default', text: t('pay.statusClosed')},
  3: {type: 'error', text: t('pay.statusFailed')},
  4: {type: 'info', text: t('pay.statusRefunded')},
})
const kindText = (k) => k === 'group' ? t('pay.kindGroup') : t('pay.kindRecharge')

// 金额规则：必填 + 最多两位小数（真实渠道协议要求）
const amountRule = {
  required: true,
  trigger: ['blur', 'input'],
  validator: (rule, value) => {
    if (!value) return new Error(t('pay.amount'))
    if (!/^\d+(\.\d{1,2})?$/.test(String(value))) return new Error(t('pay.amountPrecision'))
    return true
  }
}

const state = ref({
  create: {
    open: false, loading: false,
    data: {amount: '', kind: 'recharge', targetCode: null, provider: null, channel: 'wxpay', subject: ''},
    dataRules: {amount: amountRule, provider: requiredRule(t('pay.provider'))},
  },
  payResult: {open: false, code: '', payUrl: '', payMode: 'redirect', channel: '', amount: '', kind: 'recharge', qrDataUrl: ''},
  table: {searchLoading: false, search: {page: 1, size: 10, status: null}, list: [], total: 0, minWidth: 1580},
})

const loadOptions = async () => {
  const res = await apiNormalPayOptions({})
  options.value = res.data || {balance: '0', providers: [], plans: [], presets: []}
  if (!state.value.create.data.provider && options.value.providers.length) {
    state.value.create.data.provider = options.value.providers[0]
  }
}

// 展示格式化：时间统一 yyyy-MM-dd HH:mm:ss；金额 ¥+两位小数；unix 秒转本地时间
const fmtTime = (v) => String(v || '').replace('T', ' ').slice(0, 19)
const fmtAmount = (v) => '¥' + Number(v || 0).toFixed(2)
const fmtTs = (ts) => {
  if (!ts) return ''
  const d = new Date(ts * 1000)
  const p = (n) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`
}
const channelText = (c) => c === 'wxpay' ? t('pay.channelWxpay') : c === 'alipay' ? t('pay.channelAlipay') : ''

const tableColumns = computed(() => [
  {type: 'selection', fixed: 'left', width: 50},
  {title: t('pay.orderCode'), key: 'Code', width: 280, ellipsis: {tooltip: true}},
  {title: t('pay.subject'), key: 'Subject', width: 160, ellipsis: {tooltip: true}},
  {title: t('pay.kind'), key: 'Kind', width: 90, render: (row) => kindText(row.Kind)},
  {title: t('pay.amount'), key: 'Amount', width: 100, align: 'right', render: (row) => fmtAmount(row.Amount)},
  {
    title: t('pay.provider'), key: 'Provider', width: 140, ellipsis: {tooltip: true},
    render: (row) => {
      const label = providerLabels.value[row.Provider] || row.Provider
      const ch = channelText(row.Channel)
      return ch ? `${label} · ${ch}` : label
    }
  },
  {
    title: t('common.status'), key: 'Status', width: 100, render(row) {
      const m = statusMap()[row.Status] || statusMap()[0]
      const tag = h(NTag, {size: 'small', type: m.type}, {default: () => m.text})
      // 待支付订单悬浮提示支付截止时间，避免用户不知道 30 分钟有效期
      if (row.Status === 0 && row.ExpAt > 0) {
        return h(NTooltip, {trigger: 'hover'}, {
          trigger: () => tag,
          default: () => t('pay.expireHint', {time: fmtTs(row.ExpAt)}),
        })
      }
      return tag
    }
  },
  {title: t('pay.payAt'), key: 'PayAt', width: 150, render: (row) => fmtTs(row.PayAt) || '—'},
  {title: t('common.createdAt'), key: 'CreatedAt', width: 150, render: (row) => fmtTime(row.CreatedAt)},
  {title: t('pay.tradeNo'), key: 'TradeNo', width: 220, ellipsis: {tooltip: true}, render: (row) => row.TradeNo || '—'},
  {
    title: t('common.operate'), key: 'operator', width: 140, fixed: 'right', render(row) {
      const buttons = [generateTextButton(t('pay.queryOrder'), row, queryFunc, 'info')]
      if (row.Status === 0) {
        buttons.push(generateTextButton(t('pay.gotoPay'), row, gotoPayFunc, 'success'))
      }
      return generateButtonGroup(...buttons)
    }
  },
])

const refreshTable = () => pageFunc()
const searchTable = () => { state.value.table.search.page = 1; pageFunc() }
const pageFunc = async () => {
  try {
    state.value.table.searchLoading = true
    const res = await apiNormalPayPage(state.value.table.search)
    state.value.table.list = res.data.list || []
    state.value.table.total = res.data.total || 0
  } finally { state.value.table.searchLoading = false }
}

const openCreate = () => {
  state.value.create.data = {
    amount: '', kind: 'recharge', targetCode: null,
    provider: options.value.providers[0] || null, channel: 'wxpay', subject: '',
  }
  state.value.create.open = true
}
const closeCreate = () => { state.value.create.open = false }
const onKindChange = (kind) => {
  state.value.create.data.kind = kind
  state.value.create.data.targetCode = null
  state.value.create.data.amount = ''
}
const onPlanChange = (code) => {
  state.value.create.data.targetCode = code
  const plan = options.value.plans.find(p => p.code === code)
  state.value.create.data.amount = plan ? plan.price : ''
}
const usePreset = (n) => { state.value.create.data.amount = String(n) }

// 微信内移动端：wxpay 走收银台跳转（is_mobile），其余场景扫码
const isWechatMobile = () => /MicroMessenger/i.test(navigator.userAgent) && /Mobile|Android|iPhone/i.test(navigator.userAgent)

const createRef = ref()
const createFunc = () => {
  createRef.value.validate(async valid => {
    if (!valid) {
      try {
        state.value.create.loading = true
        const payload = {...state.value.create.data}
        if (payload.provider === '0qpz' && isWechatMobile()) payload.isMobile = 1
        const res = await apiNormalPayCreate(payload)
        closeCreate()
        state.value.payResult = {
          open: true, code: res.data.code, payUrl: res.data.payUrl,
          payMode: res.data.payMode || 'redirect', channel: res.data.channel || payload.channel,
          amount: res.data.amount, kind: payload.kind, qrDataUrl: '',
        }
        searchTable()
        startPolling()
      } finally { state.value.create.loading = false }
    }
  })
}

// 二维码渲染：payMode=qrcode 时把支付串转成二维码图片
watch(() => [state.value.payResult.open, state.value.payResult.payUrl, state.value.payResult.payMode], async ([open, url, mode]) => {
  if (open && mode === 'qrcode' && url) {
    try {
      state.value.payResult.qrDataUrl = await QRCode.toDataURL(url, {width: 220, margin: 1})
    } catch (e) {
      state.value.payResult.qrDataUrl = ''
    }
  }
})

// 支付结果轮询：扫码/跳转完成支付后，这里自动感知到账。
let pollTimer = null
const checkPaid = async () => {
  if (!state.value.payResult.code) return false
  const res = await apiNormalPayQuery({code: state.value.payResult.code})
  if (res.data && res.data.Status === 1) {
    stopPolling()
    state.value.payResult.open = false
    $message.create(state.value.payResult.kind === 'group' ? t('pay.groupPaidSuccess') : t('pay.paidSuccess'), {type: 'success'})
    searchTable()
    loadOptions()
    return true
  }
  return false
}
const startPolling = () => {
  stopPolling()
  pollTimer = setInterval(() => { checkPaid().catch(() => {}) }, 5000)
}
const stopPolling = () => {
  if (pollTimer) { clearInterval(pollTimer); pollTimer = null }
}
const closePayResult = () => { state.value.payResult.open = false; stopPolling() }
const payResultConfirm = async () => {
  if (state.value.payResult.payMode === 'qrcode') {
    await checkPaid().catch(() => {})
  } else if (state.value.payResult.payUrl) {
    goToUrl(state.value.payResult.payUrl)
  }
}
// 订单行「去支付」：查单取最新支付链接；扫码订单重开二维码弹窗，跳转订单开新标签。
const gotoPayFunc = async (row) => {
  const res = await apiNormalPayQuery({code: row.Code})
  searchTable()
  const order = res.data
  if (order && order.Status === 0 && order.PayUrl) {
    if (order.PayMode === 'qrcode') {
      state.value.payResult = {
        open: true, code: order.Code, payUrl: order.PayUrl, payMode: 'qrcode',
        channel: order.Channel, amount: order.Amount, kind: order.Kind, qrDataUrl: '',
      }
      startPolling()
    } else {
      goToUrl(order.PayUrl)
    }
  }
}
const queryFunc = async (row) => {
  const res = await apiNormalPayQuery({code: row.Code})
  const order = res.data
  const wasPending = row.Status === 0
  searchTable()
  if (!order) return
  // 查单结果显式反馈：状态无变化时也要让用户看到查询结论
  if (order.Status === 1) {
    if (wasPending) {
      $message.create(order.Kind === 'group' ? t('pay.groupPaidSuccess') : t('pay.paidSuccess'), {type: 'success'})
    } else {
      $message.create(t('pay.queryResultPaid'), {type: 'success'})
    }
    loadOptions()
  } else if (order.Status === 0) {
    $message.create(t('pay.queryResultPending'), {type: 'info'})
  } else if (order.Status === 2) {
    $message.create(t('pay.queryResultClosed'), {type: 'warning'})
  } else if (order.Status === 3) {
    $message.create(t('pay.queryResultFailed'), {type: 'error'})
  } else if (order.Status === 4) {
    $message.create(t('pay.queryResultRefunded'), {type: 'info'})
  }
}
const batchQuery = () => {
  runBatch(t, checkedKeys.value, (code) => apiNormalPayQuery({code}), () => { clear(); searchTable() },
      {title: t('common.batchQuery'), content: t('common.batchQueryConfirm', {n: checkedKeys.value.length}), type: 'info'})
}

onBeforeMount(() => { pageFunc(); loadOptions() })
onBeforeUnmount(() => { stopPolling() })
</script>

<template>
  <div>
    <SearchCard :show-border="false" space>
      <SearchItem type="select" :label-width="60" :label="t('common.status')" :options="statusOptions"
                  :options-key-value="{key:'key',value:'value'}" clearable
                  @onChange="value => state.table.search.status = value"/>
      <SearchItem type="custom">
        <n-space>
          <n-button type="info" :focusable="false" @click="searchTable">{{ t('common.search') }}</n-button>
          <n-button type="info" :focusable="false" @click="refreshTable">{{ t('common.refresh') }}</n-button>
          <n-button type="success" :focusable="false" :disabled="!options.providers.length" @click="openCreate">{{ t('pay.createOrder') }}</n-button>
        </n-space>
      </SearchItem>
    </SearchCard>

    <AppCard :show-border="false">
      <n-space align="center" justify="space-between">
        <n-statistic :label="t('pay.balance')" :value="options.balance"/>
        <n-alert v-if="!options.providers.length" type="warning" :show-icon="false">{{ t('pay.noProvider') }}</n-alert>
      </n-space>
    </AppCard>

    <AppCard :show-border="false" v-if="checkedKeys.length">
      <n-space align="center">
        <span>{{ t('common.selected', {n: checkedKeys.length}) }}</span>
        <n-button size="small" type="info" :focusable="false" @click="batchQuery">{{ t('common.batchQuery') }}</n-button>
        <n-button size="small" :focusable="false" @click="clear">{{ t('common.clearSelection') }}</n-button>
      </n-space>
    </AppCard>
    <AppCard>
      <n-data-table remote :columns="tableColumns" :data="state.table.list" :bordered="false"
                    :loading="state.table.searchLoading" :scroll-x="state.table.minWidth"
                    :row-key="row => row.Code" :checked-row-keys="checkedKeys"
                    @update:checked-row-keys="onCheck">
        <template #empty>
          <n-empty :description="t('common.noData')"/>
        </template>
      </n-data-table>
    </AppCard>
    <AppCard :show-border="false">
      <n-pagination :page-size="state.table.search.size" :page="state.table.search.page"
                    :item-count="state.table.total" :simple="true"
                    :on-update-page="(val) => {state.table.search.page = val;refreshTable()}"
                    :on-update-page-size="(val) => {state.table.search.size = val;refreshTable()}"/>
    </AppCard>

    <Modal :show="state.create.open" :title="t('pay.createOrder')" width="440px" :confirm-text="t('pay.createOrder')"
           :cancel-text="t('common.cancel')" :confirm-loading="state.create.loading"
           @on-confirm="createFunc" @on-cancel="closeCreate" mask-close>
      <n-alert type="info" :show-icon="false" style="margin-bottom:12px">{{ t('pay.sandboxHint') }}</n-alert>
      <n-form ref="createRef" :rules="state.create.dataRules" :model="state.create.data">
        <n-form-item path="kind" :label="t('pay.kind')">
          <n-select :value="state.create.data.kind" :options="kindOptions"
                    :label-field="'value'" :value-field="'key'"
                    @update:value="onKindChange"/>
        </n-form-item>
        <n-form-item v-if="state.create.data.kind==='group'" path="targetCode" :label="t('pay.plan')">
          <n-select :value="state.create.data.targetCode" :options="planOptions"
                    :label-field="'value'" :value-field="'key'" :placeholder="t('pay.selectPlan')"
                    @update:value="onPlanChange"/>
        </n-form-item>
        <n-form-item path="amount" :label="t('pay.amount')">
          <n-input v-model:value.trim="state.create.data.amount" :disabled="state.create.data.kind==='group'"/>
        </n-form-item>
        <n-form-item v-if="state.create.data.kind==='recharge' && options.presets.length" :label="t('pay.presets')" :show-feedback="false">
          <n-space>
            <n-button v-for="n in options.presets" :key="n" size="small" :focusable="false"
                      :type="state.create.data.amount===String(n) ? 'primary' : 'default'"
                      @click="usePreset(n)">{{ n }}</n-button>
          </n-space>
        </n-form-item>
        <n-form-item path="provider" :label="t('pay.provider')">
          <n-select v-model:value="state.create.data.provider" :options="providerOptions"
                    :label-field="'value'" :value-field="'key'"/>
        </n-form-item>
        <n-form-item v-if="state.create.data.provider==='0qpz'" path="channel" :label="t('pay.channel')">
          <n-select v-model:value="state.create.data.channel" :options="channelOptions"
                    :label-field="'value'" :value-field="'key'"/>
        </n-form-item>
        <n-form-item path="subject" :label="t('pay.subject')">
          <n-input v-model:value.trim="state.create.data.subject"/>
        </n-form-item>
      </n-form>
    </Modal>

    <Modal :show="state.payResult.open" :title="t('pay.payUrl')" width="480px"
           :confirm-text="state.payResult.payMode==='qrcode' ? t('pay.iPaid') : t('pay.gotoPay')"
           :cancel-text="t('common.close')" @on-confirm="payResultConfirm" @on-cancel="closePayResult" mask-close>
      <n-space vertical align="center">
        <span>{{ t('pay.amount') }}: {{ state.payResult.amount }}</span>
        <template v-if="state.payResult.payMode==='qrcode'">
          <img v-if="state.payResult.qrDataUrl" :src="state.payResult.qrDataUrl" alt="pay qrcode"
               style="width:220px;height:220px;border:1px solid #efeff5;border-radius:8px"/>
          <n-spin v-else :size="40"/>
          <n-alert type="success" :show-icon="false">
            {{ state.payResult.channel==='alipay' ? t('pay.scanHintAlipay') : t('pay.scanHintWxpay') }}
          </n-alert>
        </template>
        <n-input v-else :value="state.payResult.payUrl" readonly type="textarea" :autosize="{minRows:2,maxRows:4}"/>
        <n-alert type="info" :show-icon="false">{{ t('pay.waitingPay') }}</n-alert>
      </n-space>
    </Modal>
  </div>
</template>

<style scoped lang="scss">
</style>
