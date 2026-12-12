<script setup>
import {onBeforeMount, ref} from "vue";
import {apiAdminBillPage} from "../../../api/admin/bill.js";
import AppCard from "../../../layout/components/AppCard.vue";
import SearchCard from "../../../layout/components/SearchCard.vue";
import SearchItem from "../../../layout/components/SearchItem.vue";
import {generateTableColumns} from "./tableColumns.js";

const state = ref({
  table: {
    searchLoading: false,
    search: {page: 1, size: 10, userCode: '', kind: null},
    list: [],
    total: 0,
    minWidth: 1050,
  },
})

const kindOptions = [
  {label: '充值入账', value: 'recharge'},
  {label: '消费扣减', value: 'consume'},
  {label: '退款', value: 'refund'},
  {label: '管理员调整', value: 'adjust'},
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
    const res = await apiAdminBillPage(state.value.table.search)
    state.value.table.list = res.data.list || []
    state.value.table.total = res.data.total || 0
  } finally {
    state.value.table.searchLoading = false
  }
}

const tableColumns = generateTableColumns()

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
          <n-empty description="暂无账单流水。账单记录积分余额变动（充值入账/隧道消费/退款/管理员调整）；套餐购买不改变积分余额，支付记录请查看「订单管理」。"/>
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
  </div>
</template>

<style scoped lang="scss">

</style>
