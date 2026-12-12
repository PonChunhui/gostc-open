<script setup>
import {onBeforeMount, ref} from "vue";
import {
  apiAdminSystemPlanCreate,
  apiAdminSystemPlanDelete,
  apiAdminSystemPlanPage,
  apiAdminSystemPlanUpdate
} from "../../../api/admin/system_plan.js";
import {apiAdminSystemUserGroupList} from "../../../api/admin/system_user_group.js";
import AppCard from "../../../layout/components/AppCard.vue";
import SearchCard from "../../../layout/components/SearchCard.vue";
import SearchItem from "../../../layout/components/SearchItem.vue";
import {generateTableColumns} from "./tableColumns.js";
import Modal from "../../../components/Modal.vue";
import {requiredRule} from "../../../utils/formDataRule.js";

const emptyData = () => ({
  indexValue: 1000,
  name: '',
  groupCode: null,
  price: '',
  durationDays: 30,
  status: 1,
  remark: '',
})

const state = ref({
  table: {
    searchLoading: false,
    search: {page: 1, size: 10, name: '', groupCode: null, status: null},
    list: [],
    total: 0,
    minWidth: 1200,
  },
  create: {
    open: false,
    loading: false,
    data: emptyData(),
    dataRules: {
      name: requiredRule('名称不能为空'),
      groupCode: requiredRule('请选择目标用户组'),
      price: requiredRule('售价不能为空'),
    },
  },
  update: {
    open: false,
    loading: false,
    data: {code: '', ...emptyData()},
    dataRules: {
      name: requiredRule('名称不能为空'),
      groupCode: requiredRule('请选择目标用户组'),
      price: requiredRule('售价不能为空'),
    },
  }
})

const groupOptions = ref([])
const statusOptions = [
  {label: '上架', value: 1},
  {label: '下架', value: 2},
]
const loadOptions = async () => {
  const res = await apiAdminSystemUserGroupList({})
  groupOptions.value = (res.data || []).map(g => ({label: g.name, value: g.code}))
}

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
    let res = await apiAdminSystemPlanPage(state.value.table.search)
    state.value.table.list = res.data.list || []
    state.value.table.total = res.data.total || 0
  } finally {
    state.value.table.searchLoading = false
  }
}

const openCreate = () => {
  state.value.create.data = emptyData()
  state.value.create.open = true
}

const closeCreate = () => {
  state.value.create.open = false
}

const openUpdate = (row) => {
  state.value.update.open = true
  state.value.update.data = {
    code: row.code,
    indexValue: row.indexValue,
    name: row.name,
    groupCode: row.groupCode,
    price: row.price,
    durationDays: row.durationDays,
    status: row.status,
    remark: row.remark || '',
  }
}

const closeUpdate = () => {
  state.value.update.open = false
}

const createRef = ref()
const createFunc = () => {
  createRef.value.validate(async valid => {
    if (!valid) {
      try {
        state.value.create.loading = true
        await apiAdminSystemPlanCreate(state.value.create.data)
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
        await apiAdminSystemPlanUpdate(state.value.update.data)
        searchTable()
        closeUpdate()
      } finally {
        state.value.update.loading = false
      }
    }
  })
}

const deleteFunc = async (row) => {
  await apiAdminSystemPlanDelete({code: row.code})
  searchTable()
}

const tableColumns = generateTableColumns(openUpdate, deleteFunc)

onBeforeMount(() => {
  pageFunc()
  loadOptions()
})

</script>

<template>
  <div>
    <SearchCard :show-border="false" space>
      <SearchItem
          type="input"
          :label-width="70"
          clearable
          label="名称"
          @onChange="value => state.table.search.name=value"
      ></SearchItem>
      <SearchItem
          type="select"
          :label-width="90"
          clearable
          label="目标用户组"
          :options="groupOptions"
          @onChange="value => state.table.search.groupCode=value"
      ></SearchItem>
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
          <n-button type="primary" :focusable="false" @click="openCreate">新增</n-button>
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
          <n-empty description="暂无套餐商品"/>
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
        title="新增套餐商品"
        width="560px"
        confirm-text="保存"
        cancel-text="取消"
        :confirm-loading="state.create.loading"
        @on-confirm="createFunc"
        @on-cancel="closeCreate"
        mask-close
    >
      <n-alert type="info" :show-icon="false" style="margin-bottom:12px">
        套餐商品用现金售卖用户组权益（如月卡/季卡/年卡），一个用户组可挂多档商品；节点套餐仍用积分购买。
      </n-alert>
      <n-form ref="createRef" :rules="state.create.dataRules" :model="state.create.data">
        <n-form-item path="name" label="商品名称">
          <n-input v-model:value.trim="state.create.data.name" placeholder="如：专业版月卡"></n-input>
        </n-form-item>
        <n-form-item path="groupCode" label="目标用户组">
          <n-select
              v-model:value="state.create.data.groupCode"
              filterable
              clearable
              :options="groupOptions"
              placeholder="支付成功后授予的用户组"
          ></n-select>
        </n-form-item>
        <n-form-item path="price" label="售价(元)">
          <n-input v-model:value.trim="state.create.data.price" placeholder="如：30"></n-input>
        </n-form-item>
        <n-form-item path="durationDays" label="有效天数(0=永久)">
          <n-input-number v-model:value="state.create.data.durationDays" :min="0" style="width: 100%"></n-input-number>
        </n-form-item>
        <n-form-item path="status" label="状态">
          <n-select v-model:value="state.create.data.status" :options="statusOptions"></n-select>
        </n-form-item>
        <n-form-item path="indexValue" label="排序(越小越靠前)">
          <n-input-number v-model:value="state.create.data.indexValue" :min="0" style="width: 100%"></n-input-number>
        </n-form-item>
        <n-form-item path="remark" label="备注">
          <n-input
              v-model:value="state.create.data.remark"
              type="textarea"
              placeholder="选填，最多500字"
              maxlength="500"
              :autosize="{minRows: 2, maxRows: 4}"
          ></n-input>
        </n-form-item>
      </n-form>
    </Modal>

    <Modal
        :show="state.update.open"
        title="修改套餐商品"
        width="560px"
        confirm-text="保存"
        cancel-text="取消"
        :confirm-loading="state.update.loading"
        @on-confirm="updateFunc"
        @on-cancel="closeUpdate"
        mask-close
    >
      <n-form ref="updateRef" :rules="state.update.dataRules" :model="state.update.data">
        <n-form-item path="name" label="商品名称">
          <n-input v-model:value.trim="state.update.data.name"></n-input>
        </n-form-item>
        <n-form-item path="groupCode" label="目标用户组">
          <n-select
              v-model:value="state.update.data.groupCode"
              filterable
              clearable
              :options="groupOptions"
          ></n-select>
        </n-form-item>
        <n-form-item path="price" label="售价(元)">
          <n-input v-model:value.trim="state.update.data.price"></n-input>
        </n-form-item>
        <n-form-item path="durationDays" label="有效天数(0=永久)">
          <n-input-number v-model:value="state.update.data.durationDays" :min="0" style="width: 100%"></n-input-number>
        </n-form-item>
        <n-form-item path="status" label="状态">
          <n-select v-model:value="state.update.data.status" :options="statusOptions"></n-select>
        </n-form-item>
        <n-form-item path="indexValue" label="排序(越小越靠前)">
          <n-input-number v-model:value="state.update.data.indexValue" :min="0" style="width: 100%"></n-input-number>
        </n-form-item>
        <n-form-item path="remark" label="备注">
          <n-input
              v-model:value="state.update.data.remark"
              type="textarea"
              placeholder="选填，最多500字"
              maxlength="500"
              :autosize="{minRows: 2, maxRows: 4}"
          ></n-input>
        </n-form-item>
      </n-form>
    </Modal>
  </div>
</template>

<style scoped lang="scss">

</style>
