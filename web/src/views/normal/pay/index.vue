<script setup>
import {computed, h, onBeforeMount, onBeforeUnmount, ref, watch} from "vue";
import {useI18n} from "vue-i18n";
import {useRoute} from "vue-router";
import {NTag, NTooltip} from "naive-ui";
import QRCode from "qrcode";
import {apiNormalPayCreate, apiNormalPayQuery, apiNormalPayPage, apiNormalPayOptions, apiNormalPayBuyPlanPoints} from "../../../api/normal/pay.js";
import {apiNormalTrafficList, apiNormalTrafficBuyPoints} from "../../../api/normal/traffic.js";
import AppCard from "../../../layout/components/AppCard.vue";
import SearchCard from "../../../layout/components/SearchCard.vue";
import SearchItem from "../../../layout/components/SearchItem.vue";
import Modal from "../../../components/Modal.vue";
import {requiredRule} from "../../../utils/formDataRule.js";
import {generateButtonGroup, generateTextButton} from "../../../utils/tableHelper.js";
import {useTableBatch, runBatch} from "../../../utils/useTableBatch.js";
import {goToUrl} from "../../../utils/browser.js";

const {t} = useI18n()
const route = useRoute()
const {checkedKeys, onCheck, clear} = useTableBatch()

const providerLabels = computed(() => ({
  sandbox: 'Sandbox',
  '0qpz': t('pay.providerQqpz'),
  alipay: 'Alipay',
  wechat: 'WeChat',
  stripe: 'Stripe',
}))
const options = ref({balance: '0', providers: [], plans: [], presets: []})
const packs = ref({packs: [], active: [], activeGB: 0, validDays: 30})
const tab = ref(['traffic', 'recharge'].includes(route.query.tab) ? route.query.tab : 'membership')
const provider = ref(null)
const channel = ref('wxpay')
const tierSel = ref({})
const rechargeAmount = ref('')
const buying = ref(false)

const providerOptions = computed(() => options.value.providers.map(p => ({key: p, value: providerLabels.value[p] || p})))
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
const kindText = (k) => k === 'group' ? t('pay.kindGroup') : k === 'traffic' ? t('pay.kindTraffic') : t('pay.kindRecharge')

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
  payResult: {open: false, code: '', payUrl: '', payMode: 'redirect', channel: '', amount: '', kind: 'recharge', qrDataUrl: ''},
  table: {searchLoading: false, search: {page: 1, size: 10, status: null}, list: [], total: 0, minWidth: 1348},
})

const loadOptions = async () => {
  const res = await apiNormalPayOptions({})
  options.value = res.data || {balance: '0', providers: [], plans: [], presets: []}
  if (!provider.value && options.value.providers.length) {
    provider.value = options.value.providers[0]
  }
}
const loadPacks = async () => {
  const res = await apiNormalTrafficList({})
  packs.value = res.data || {packs: [], active: [], activeGB: 0, validDays: 30}
}

// ---- 表格 ----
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
  {title: t('pay.orderCode'), key: 'Code', width: 176, ellipsis: {tooltip: true}},
  {title: t('pay.subject'), key: 'Subject', width: 120, ellipsis: {tooltip: true}},
  {title: t('pay.kind'), key: 'Kind', width: 80, render: (row) => kindText(row.Kind)},
  {title: t('pay.amount'), key: 'Amount', width: 85, align: 'right', render: (row) => fmtAmount(row.Amount)},
  {
    title: t('pay.provider'), key: 'Provider', width: 132, ellipsis: {tooltip: true},
    render: (row) => {
      const label = providerLabels.value[row.Provider] || row.Provider
      const ch = channelText(row.Channel)
      return ch ? `${label} · ${ch}` : label
    }
  },
  {
    title: t('common.status'), key: 'Status', width: 85, render(row) {
      const m = statusMap()[row.Status] || statusMap()[0]
      const tag = h(NTag, {size: 'small', type: m.type}, {default: () => m.text})
      if (row.Status === 0 && row.ExpAt > 0) {
        return h(NTooltip, {trigger: 'hover'}, {
          trigger: () => tag,
          default: () => t('pay.expireHint', {time: fmtTs(row.ExpAt)}),
        })
      }
      return tag
    }
  },
  {title: t('pay.payAt'), key: 'PayAt', width: 160, render: (row) => fmtTs(row.PayAt) || '—'},
  {title: t('common.createdAt'), key: 'CreatedAt', width: 165, render: (row) => fmtTime(row.CreatedAt)},
  {title: t('pay.tradeNo'), key: 'TradeNo', width: 200, ellipsis: {tooltip: true}, render: (row) => row.TradeNo || '—'},
  {
    title: t('common.operate'), key: 'operator', width: 90, fixed: 'right', render(row) {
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

// ---- 购买 ----
const refreshAll = () => { loadOptions(); loadPacks(); searchTable() }
const selectedTier = (plan) => (plan.tiers || []).find(x => x.code === tierSel.value[plan.code])
const isWechatMobile = () => /MicroMessenger/i.test(navigator.userAgent) && /Mobile|Android|iPhone/i.test(navigator.userAgent)

const cashOrder = async (kind, targetCode, amount, subject) => {
  if (!provider.value) { $message.create(t('pay.noProvider'), {type: 'warning'}); return }
  try {
    buying.value = true
    const payload = {amount: String(amount), kind, targetCode, provider: provider.value, subject}
    if (provider.value === '0qpz') {
      payload.channel = channel.value
      if (isWechatMobile()) payload.isMobile = 1
    }
    const res = await apiNormalPayCreate(payload)
    state.value.payResult = {
      open: true, code: res.data.code, payUrl: res.data.payUrl,
      payMode: res.data.payMode || 'redirect', channel: res.data.channel || channel.value,
      amount: res.data.amount, kind, qrDataUrl: '',
    }
    searchTable()
    startPolling()
  } finally { buying.value = false }
}

const buyMembershipCash = (plan) => {
  const tier = selectedTier(plan)
  if (!tier) { $message.create(t('pay.selectTierFirst'), {type: 'warning'}); return }
  cashOrder('group', tier.code, tier.price, tier.name)
}
const buyMembershipPoints = async (plan) => {
  const tier = selectedTier(plan)
  if (!tier) { $message.create(t('pay.selectTierFirst'), {type: 'warning'}); return }
  try {
    buying.value = true
    await apiNormalPayBuyPlanPoints({code: tier.code})
    $message.create(t('pay.pointsBuySuccess'), {type: 'success'})
    refreshAll()
  } finally { buying.value = false }
}
const buyPackCash = (pack) => cashOrder('traffic', pack.id, pack.price, `流量包 ${pack.gb}GB`)
const buyPackPoints = async (pack) => {
  try {
    buying.value = true
    await apiNormalTrafficBuyPoints({id: pack.id})
    $message.create(t('pay.pointsBuySuccess'), {type: 'success'})
    refreshAll()
  } finally { buying.value = false }
}
const rechargeFunc = async () => {
  if (!amountRule.validator(null, rechargeAmount.value)) return
  if (!provider.value) { $message.create(t('pay.noProvider'), {type: 'warning'}); return }
  try {
    buying.value = true
    const payload = {amount: rechargeAmount.value, kind: 'recharge', provider: provider.value}
    if (provider.value === '0qpz') {
      payload.channel = channel.value
      if (isWechatMobile()) payload.isMobile = 1
    }
    const res = await apiNormalPayCreate(payload)
    state.value.payResult = {
      open: true, code: res.data.code, payUrl: res.data.payUrl,
      payMode: res.data.payMode || 'redirect', channel: res.data.channel || channel.value,
      amount: res.data.amount, kind: 'recharge', qrDataUrl: '',
    }
    searchTable()
    startPolling()
  } finally { buying.value = false }
}

// ---- 支付结果 ----
watch(() => [state.value.payResult.open, state.value.payResult.payUrl, state.value.payResult.payMode], async ([open, url, mode]) => {
  if (open && mode === 'qrcode' && url) {
    try {
      state.value.payResult.qrDataUrl = await QRCode.toDataURL(url, {width: 220, margin: 1})
    } catch (e) {
      state.value.payResult.qrDataUrl = ''
    }
  }
})
let pollTimer = null
const checkPaid = async () => {
  if (!state.value.payResult.code) return false
  const res = await apiNormalPayQuery({code: state.value.payResult.code})
  if (res.data && res.data.Status === 1) {
    stopPolling()
    state.value.payResult.open = false
    const msg = res.data.Kind === 'group' ? t('pay.groupPaidSuccess') : res.data.Kind === 'traffic' ? t('pay.packPaidSuccess') : t('pay.paidSuccess')
    $message.create(msg, {type: 'success'})
    refreshAll()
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
  if (order.Status === 1) {
    if (wasPending) {
      const msg = order.Kind === 'group' ? t('pay.groupPaidSuccess') : order.Kind === 'traffic' ? t('pay.packPaidSuccess') : t('pay.paidSuccess')
      $message.create(msg, {type: 'success'})
    } else {
      $message.create(t('pay.queryResultPaid'), {type: 'success'})
    }
    loadOptions(); loadPacks()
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

onBeforeMount(() => { pageFunc(); loadOptions(); loadPacks() })
onBeforeUnmount(() => { stopPolling() })
</script>

<template>
  <div>
    <section class="panel pay-head">
      <div class="pay-head-left">
        <div class="balance-label">{{ t('pay.balance') }}</div>
        <div class="balance-value">{{ options.balance }}</div>
      </div>
      <div class="pay-head-right">
        <template v-if="options.providers.length">
          <span class="setting-label">{{ t('pay.provider') }}</span>
          <n-select v-model:value="provider" :options="providerOptions" :label-field="'value'"
                    :value-field="'key'" style="width:150px" size="small"/>
          <template v-if="provider==='0qpz'">
            <span class="setting-label" style="margin-left:8px">{{ t('pay.channel') }}</span>
            <n-select v-model:value="channel" :options="channelOptions" :label-field="'value'"
                      :value-field="'key'" style="width:130px" size="small"/>
          </template>
        </template>
        <n-alert v-else type="warning" :show-icon="false" style="margin:0">{{ t('pay.noProvider') }}</n-alert>
      </div>
    </section>

    <AppCard :show-border="false">
      <n-tabs v-model:value="tab" type="segment" animated>
        <n-tab-pane name="membership" :tab="t('pay.tabMembership')">
          <n-alert type="info" :show-icon="false" style="margin-bottom:12px">{{ t('pay.membershipHint') }}</n-alert>
          <n-grid :x-gap="12" :y-gap="12" cols="1 m:2 xl:3" responsive="screen">
            <n-grid-item v-for="plan in options.plans" :key="plan.code">
              <n-card size="small" :title="plan.name" style="height:100%">
                <n-space vertical :size="6">
                  <n-space :size="4">
                    <n-tag size="small" type="info" :bordered="false">{{ plan.nodeScope }}</n-tag>
                    <n-tag size="small" type="info" :bordered="false">{{ t('pay.tunnelLimit') }} {{ plan.tunnelLimit > 0 ? plan.tunnelLimit : '∞' }}</n-tag>
                    <n-tag size="small" type="info" :bordered="false">{{ t('pay.monthTraffic') }} {{ plan.monthTraffic > 0 ? plan.monthTraffic + 'GB' : '∞' }}</n-tag>
                    <n-tag size="small" type="info" :bordered="false">{{ t('pay.speed') }} {{ plan.limiter > 0 ? plan.limiter + 'Mbps' : '∞' }}</n-tag>
                  </n-space>
                  <span v-if="plan.remark" style="font-size:12px;color:#999">{{ plan.remark }}</span>
                  <n-select v-model:value="tierSel[plan.code]" size="small"
                            :options="(plan.tiers||[]).map(x => ({key: x.code, value: `${x.name}（¥${x.price} / ${x.durationDays > 0 ? t('pay.planDays', {n: x.durationDays}) : t('pay.planPermanent')}）`}))"
                            :label-field="'value'" :value-field="'key'" :placeholder="t('pay.selectTier')"/>
                  <n-space v-if="selectedTier(plan)" justify="space-between" align="center">
                    <span style="font-size:18px;font-weight:bold;color:#d03050">¥{{ selectedTier(plan).price }}</span>
                    <n-space :size="6">
                      <n-button size="small" type="primary" :loading="buying" :disabled="!options.providers.length"
                                @click="buyMembershipCash(plan)">{{ t('pay.buyCash') }}</n-button>
                      <n-button size="small" type="success" :loading="buying"
                                @click="buyMembershipPoints(plan)">{{ t('pay.buyPoints') }}</n-button>
                    </n-space>
                  </n-space>
                </n-space>
              </n-card>
            </n-grid-item>
          </n-grid>
          <n-empty v-if="!options.plans.length" :description="t('pay.noPlans')" style="margin:24px 0"/>
        </n-tab-pane>

        <n-tab-pane name="traffic" :tab="t('pay.tabTraffic')">
          <n-alert type="info" :show-icon="false" style="margin-bottom:12px">
            {{ t('pay.trafficHint', {n: packs.validDays}) }}
            <template v-if="packs.activeGB > 0">
              {{ t('pay.activePacks') }}: +{{ packs.activeGB }} GB
              <span v-for="(a, i) in packs.active" :key="i" style="margin-left:8px;font-size:12px;color:#999">
                {{ a.gb }}GB ({{ a.expAt }} {{ t('pay.expireSuffix') }})
              </span>
            </template>
          </n-alert>
          <n-grid :x-gap="12" :y-gap="12" cols="1 m:2 xl:3" responsive="screen">
            <n-grid-item v-for="pack in packs.packs" :key="pack.id">
              <div class="pack-card">
                <div class="pack-gb">{{ pack.gb }} <span class="pack-unit">GB</span></div>
                <div class="pack-valid">{{ t('pay.packValid', {n: packs.validDays}) }}</div>
                <div class="pack-foot">
                  <span class="pack-price">¥{{ pack.price }}</span>
                  <n-space :size="6">
                    <n-button size="small" type="primary" :loading="buying" :disabled="!options.providers.length"
                              @click="buyPackCash(pack)">{{ t('pay.buyCash') }}</n-button>
                    <n-button size="small" type="success" :loading="buying"
                              @click="buyPackPoints(pack)">{{ t('pay.buyPoints') }}</n-button>
                  </n-space>
                </div>
              </div>
            </n-grid-item>
          </n-grid>
        </n-tab-pane>

        <n-tab-pane name="recharge" :tab="t('pay.tabRecharge')">
          <n-alert type="info" :show-icon="false" style="margin-bottom:12px">{{ t('pay.rechargeHint') }}</n-alert>
          <n-space vertical style="max-width:420px">
            <n-space>
              <n-button v-for="n in options.presets" :key="n" size="small" :focusable="false"
                        :type="rechargeAmount===String(n) ? 'primary' : 'default'"
                        @click="rechargeAmount = String(n)">{{ n }}</n-button>
            </n-space>
            <n-input v-model:value.trim="rechargeAmount" :placeholder="t('pay.amount')"/>
            <n-button type="primary" :loading="buying" :disabled="!options.providers.length" @click="rechargeFunc">
              {{ t('pay.tabRecharge') }}
            </n-button>
          </n-space>
        </n-tab-pane>
      </n-tabs>
    </AppCard>

    <div class="section-title">{{ t('pay.orderList') }}</div>
    <SearchCard :show-border="false" space>
      <SearchItem type="select" :label-width="60" :label="t('common.status')" :options="statusOptions"
                  :options-key-value="{key:'key',value:'value'}" clearable placeholder="全部"
                  @onChange="value => state.table.search.status = value"/>
      <SearchItem type="custom">
        <n-space>
          <n-button type="info" :focusable="false" @click="searchTable">{{ t('common.search') }}</n-button>
          <n-button type="info" :focusable="false" @click="refreshTable">{{ t('common.refresh') }}</n-button>
        </n-space>
      </SearchItem>
    </SearchCard>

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
.panel {
  margin: 20px;
  width: calc(100% - 40px);
  background: var(--card-color, #fff);
  border: 1px solid var(--border-color, #f0f0f0);
  border-radius: 10px;
  box-shadow: 0 1px 2px rgba(0, 0, 0, .04), 0 2px 6px rgba(0, 0, 0, .03);
}

.pay-head {
  /* 顶部积分/支付设置卡：按内容自适应宽度（不再拉满整行留下大片空白） */
  display: inline-flex;
  width: auto;
  min-width: 520px;
  max-width: 100%;
  align-items: center;
  justify-content: flex-start;
  gap: 40px;
  padding: 14px 24px;
  box-sizing: border-box;
}

.pay-head-left {
  flex: 0 0 auto;
  padding-right: 40px;
  border-right: 1px solid var(--border-color, #f0f0f0);
}

.pay-head-left {
  display: flex;
  flex-direction: column;
}

.balance-label {
  font-size: 12px;
  color: var(--text-color-3, #999);
  line-height: 18px;
}

.balance-value {
  font-size: 26px;
  font-weight: 600;
  line-height: 32px;
  color: var(--text-color-1, #1f2225);
}

.pay-head-right {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
}

.setting-label {
  font-size: 13px;
  color: var(--text-color-2, #666);
}

.section-title {
  margin: 4px 20px 0;
  font-size: 14px;
  font-weight: 600;
  color: var(--text-color-1, #1f2225);
}

.pack-card {
  display: flex;
  flex-direction: column;
  height: 100%;
  padding: 16px 18px;
  background: var(--card-color, #fff);
  border: 1px solid var(--border-color, #f0f0f0);
  border-radius: 10px;
  box-sizing: border-box;
}

.pack-gb {
  font-size: 22px;
  font-weight: 600;
  line-height: 30px;
  color: var(--text-color-1, #1f2225);
}

.pack-unit {
  font-size: 13px;
  font-weight: 400;
  color: var(--text-color-3, #999);
}

.pack-valid {
  margin-top: 2px;
  font-size: 12px;
  color: var(--text-color-3, #999);
}

.pack-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-top: 12px;
  padding-top: 12px;
  border-top: 1px dashed var(--border-color, #f0f0f0);
}

.pack-price {
  font-size: 20px;
  font-weight: 600;
  color: #d03050;
}

/* 套餐/流量包卡片：统一最小高度，内容顶端对齐 */
:deep(.n-card) {
  border-radius: 10px;
}
</style>
