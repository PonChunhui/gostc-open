<script setup>
import {computed, h, onBeforeMount, ref} from "vue";
import {NButton, NSpace} from "naive-ui";
import {
  apiAdminSystemUserGroupCreate,
  apiAdminSystemUserGroupDelete,
  apiAdminSystemUserGroupPage,
  apiAdminSystemUserGroupUpdate
} from "../../../api/admin/system_user_group.js";
import {
  apiAdminSystemPlanPage,
  apiAdminSystemPlanCreate,
  apiAdminSystemPlanUpdate,
  apiAdminSystemPlanDelete
} from "../../../api/admin/system_plan.js";
import {apiAdminGostNodeList} from "../../../api/admin/gost_node.js";
import AppCard from "../../../layout/components/AppCard.vue";
import SearchCard from "../../../layout/components/SearchCard.vue";
import SearchItem from "../../../layout/components/SearchItem.vue";
import {generateTableColumns} from "./tableColumns.js";
import Modal from "../../../components/Modal.vue";
import {requiredRule} from "../../../utils/formDataRule.js";

const emptyData = () => ({
  indexValue: 1000,
  name: '',
  remark: '',
  nodeCodes: [],
  tunnelLimit: 0,
  monthTraffic: 0,
  limiter: 0,
  rLimiter: 0,
  connRate: 0,
  cLimiter: 0,
})

const state = ref({
  table: {
    searchLoading: false,
    search: {page: 1, size: 10, name: ''},
    list: [],
    total: 0,
    minWidth: 1100,
  },
  create: {
    open: false, loading: false,
    data: emptyData(),
    dataRules: {name: requiredRule('名称不能为空')},
  },
  update: {
    open: false, loading: false,
    data: {code: '', ...emptyData()},
    dataRules: {name: requiredRule('名称不能为空')},
  },
  tiers: {
    open: false, group: null, loading: false, list: [],
  },
  tierEdit: {
    open: false, loading: false, isCreate: true,
    data: {code: '', name: '', price: '', durationDays: 30, status: 1, indexValue: 1000, remark: ''},
    dataRules: {name: requiredRule('档位名称不能为空'), price: requiredRule('售价不能为空')},
  },
})

const nodeOptions = ref([])
const loadOptions = async () => {
  const nodeRes = await apiAdminGostNodeList({})
  nodeOptions.value = (nodeRes.data || []).map(n => ({label: n.name, value: n.code}))
}

const buildPayload = (data) => ({
  ...data,
  nodeCodes: (data.nodeCodes || []).join(','),
})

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
    let res = await apiAdminSystemUserGroupPage(state.value.table.search)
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
    remark: row.remark || '',
    nodeCodes: row.nodeCodes ? row.nodeCodes.split(',').filter(v => v) : [],
    tunnelLimit: row.tunnelLimit,
    monthTraffic: row.monthTraffic,
    limiter: row.limiter || 0,
    rLimiter: row.rLimiter || 0,
    connRate: row.connRate || 0,
    cLimiter: row.cLimiter || 0,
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
        await apiAdminSystemUserGroupCreate(buildPayload(state.value.create.data))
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
        await apiAdminSystemUserGroupUpdate(buildPayload(state.value.update.data))
        searchTable()
        closeUpdate()
      } finally {
        state.value.update.loading = false
      }
    }
  })
}

const deleteFunc = async (row) => {
  await apiAdminSystemUserGroupDelete({code: row.code})
  searchTable()
}

// ---- 时长档位管理（内嵌于会员套餐）----
const openTiers = async (row) => {
  state.value.tiers.group = row
  state.value.tiers.open = true
  await loadTiers()
}
const closeTiers = () => { state.value.tiers.open = false }
const loadTiers = async () => {
  try {
    state.value.tiers.loading = true
    const res = await apiAdminSystemPlanPage({page: 1, size: 100, groupCode: state.value.tiers.group.code})
    state.value.tiers.list = res.data.list || []
  } finally {
    state.value.tiers.loading = false
  }
}
const openTierCreate = () => {
  state.value.tierEdit.isCreate = true
  state.value.tierEdit.data = {code: '', name: '', price: '', durationDays: 30, status: 1, indexValue: 1000, remark: ''}
  state.value.tierEdit.open = true
}
const openTierUpdate = (tier) => {
  state.value.tierEdit.isCreate = false
  state.value.tierEdit.data = {
    code: tier.code, name: tier.name, price: tier.price,
    durationDays: tier.durationDays, status: tier.status,
    indexValue: tier.indexValue, remark: tier.remark || '',
  }
  state.value.tierEdit.open = true
}
const closeTierEdit = () => { state.value.tierEdit.open = false }
const tierEditRef = ref()
const tierEditFunc = () => {
  tierEditRef.value.validate(async valid => {
    if (!valid) {
      try {
        state.value.tierEdit.loading = true
        const payload = {...state.value.tierEdit.data, groupCode: state.value.tiers.group.code}
        if (state.value.tierEdit.isCreate) {
          await apiAdminSystemPlanCreate(payload)
        } else {
          await apiAdminSystemPlanUpdate(payload)
        }
        closeTierEdit()
        await loadTiers()
      } finally {
        state.value.tierEdit.loading = false
      }
    }
  })
}
const tierDeleteFunc = (tier) => {
  $dialog.warning({
    title: '删除档位',
    content: `确认删除档位「${tier.name}」吗? 存量订单按下单快照结算，不受影响。`,
    positiveText: '确认',
    negativeText: '取消',
    positiveButtonProps: {type: 'error', focusable: false},
    negativeButtonProps: {focusable: false},
    async onPositiveClick() {
      await apiAdminSystemPlanDelete({code: tier.code})
      await loadTiers()
    }
  })
}
const tierStatusText = (s) => s === 1 ? '上架' : '下架'
const tierDurationText = (d) => d > 0 ? d + ' 天' : '永久'
const tierColumns = computed(() => [
  {title: '档位名称', key: 'name', ellipsis: {tooltip: true}},
  {title: '售价(元)', key: 'price', width: 90},
  {title: '时长', width: 80, render: (row) => tierDurationText(row.durationDays)},
  {title: '状态', width: 70, render: (row) => tierStatusText(row.status)},
  {
    title: '操作', width: 130, render(row) {
      return h(NSpace, {size: 'small'}, {
        default: () => [
          h(NButton, {size: 'small', type: 'success', quaternary: true, onClick: () => openTierUpdate(row)}, {default: () => '修改'}),
          h(NButton, {size: 'small', type: 'error', quaternary: true, onClick: () => tierDeleteFunc(row)}, {default: () => '删除'}),
        ]
      })
    }
  },
])

const tableColumns = generateTableColumns(openUpdate, deleteFunc, openTiers)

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
      <SearchItem type="custom">
        <n-space>
          <n-button type="primary" :focusable="false" @click="searchTable">搜索</n-button>
          <n-button :focusable="false" @click="refreshTable">刷新</n-button>
          <n-button type="primary" :focusable="false" @click="openCreate">新增</n-button>
        </n-space>
      </SearchItem>
    </SearchCard>

    <AppCard :show-border="false">
      <n-alert type="info" :show-icon="false">
        会员套餐定义权益（可用节点/隧道数/速率/月流量）；「时长档位」配置售价×时长（月卡/季卡/年卡）。用户购买后权益快照锁定本周期，隧道含在会员里不再单独扣积分。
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
          <n-empty description="暂无会员套餐"/>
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
        title="新增会员套餐"
        width="560px"
        confirm-text="保存"
        cancel-text="取消"
        :confirm-loading="state.create.loading"
        @on-confirm="createFunc"
        @on-cancel="closeCreate"
        mask-close
    >
      <n-form ref="createRef" :rules="state.create.dataRules" :model="state.create.data">
        <n-form-item path="name" label="套餐名称">
          <n-input v-model:value.trim="state.create.data.name" placeholder="如：专业版"></n-input>
        </n-form-item>
        <n-form-item path="indexValue" label="排序(越小越靠前)">
          <n-input-number v-model:value="state.create.data.indexValue" :min="0" style="width: 100%"></n-input-number>
        </n-form-item>
        <n-form-item path="nodeCodes" label="可用节点(留空=全部)">
          <n-select
              v-model:value="state.create.data.nodeCodes"
              multiple filterable clearable
              :options="nodeOptions"
              placeholder="不选择则允许使用全部节点"
          ></n-select>
        </n-form-item>
        <n-form-item path="tunnelLimit" label="隧道数量上限(0=不限)">
          <n-input-number v-model:value="state.create.data.tunnelLimit" :min="0" style="width: 100%"></n-input-number>
        </n-form-item>
        <n-form-item path="monthTraffic" label="每月流量上限GB(0=不限,近30天)">
          <n-input-number v-model:value="state.create.data.monthTraffic" :min="0" style="width: 100%"></n-input-number>
        </n-form-item>
        <n-form-item path="limiter" label="隧道速率Mbps(0=不限)">
          <n-input-number v-model:value="state.create.data.limiter" :min="0" style="width: 100%"></n-input-number>
        </n-form-item>
        <n-form-item path="rLimiter" label="并发数(0=不限)">
          <n-input-number v-model:value="state.create.data.rLimiter" :min="0" style="width: 100%"></n-input-number>
        </n-form-item>
        <n-form-item path="connRate" label="新建连接速率个/秒(0=不限)">
          <n-input-number v-model:value="state.create.data.connRate" :min="0" style="width: 100%"></n-input-number>
        </n-form-item>
        <n-form-item path="cLimiter" label="连接数(0=不限)">
          <n-input-number v-model:value="state.create.data.cLimiter" :min="0" style="width: 100%"></n-input-number>
        </n-form-item>
        <n-form-item path="remark" label="备注">
          <n-input
              v-model:value="state.create.data.remark"
              type="textarea" placeholder="选填，最多500字" maxlength="500"
              :autosize="{minRows: 2, maxRows: 4}"
          ></n-input>
        </n-form-item>
      </n-form>
    </Modal>

    <Modal
        :show="state.update.open"
        title="修改会员套餐"
        width="560px"
        confirm-text="保存"
        cancel-text="取消"
        :confirm-loading="state.update.loading"
        @on-confirm="updateFunc"
        @on-cancel="closeUpdate"
        mask-close
    >
      <n-alert type="warning" :show-icon="false" style="margin-bottom:12px">
        修改只影响新购用户；已购用户权益快照锁定至本周期结束。
      </n-alert>
      <n-form ref="updateRef" :rules="state.update.dataRules" :model="state.update.data">
        <n-form-item path="name" label="套餐名称">
          <n-input v-model:value.trim="state.update.data.name"></n-input>
        </n-form-item>
        <n-form-item path="indexValue" label="排序(越小越靠前)">
          <n-input-number v-model:value="state.update.data.indexValue" :min="0" style="width: 100%"></n-input-number>
        </n-form-item>
        <n-form-item path="nodeCodes" label="可用节点(留空=全部)">
          <n-select
              v-model:value="state.update.data.nodeCodes"
              multiple filterable clearable
              :options="nodeOptions"
          ></n-select>
        </n-form-item>
        <n-form-item path="tunnelLimit" label="隧道数量上限(0=不限)">
          <n-input-number v-model:value="state.update.data.tunnelLimit" :min="0" style="width: 100%"></n-input-number>
        </n-form-item>
        <n-form-item path="monthTraffic" label="每月流量上限GB(0=不限,近30天)">
          <n-input-number v-model:value="state.update.data.monthTraffic" :min="0" style="width: 100%"></n-input-number>
        </n-form-item>
        <n-form-item path="limiter" label="隧道速率Mbps(0=不限)">
          <n-input-number v-model:value="state.update.data.limiter" :min="0" style="width: 100%"></n-input-number>
        </n-form-item>
        <n-form-item path="rLimiter" label="并发数(0=不限)">
          <n-input-number v-model:value="state.update.data.rLimiter" :min="0" style="width: 100%"></n-input-number>
        </n-form-item>
        <n-form-item path="connRate" label="新建连接速率个/秒(0=不限)">
          <n-input-number v-model:value="state.update.data.connRate" :min="0" style="width: 100%"></n-input-number>
        </n-form-item>
        <n-form-item path="cLimiter" label="连接数(0=不限)">
          <n-input-number v-model:value="state.update.data.cLimiter" :min="0" style="width: 100%"></n-input-number>
        </n-form-item>
        <n-form-item path="remark" label="备注">
          <n-input
              v-model:value="state.update.data.remark"
              type="textarea" placeholder="选填，最多500字" maxlength="500"
              :autosize="{minRows: 2, maxRows: 4}"
          ></n-input>
        </n-form-item>
      </n-form>
    </Modal>

    <Modal
        :show="state.tiers.open"
        :title="'时长档位 · ' + (state.tiers.group ? state.tiers.group.name : '')"
        width="640px"
        confirm-text="新增档位"
        cancel-text="关闭"
        @on-confirm="openTierCreate"
        @on-cancel="closeTiers"
        mask-close
    >
      <n-data-table
          :columns="tierColumns"
          :data="state.tiers.list"
          :bordered="false"
          :loading="state.tiers.loading"
      >
        <template #empty>
          <n-empty description="暂无档位，点击「新增档位」配置月卡/季卡/年卡"/>
        </template>
      </n-data-table>
    </Modal>

    <Modal
        :show="state.tierEdit.open"
        :title="state.tierEdit.isCreate ? '新增档位' : '修改档位'"
        width="440px"
        confirm-text="保存"
        cancel-text="取消"
        :confirm-loading="state.tierEdit.loading"
        @on-confirm="tierEditFunc"
        @on-cancel="closeTierEdit"
        mask-close
    >
      <n-form ref="tierEditRef" :rules="state.tierEdit.dataRules" :model="state.tierEdit.data">
        <n-form-item path="name" label="档位名称">
          <n-input v-model:value.trim="state.tierEdit.data.name" placeholder="如：专业版月卡"></n-input>
        </n-form-item>
        <n-form-item path="price" label="售价(元)">
          <n-input v-model:value.trim="state.tierEdit.data.price" placeholder="如：30"></n-input>
        </n-form-item>
        <n-form-item path="durationDays" label="有效天数(0=永久)">
          <n-input-number v-model:value="state.tierEdit.data.durationDays" :min="0" style="width: 100%"></n-input-number>
        </n-form-item>
        <n-form-item path="status" label="状态">
          <n-select v-model:value="state.tierEdit.data.status"
                    :options="[{label:'上架',value:1},{label:'下架',value:2}]"></n-select>
        </n-form-item>
        <n-form-item path="indexValue" label="排序(越小越靠前)">
          <n-input-number v-model:value="state.tierEdit.data.indexValue" :min="0" style="width: 100%"></n-input-number>
        </n-form-item>
        <n-form-item path="remark" label="备注">
          <n-input v-model:value="state.tierEdit.data.remark" type="textarea" placeholder="选填"
                   :autosize="{minRows: 2, maxRows: 3}"></n-input>
        </n-form-item>
      </n-form>
    </Modal>
  </div>
</template>

<style scoped lang="scss">

</style>
