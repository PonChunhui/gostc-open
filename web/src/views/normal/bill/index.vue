<script setup>
import {computed, h, onBeforeMount, ref} from "vue";
import {useI18n} from "vue-i18n";
import {NTag} from "naive-ui";
import {apiNormalBillPage} from "../../../api/normal/bill.js";
import AppCard from "../../../layout/components/AppCard.vue";
import SearchCard from "../../../layout/components/SearchCard.vue";
import SearchItem from "../../../layout/components/SearchItem.vue";

const {t} = useI18n()

const kindOptions = computed(() => [
  {key: 'recharge', value: t('bill.kindRecharge')},
  {key: 'consume', value: t('bill.kindConsume')},
  {key: 'refund', value: t('bill.kindRefund')},
  {key: 'adjust', value: t('bill.kindAdjust')},
])
const kindMap = () => ({
  recharge: {type: 'success', text: t('bill.kindRecharge')},
  consume: {type: 'warning', text: t('bill.kindConsume')},
  refund: {type: 'info', text: t('bill.kindRefund')},
  adjust: {type: 'default', text: t('bill.kindAdjust')},
})
const fmtTime = (v) => String(v || '').replace('T', ' ').slice(0, 19)
// 金额带符号展示：入账 +¥10.00（绿），扣减 -¥10.00（红）
const fmtSigned = (v) => {
  const n = Number(v || 0)
  return (n < 0 ? '-¥' : '+¥') + Math.abs(n).toFixed(2)
}
const fmtAmount = (v) => '¥' + Number(v || 0).toFixed(2)

const state = ref({
  table: {searchLoading: false, search: {page: 1, size: 10, kind: null}, list: [], total: 0, minWidth: 1010},
})

const tableColumns = computed(() => [
  {
    title: t('bill.kind'), key: 'Kind', width: 100, render(row) {
      const m = kindMap()[row.Kind] || {type: 'default', text: row.Kind}
      return h(NTag, {size: 'small', type: m.type}, {default: () => m.text})
    }
  },
  {
    title: t('bill.amount'), key: 'Amount', width: 110, align: 'right', render(row) {
      const neg = Number(row.Amount) < 0
      return h('span', {style: {color: neg ? '#d03050' : '#18a058', fontWeight: 500}}, fmtSigned(row.Amount))
    }
  },
  {title: t('bill.balanceAfter'), key: 'BalanceAfter', width: 110, align: 'right', render: (row) => fmtAmount(row.BalanceAfter)},
  {title: t('bill.orderCode'), key: 'OrderCode', width: 280, ellipsis: {tooltip: true}, render: (row) => row.OrderCode || '—'},
  {title: t('bill.remark'), key: 'Remark', minWidth: 180, ellipsis: {tooltip: true}},
  {title: t('bill.time'), key: 'CreatedAt', width: 160, render: (row) => fmtTime(row.CreatedAt)},
])

const refreshTable = () => pageFunc()
const searchTable = () => { state.value.table.search.page = 1; pageFunc() }
const pageFunc = async () => {
  try {
    state.value.table.searchLoading = true
    const res = await apiNormalBillPage(state.value.table.search)
    state.value.table.list = res.data.list || []
    state.value.table.total = res.data.total || 0
  } finally { state.value.table.searchLoading = false }
}

onBeforeMount(() => { pageFunc() })
</script>

<template>
  <div>
    <SearchCard :show-border="false" space>
      <SearchItem type="select" :label-width="60" :label="t('bill.kind')" :options="kindOptions"
                  :options-key-value="{key:'key',value:'value'}" clearable
                  @onChange="value => state.table.search.kind = value"/>
      <SearchItem type="custom">
        <n-space>
          <n-button type="info" :focusable="false" @click="searchTable">{{ t('common.search') }}</n-button>
          <n-button type="info" :focusable="false" @click="refreshTable">{{ t('common.refresh') }}</n-button>
        </n-space>
      </SearchItem>
    </SearchCard>

    <AppCard>
      <n-data-table remote :columns="tableColumns" :data="state.table.list" :bordered="false"
                    :loading="state.table.searchLoading" :scroll-x="state.table.minWidth"
                    :row-key="row => row.Code">
        <template #empty>
          <n-empty :description="t('bill.emptyHint')"/>
        </template>
      </n-data-table>
    </AppCard>
    <AppCard :show-border="false">
      <n-pagination :page-size="state.table.search.size" :page="state.table.search.page"
                    :item-count="state.table.total" :simple="true"
                    :on-update-page="(val) => {state.table.search.page = val;refreshTable()}"
                    :on-update-page-size="(val) => {state.table.search.size = val;refreshTable()}"/>
    </AppCard>
  </div>
</template>

<style scoped lang="scss">
</style>
