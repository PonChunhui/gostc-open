<script setup>
import {onBeforeMount, ref} from "vue";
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
const kindText = (k) => k === 'group' ? '购买套餐' : '充值积分'
const statusText = (s) => (statusOptions.find(o => o.value === s) || {}).label || s
const channelText = (c) => c === 'wxpay' ? '微信支付' : c === 'alipay' ? '支付宝' : '—'
const providerText = (p) => (providerOptions.find(o => o.value === p) || {}).label || p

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
        width="640px"
        confirm-text="关闭"
        cancel-text=""
        @on-confirm="closeDetail"
        @on-cancel="closeDetail"
        mask-close
    >
      <n-descriptions v-if="state.detail.order" bordered :column="2" size="small" label-style="width:110px">
        <n-descriptions-item label="订单号" :span="2">{{ state.detail.order.code }}</n-descriptions-item>
        <n-descriptions-item label="用户">{{ state.detail.order.account }}</n-descriptions-item>
        <n-descriptions-item label="用户编号">{{ state.detail.order.userCode }}</n-descriptions-item>
        <n-descriptions-item label="标题" :span="2">{{ state.detail.order.subject }}</n-descriptions-item>
        <n-descriptions-item label="类型">{{ kindText(state.detail.order.kind) }}</n-descriptions-item>
        <n-descriptions-item label="金额">¥{{ state.detail.order.amount }}</n-descriptions-item>
        <n-descriptions-item label="渠道">{{ providerText(state.detail.order.provider) }}</n-descriptions-item>
        <n-descriptions-item label="支付方式">{{ channelText(state.detail.order.channel) }}</n-descriptions-item>
        <n-descriptions-item label="状态">{{ statusText(state.detail.order.status) }}</n-descriptions-item>
        <n-descriptions-item label="创建时间">{{ state.detail.order.createdAt }}</n-descriptions-item>
        <n-descriptions-item label="支付时间">{{ state.detail.order.payAt || '—' }}</n-descriptions-item>
        <n-descriptions-item label="过期时间">{{ state.detail.order.expAt || '—' }}</n-descriptions-item>
        <n-descriptions-item label="交易号" :span="2">{{ state.detail.order.tradeNo || '—' }}</n-descriptions-item>
        <template v-if="state.detail.order.kind === 'group'">
          <n-descriptions-item label="套餐商品">{{ state.detail.order.targetCode }}</n-descriptions-item>
          <n-descriptions-item label="目标用户组">{{ state.detail.order.groupCode }}</n-descriptions-item>
          <n-descriptions-item label="授予时长">{{ state.detail.order.durationDays > 0 ? state.detail.order.durationDays + ' 天' : '永久' }}</n-descriptions-item>
        </template>
        <n-descriptions-item label="回调报文" :span="2">
          <n-input v-if="state.detail.order.notifyRaw" :value="state.detail.order.notifyRaw" readonly
                   type="textarea" :autosize="{minRows: 2, maxRows: 6}"/>
          <span v-else>—</span>
        </n-descriptions-item>
      </n-descriptions>
    </Modal>
  </div>
</template>

<style scoped lang="scss">

</style>
