<script setup>
import {computed, onBeforeMount, ref} from "vue";
import {apiAdminPayPage, apiAdminPayRefund} from "../../../api/admin/pay.js";
import AppCard from "../../../layout/components/AppCard.vue";
import SearchCard from "../../../layout/components/SearchCard.vue";
import SearchItem from "../../../layout/components/SearchItem.vue";
import Modal from "../../../components/Modal.vue";
import {generateTableColumns} from "./tableColumns.js";

const state = ref({
  table: {
    searchLoading: false,
    search: {page: 1, size: 10, userCode: '', status: null, provider: null, kind: null},
    list: [],
    total: 0,
    minWidth: 1670,
  },
  refund: {
    open: false, loading: false,
    data: {code: '', amount: '', reason: ''},
    order: null,
  },
  detail: {open: false, order: null},
})

const statusOptions = [
  {label: '待支付', value: 0},
  {label: '已支付', value: 1},
  {label: '已关闭', value: 2},
  {label: '失败', value: 3},
  {label: '已退款', value: 4},
]
const providerOptions = [
  {label: 'Sandbox', value: 'sandbox'},
  {label: '零启支付', value: '0qpz'},
  {label: 'Alipay', value: 'alipay'},
  {label: 'WeChat', value: 'wechat'},
  {label: 'Stripe', value: 'stripe'},
]
const kindOptions = [
  {label: '充值积分', value: 'recharge'},
  {label: '会员套餐', value: 'group'},
  {label: '流量包', value: 'traffic'},
]

const refreshTable = () => {
  pageFunc()
}

const searchTable = () => {
  state.value.table.search.page = 1
  pageFunc()
}

const pageFunc = async () => {
  try {
    state.value.table.searchLoading = true
    const res = await apiAdminPayPage(state.value.table.search)
    state.value.table.list = res.data.list || []
    state.value.table.total = res.data.total || 0
  } finally {
    state.value.table.searchLoading = false
  }
}

const openRefund = (row) => {
  state.value.refund.order = row
  state.value.refund.data = {code: row.code, amount: row.amount, reason: ''}
  state.value.refund.open = true
}
const closeRefund = () => { state.value.refund.open = false }
const refundFunc = async () => {
  try {
    state.value.refund.loading = true
    await apiAdminPayRefund(state.value.refund.data)
    $message.create('退款成功', {type: 'success'})
    closeRefund()
    searchTable()
  } finally {
    state.value.refund.loading = false
  }
}

const openDetail = (row) => {
  state.value.detail.order = row
  state.value.detail.open = true
}
const closeDetail = () => { state.value.detail.open = false }
const kindText = (k) => ({group: '会员套餐', traffic: '流量包'}[k] || k || '—')
const statusText = (s) => (statusOptions.find(o => o.value === s) || {}).label || s
const channelText = (c) => c === 'wxpay' ? '微信支付' : c === 'alipay' ? '支付宝' : '—'
const providerText = (p) => (providerOptions.find(o => o.value === p) || {}).label || p
const statusTypeMap = {0: 'warning', 1: 'success', 2: 'default', 3: 'error', 4: 'info'}
const detailStatusType = computed(() => statusTypeMap[state.value.detail.order?.status] || 'default')
const fmtAmount = (v) => {
  const n = Number(v)
  return Number.isFinite(n) ? '¥' + n.toFixed(2) : '¥' + (v ?? '')
}
// 回调报文尽量格式化为可读 JSON，无法解析时原样展示。
const notifyText = computed(() => {
  const raw = state.value.detail.order?.notifyRaw
  if (!raw) return ''
  try {
    return JSON.stringify(JSON.parse(raw), null, 2)
  } catch (e) {
    return raw
  }
})
const copyNotify = async () => {
  if (!notifyText.value) return
  try {
    await navigator.clipboard.writeText(notifyText.value)
    $message.create('已复制回调报文', {type: 'success', duration: 1500})
  } catch (e) {
    $message.create('复制失败，请手动选择', {type: 'warning', duration: 2000})
  }
}

const tableColumns = generateTableColumns(openRefund, openDetail)

onBeforeMount(() => {
  pageFunc()
})

</script>

<template>
  <div>
    <SearchCard :show-border="false" space>
      <SearchItem
          type="input"
          :label-width="80"
          clearable
          label="用户编号"
          @onChange="value => state.table.search.userCode=value"
      ></SearchItem>
      <SearchItem
          type="select"
          :label-width="60"
          clearable
          label="状态"
          :options="statusOptions"
          @onChange="value => state.table.search.status=value"
      ></SearchItem>
      <SearchItem
          type="select"
          :label-width="60"
          clearable
          label="渠道"
          :options="providerOptions"
          @onChange="value => state.table.search.provider=value"
      ></SearchItem>
      <SearchItem
          type="select"
          :label-width="60"
          clearable
          label="类型"
          :options="kindOptions"
          @onChange="value => state.table.search.kind=value"
      ></SearchItem>
      <SearchItem type="custom">
        <n-space>
          <n-button type="primary" :focusable="false" @click="searchTable">搜索</n-button>
          <n-button :focusable="false" @click="refreshTable">刷新</n-button>
        </n-space>
      </SearchItem>
    </SearchCard>

    <AppCard>
      <n-data-table
          remote
          :columns="tableColumns"
          :data="state.table.list"
          :bordered="false"
          :loading="state.table.searchLoading"
          :scroll-x="state.table.minWidth"
      >
        <template #empty>
          <n-empty description="暂无订单"/>
        </template>
      </n-data-table>
    </AppCard>

    <AppCard :show-border="false">
      <div style="display: flex; justify-content: flex-end">
        <n-pagination
            :page-size="state.table.search.size"
            :page="state.table.search.page"
            :item-count="state.table.total"
            :on-update-page="(val) => {state.table.search.page = val;refreshTable()}"
            :on-update-page-size="(val) => {state.table.search.size = val;refreshTable()}"
            :show-size-picker="true" :page-sizes="[10, 20, 50, 100]">
          <template #prefix>共 {{ state.table.total }} 条</template>
        </n-pagination>
      </div>
    </AppCard>

    <Modal
        :show="state.refund.open"
        title="订单退款"
        width="440px"
        confirm-text="确认退款"
        cancel-text="取消"
        :confirm-loading="state.refund.loading"
        @on-confirm="refundFunc"
        @on-cancel="closeRefund"
        mask-close
    >
      <n-alert type="warning" :show-icon="false" style="margin-bottom:12px">
        退款将经支付渠道原路退回（仅已支付充值订单）；退款后扣减用户积分并记退款账单，订单置「已退款」，不可二次退款。
      </n-alert>
      <n-form :model="state.refund.data">
        <n-form-item label="订单号">
          <n-input :value="state.refund.data.code" readonly></n-input>
        </n-form-item>
        <n-form-item label="退款金额(元，≤订单金额)">
          <n-input v-model:value.trim="state.refund.data.amount"></n-input>
        </n-form-item>
        <n-form-item label="退款原因">
          <n-input v-model:value="state.refund.data.reason" type="textarea" placeholder="选填"
                   :autosize="{minRows: 2, maxRows: 3}"></n-input>
        </n-form-item>
      </n-form>
    </Modal>

    <Modal
        :show="state.detail.open"
        title="订单详情"
        width="720px"
        confirm-text="关闭"
        confirm-type="primary"
        cancel-text=""
        @on-confirm="closeDetail"
        @on-cancel="closeDetail"
        mask-close
    >
      <div class="order-detail" v-if="state.detail.order">
        <header class="od-head">
          <div class="od-head-main">
            <div class="od-subject">{{ state.detail.order.subject || '订单详情' }}</div>
            <div class="od-tags">
              <n-tag size="small" :bordered="false" :type="detailStatusType">
                {{ statusText(state.detail.order.status) }}
              </n-tag>
              <n-tag size="small" :bordered="false" type="info">{{ kindText(state.detail.order.kind) }}</n-tag>
              <n-tag size="small" :bordered="false">{{ providerText(state.detail.order.provider) }}</n-tag>
            </div>
          </div>
          <div class="od-amount">{{ fmtAmount(state.detail.order.amount) }}</div>
        </header>

        <section class="od-section">
          <div class="od-section-title">订单信息</div>
          <n-grid cols="1 s:2" :x-gap="16" :y-gap="12" responsive="screen">
            <n-grid-item span="1 s:2">
              <div class="kv">
                <div class="kv-label">订单号</div>
                <div class="kv-value mono">{{ state.detail.order.code || '—' }}</div>
              </div>
            </n-grid-item>
            <n-grid-item>
              <div class="kv">
                <div class="kv-label">用户</div>
                <div class="kv-value">{{ state.detail.order.account || '—' }}</div>
              </div>
            </n-grid-item>
            <n-grid-item>
              <div class="kv">
                <div class="kv-label">用户编号</div>
                <div class="kv-value mono">{{ state.detail.order.userCode || '—' }}</div>
              </div>
            </n-grid-item>
            <n-grid-item>
              <div class="kv">
                <div class="kv-label">支付渠道</div>
                <div class="kv-value">
                  {{ providerText(state.detail.order.provider) }}
                  <template v-if="channelText(state.detail.order.channel) !== '—'"> · {{ channelText(state.detail.order.channel) }}</template>
                </div>
              </div>
            </n-grid-item>
            <n-grid-item>
              <div class="kv">
                <div class="kv-label">交易号</div>
                <div class="kv-value mono">{{ state.detail.order.tradeNo || '—' }}</div>
              </div>
            </n-grid-item>
            <n-grid-item>
              <div class="kv">
                <div class="kv-label">创建时间</div>
                <div class="kv-value">{{ state.detail.order.createdAt || '—' }}</div>
              </div>
            </n-grid-item>
            <n-grid-item>
              <div class="kv">
                <div class="kv-label">支付时间</div>
                <div class="kv-value">{{ state.detail.order.payAt || '—' }}</div>
              </div>
            </n-grid-item>
            <n-grid-item span="1 s:2">
              <div class="kv">
                <div class="kv-label">过期时间</div>
                <div class="kv-value">{{ state.detail.order.expAt || '—' }}</div>
              </div>
            </n-grid-item>
          </n-grid>
        </section>

        <section class="od-section" v-if="state.detail.order.kind === 'group'">
          <div class="od-section-title">会员套餐</div>
          <n-grid cols="1 s:2" :x-gap="16" :y-gap="12" responsive="screen">
            <n-grid-item>
              <div class="kv">
                <div class="kv-label">套餐商品</div>
                <div class="kv-value mono">{{ state.detail.order.targetCode || '—' }}</div>
              </div>
            </n-grid-item>
            <n-grid-item>
              <div class="kv">
                <div class="kv-label">目标用户组</div>
                <div class="kv-value mono">{{ state.detail.order.groupCode || '—' }}</div>
              </div>
            </n-grid-item>
            <n-grid-item>
              <div class="kv">
                <div class="kv-label">授予时长</div>
                <div class="kv-value">{{ state.detail.order.durationDays > 0 ? state.detail.order.durationDays + ' 天' : '永久' }}</div>
              </div>
            </n-grid-item>
          </n-grid>
        </section>

        <section class="od-section">
          <div class="od-section-title">
            <span>回调报文</span>
            <n-button v-if="notifyText" text size="tiny" type="primary" :focusable="false" @click="copyNotify">复制</n-button>
          </div>
          <pre v-if="notifyText" class="od-raw">{{ notifyText }}</pre>
          <div v-else class="od-empty">暂无回调报文</div>
        </section>
      </div>
    </Modal>
  </div>
</template>

<style scoped lang="scss">
.order-detail {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.od-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
  padding-bottom: 12px;
  border-bottom: 1px solid var(--border-color, #f0f0f0);
}

.od-head-main {
  min-width: 0;
}

.od-subject {
  font-size: 16px;
  font-weight: 600;
  line-height: 24px;
  color: var(--text-color-1, #1f2225);
  word-break: break-word;
}

.od-tags {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
  margin-top: 6px;
}

.od-amount {
  flex-shrink: 0;
  font-size: 22px;
  font-weight: 700;
  line-height: 30px;
  color: var(--primary-color, #2299dd);
  font-variant-numeric: tabular-nums;
}

.od-section {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.od-section-title {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  font-size: 13px;
  font-weight: 600;
  line-height: 20px;
  color: var(--text-color-1, #1f2225);
}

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

.mono {
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  word-break: break-all;
}

.od-raw {
  margin: 0;
  padding: 10px 12px;
  max-height: 220px;
  overflow: auto;
  border-radius: 8px;
  background: var(--action-color, #f5f7fa);
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 12px;
  line-height: 1.65;
  color: var(--text-color-2, #666);
  white-space: pre-wrap;
  word-break: break-all;
}

.od-empty {
  padding: 12px;
  border-radius: 8px;
  background: var(--action-color, #f5f7fa);
  font-size: 12px;
  line-height: 18px;
  color: var(--text-color-3, #999);
  text-align: center;
}
</style>
