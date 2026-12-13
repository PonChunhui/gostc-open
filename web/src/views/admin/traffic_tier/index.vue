<script setup>
import {onBeforeMount, ref} from "vue";
import {
  apiAdminTrafficTierPage,
  apiAdminTrafficTierCreate,
  apiAdminTrafficTierUpdate,
  apiAdminTrafficTierDelete
} from "../../../api/admin/traffic_tier.js";
import AppCard from "../../../layout/components/AppCard.vue";
import SearchCard from "../../../layout/components/SearchCard.vue";
import SearchItem from "../../../layout/components/SearchItem.vue";
import {generateTableColumns} from "./tableColumns.js";
import Modal from "../../../components/Modal.vue";
import {requiredRule} from "../../../utils/formDataRule.js";

const emptyData = () => ({
  gb: 10,
  price: '',
  status: 1,
  indexValue: 1000,
  remark: '',
})

const state = ref({
  table: {
    searchLoading: false,
    search: {page: 1, size: 10, status: null},
    list: [],
    total: 0,
    validDays: 30,
    minWidth: 900,
  },
  create: {
    open: false, loading: false,
    data: emptyData(),
    dataRules: {price: requiredRule('售价不能为空')},
  },
  update: {
    open: false, loading: false,
    data: {code: '', ...emptyData()},
    dataRules: {price: requiredRule('售价不能为空')},
  },
})

const statusOptions = [
  {label: '上架', value: 1},
  {label: '下架', value: 2},
]

const refreshTable = () => pageFunc()
const searchTable = () => { state.value.table.search.page = 1; pageFunc() }
const pageFunc = async () => {
  try {
    state.value.table.searchLoading = true
    const res = await apiAdminTrafficTierPage(state.value.table.search)
    state.value.table.list = res.data.list || []
    state.value.table.total = res.data.total || 0
    state.value.table.validDays = res.data.validDays || 30
  } finally {
    state.value.table.searchLoading = false
  }
}

const openCreate = () => {
  state.value.create.data = emptyData()
  state.value.create.open = true
}
const closeCreate = () => { state.value.create.open = false }
const openUpdate = (row) => {
  state.value.update.data = {
    code: row.code, gb: row.gb, price: row.price,
    status: row.status, indexValue: row.indexValue, remark: row.remark || '',
  }
  state.value.update.open = true
}
const closeUpdate = () => { state.value.update.open = false }

const createRef = ref()
const createFunc = () => {
  createRef.value.validate(async valid => {
    if (!valid) {
      try {
        state.value.create.loading = true
        await apiAdminTrafficTierCreate(state.value.create.data)
        searchTable()
        closeCreate()
      } finally {
        state.value.create.loading = false
      }
    }
  })
}

const updateRef = ref()
const updateFunc = () => {
  updateRef.value.validate(async valid => {
    if (!valid) {
      try {
        state.value.update.loading = true
        await apiAdminTrafficTierUpdate(state.value.update.data)
        searchTable()
        closeUpdate()
      } finally {
        state.value.update.loading = false
      }
    }
  })
}

const deleteFunc = async (row) => {
  await apiAdminTrafficTierDelete({code: row.code})
  searchTable()
}

const tableColumns = generateTableColumns(openUpdate, deleteFunc)

onBeforeMount(() => { pageFunc() })
</script>

<template>
  <div>
    <SearchCard :show-border="false" space>
      <SearchItem
          type="select"
          :label-width="60"
          clearable
          label="状态"
          :options="statusOptions"
          @onChange="value => state.table.search.status=value"
      ></SearchItem>
      <SearchItem type="custom">
        <n-space>
          <n-button type="primary" :focusable="false" @click="searchTable">搜索</n-button>
          <n-button :focusable="false" @click="refreshTable">刷新</n-button>
          <n-button type="primary" :focusable="false" @click="openCreate">新增档位</n-button>
        </n-space>
      </SearchItem>
    </SearchCard>

    <AppCard :show-border="false">
      <n-alert type="info" :show-icon="false">
        流量包叠加到会员月流量额度，购买后 {{ state.table.validDays }} 天有效（有效期在配置文件 traffic.valid-days 调整），未用完到期作废。
        售价积分 1:1 折算；改价/下架/删除不影响已购流量包（购买时快照）。
      </n-alert>
    </AppCard>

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
          <n-empty description="暂无档位，点击「新增档位」配置"/>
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
        :show="state.create.open"
        title="新增流量包档位"
        width="440px"
        confirm-text="保存"
        cancel-text="取消"
        :confirm-loading="state.create.loading"
        @on-confirm="createFunc"
        @on-cancel="closeCreate"
        mask-close
    >
      <n-form ref="createRef" :rules="state.create.dataRules" :model="state.create.data">
        <n-form-item path="gb" label="流量GB">
          <n-input-number v-model:value="state.create.data.gb" :min="1" style="width: 100%"></n-input-number>
        </n-form-item>
        <n-form-item path="price" label="售价(元，积分1:1)">
          <n-input v-model:value.trim="state.create.data.price" placeholder="如：5"></n-input>
        </n-form-item>
        <n-form-item path="status" label="状态">
          <n-select v-model:value="state.create.data.status" :options="statusOptions"></n-select>
        </n-form-item>
        <n-form-item path="indexValue" label="排序(越小越靠前)">
          <n-input-number v-model:value="state.create.data.indexValue" :min="0" style="width: 100%"></n-input-number>
        </n-form-item>
        <n-form-item path="remark" label="备注">
          <n-input v-model:value="state.create.data.remark" type="textarea" placeholder="选填"
                   :autosize="{minRows: 2, maxRows: 3}"></n-input>
        </n-form-item>
      </n-form>
    </Modal>

    <Modal
        :show="state.update.open"
        title="修改流量包档位"
        width="440px"
        confirm-text="保存"
        cancel-text="取消"
        :confirm-loading="state.update.loading"
        @on-confirm="updateFunc"
        @on-cancel="closeUpdate"
        mask-close
    >
      <n-form ref="updateRef" :rules="state.update.dataRules" :model="state.update.data">
        <n-form-item path="gb" label="流量GB">
          <n-input-number v-model:value="state.update.data.gb" :min="1" style="width: 100%"></n-input-number>
        </n-form-item>
        <n-form-item path="price" label="售价(元，积分1:1)">
          <n-input v-model:value.trim="state.update.data.price"></n-input>
        </n-form-item>
        <n-form-item path="status" label="状态">
          <n-select v-model:value="state.update.data.status" :options="statusOptions"></n-select>
        </n-form-item>
        <n-form-item path="indexValue" label="排序(越小越靠前)">
          <n-input-number v-model:value="state.update.data.indexValue" :min="0" style="width: 100%"></n-input-number>
        </n-form-item>
        <n-form-item path="remark" label="备注">
          <n-input v-model:value="state.update.data.remark" type="textarea" placeholder="选填"
                   :autosize="{minRows: 2, maxRows: 3}"></n-input>
        </n-form-item>
      </n-form>
    </Modal>
  </div>
</template>

<style scoped lang="scss">
</style>
