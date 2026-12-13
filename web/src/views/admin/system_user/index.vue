<script setup>
import {onBeforeMount, ref} from "vue";
import {
  apiAdminSystemUserCreate,
  apiAdminSystemUserDelete,
  apiAdminSystemUserPage,
  apiAdminSystemUserUpdate,
  apiAdminSystemUserBan,
  apiAdminSystemUserQuotaQuery,
  apiAdminSystemUserQuotaSave
} from "../../../api/admin/system_user.js";
import {apiAdminSystemUserGroupList} from "../../../api/admin/system_user_group.js";
import AppCard from "../../../layout/components/AppCard.vue";
import SearchCard from "../../../layout/components/SearchCard.vue";
import SearchItem from "../../../layout/components/SearchItem.vue";
import {generateTableColumns} from "./tableColumns.js";
import Modal from "../../../components/Modal.vue";
import {requiredRule} from "../../../utils/formDataRule.js";
import moment from "moment";
import router from "../../../router/index.js";

const state = ref({
  table: {
    searchLoading: false,
    search: {
      page: 1,
      size: 10,
      account: '',
      admin: 0,
      status: 0,
    },
    list: [],
    total: 0,
    minWidth: 1770,
  },
  create: {
    open: false,
    loading: false,
    data: {
      account: '',
      password: '',
      amount: '0',
      admin: 2,
      remark: '',
      groupCode: '',
    },
    dataRules: {
      account: requiredRule('账号不能为空'),
      password: requiredRule('密码不能为空'),
    },
  },
  update: {
    open: false,
    loading: false,
    data: {
      code: '',
      account: '',
      password: '',
      amount: '0',
      admin: 2,
      remark: '',
      groupCode: '',
      groupExpAt: null,
      fallbackGroupCode: '',
    },
    dataRules: {
      account: requiredRule('账号不能为空'),
    },
  },
  ban: {
    open: false,
    loading: false,
    data: {
      code: '',
      account: '',
      reason: '',
    },
  },
  quota: {
    open: false,
    loading: false,
    account: '',
    data: {
      code: '',
      tunnelLimit: -1,
      monthTraffic: -1,
      nodeCodes: '',
      configCodes: '',
      remark: '',
    },
    info: {
      groupName: '',
      groupTunnelLimit: 0,
      groupMonthTraffic: 0,
      effectiveName: '',
      effectiveTunnelLimit: 0,
      effectiveMonthTraffic: 0,
    },
  }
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
    let res = await apiAdminSystemUserPage(state.value.table.search)
    state.value.table.list = res.data.list
    state.value.table.total = res.data.total
  } finally {
    state.value.table.searchLoading = false
  }
}

const openCreate = () => {
  state.value.create.data = {
    account: '',
    password: '',
    amount: '0',
    admin: 2,
    remark: '',
    groupCode: '',
  }
  state.value.create.open = true
}

const closeCreate = () => {
  state.value.create.open = false
}

const openUpdate = (row) => {
  state.value.update.open = true
  state.value.update.data = {
    code: row.code,
    account: row.account,
    password: '',
    amount: row.amount,
    admin: row.admin,
    remark: row.remark || '',
    groupCode: row.groupCode || '',
    groupExpAt: row.groupExpAt ? moment(row.groupExpAt).unix() * 1000 : null,
    fallbackGroupCode: row.prevGroupCode || '',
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
        await apiAdminSystemUserCreate(state.value.create.data)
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
        await apiAdminSystemUserUpdate({
          ...state.value.update.data,
          groupExpAt: state.value.update.data.groupExpAt ? Math.floor(state.value.update.data.groupExpAt / 1000) : 0,
        })
        searchTable()
        closeUpdate()
      } finally {
        state.value.update.loading = false
      }
    }
  })
}

const deleteFunc = async (row) => {
  try {
    await apiAdminSystemUserDelete({code: row.code})
    searchTable()
  } finally {
  }
}

const openBan = (row) => {
  state.value.ban.data = {
    code: row.code,
    account: row.account,
    reason: '',
  }
  state.value.ban.open = true
}

const closeBan = () => {
  state.value.ban.open = false
}

const banFunc = async () => {
  try {
    state.value.ban.loading = true
    await apiAdminSystemUserBan({
      code: state.value.ban.data.code,
      status: 2,
      reason: state.value.ban.data.reason,
    })
    searchTable()
    closeBan()
  } finally {
    state.value.ban.loading = false
  }
}

const unbanFunc = (row) => {
  $dialog.warning({
    maskClosable: true,
    closable: false,
    showIcon: true,
    title: '解封',
    content: `确认解封用户「${row.account}」吗?`,
    negativeText: '取消',
    positiveText: '确认',
    negativeButtonProps: {focusable: false},
    positiveButtonProps: {type: 'success', focusable: false},
    async onPositiveClick() {
      await apiAdminSystemUserBan({code: row.code, status: 1, reason: ''})
      searchTable()
    }
  })
}

const limitText = (v) => v > 0 ? v : '不限'
const trafficText = (v) => v > 0 ? v + ' GB' : '不限'

const openQuota = async (row) => {
  state.value.quota.account = row.account
  state.value.quota.data = {
    code: row.code,
    tunnelLimit: -1,
    monthTraffic: -1,
    nodeCodes: '',
    configCodes: '',
    remark: '',
  }
  state.value.quota.info = {
    groupName: '', groupTunnelLimit: 0, groupMonthTraffic: 0,
    effectiveName: '', effectiveTunnelLimit: 0, effectiveMonthTraffic: 0,
  }
  state.value.quota.open = true
  try {
    state.value.quota.loading = true
    const res = await apiAdminSystemUserQuotaQuery({code: row.code})
    const d = res.data || {}
    state.value.quota.data = {
      code: row.code,
      tunnelLimit: d.tunnelLimit ?? -1,
      monthTraffic: d.monthTraffic ?? -1,
      nodeCodes: d.nodeCodes || '',
      configCodes: d.configCodes || '',
      remark: d.remark || '',
    }
    state.value.quota.info = {
      groupName: d.groupName || '',
      groupTunnelLimit: d.groupTunnelLimit || 0,
      groupMonthTraffic: d.groupMonthTraffic || 0,
      effectiveName: d.effectiveName || '',
      effectiveTunnelLimit: d.effectiveTunnelLimit || 0,
      effectiveMonthTraffic: d.effectiveMonthTraffic || 0,
    }
  } finally {
    state.value.quota.loading = false
  }
}

const closeQuota = () => {
  state.value.quota.open = false
}

const quotaFunc = async () => {
  try {
    state.value.quota.loading = true
    await apiAdminSystemUserQuotaSave({...state.value.quota.data})
    searchTable()
    closeQuota()
  } finally {
    state.value.quota.loading = false
  }
}

const openDetail = (row) => {
  router.push({name: 'AdminSystemUserDetail', query: {code: row.code}})
}

const tableColumns = generateTableColumns(openUpdate, deleteFunc, openBan, unbanFunc, openQuota, openDetail)

const groupOptions = ref([{label: '无组(不限制)', value: ''}])
const loadGroups = async () => {
  const res = await apiAdminSystemUserGroupList({})
  groupOptions.value = [{label: '无组(不限制)', value: ''}].concat(
      (res.data || []).map(g => ({label: g.name, value: g.code}))
  )
}

onBeforeMount(() => {
  pageFunc()
  loadGroups()
})

</script>

<template>
  <div>
    <SearchCard :show-border="false" space>
      <SearchItem
          type="input"
          :label-width="70"
          clearable
          label="账号"
          @onChange="value => state.table.search.account=value"
      ></SearchItem>
      <SearchItem
          type="select"
          :label-width="70"
          label="角色"
          :default="0"
          :options="[
              {value:'全部',key:0},
              {value:'管理员',key:1},
              {value:'普通用户',key:2}
          ]"
          @onChange="value => state.table.search.admin=value"
      ></SearchItem>
      <SearchItem
          type="select"
          :label-width="70"
          label="状态"
          :default="0"
          :options="[
              {value:'全部',key:0},
              {value:'正常',key:1},
              {value:'已封禁',key:2}
          ]"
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
      />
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
        title="新增用户"
        width="400px"
        confirm-text="保存"
        cancel-text="取消"
        :confirm-loading="state.create.loading"
        @on-confirm="createFunc"
        @on-cancel="closeCreate"
        mask-close
    >
      <n-form ref="createRef" :rules="state.create.dataRules" :model="state.create.data">
        <n-form-item path="account" label="账号">
          <n-input v-model:value.trim="state.create.data.account"></n-input>
        </n-form-item>
        <n-form-item path="password" label="密码">
          <n-input v-model:value.trim="state.create.data.password"></n-input>
        </n-form-item>
        <n-form-item path="admin" label="角色(重新登录生效)">
          <n-select
              v-model:value="state.create.data.admin"
              :default-value="state.create.data.admin"
              :options="[{label:'管理员',value:1},{label:'普通用户',value:2}]"
          ></n-select>
        </n-form-item>
        <n-form-item path="amount" label="积分">
          <n-input v-model:value.trim="state.create.data.amount"></n-input>
        </n-form-item>
        <n-form-item path="groupCode" label="会员套餐">
          <n-select
              v-model:value="state.create.data.groupCode"
              :options="groupOptions"
          ></n-select>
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
        title="修改用户"
        width="400px"
        confirm-text="保存"
        cancel-text="取消"
        :confirm-loading="state.update.loading"
        @on-confirm="updateFunc"
        @on-cancel="closeUpdate"
        mask-close
    >
      <n-form ref="updateRef" :rules="state.update.dataRules" :model="state.update.data">
        <n-form-item path="account" label="账号">
          <n-input v-model:value.trim="state.update.data.account"></n-input>
        </n-form-item>
        <n-form-item path="password" label="密码">
          <n-input v-model:value.trim="state.update.data.password"></n-input>
        </n-form-item>
        <n-form-item path="admin" label="角色(重新登录生效)">
          <n-select
              v-model:value="state.update.data.admin"
              :default-value="state.update.data.admin"
              :options="[{label:'管理员',value:1},{label:'普通用户',value:2}]"
          ></n-select>
        </n-form-item>
        <n-form-item path="amount" label="积分">
          <n-input v-model:value.trim="state.update.data.amount"></n-input>
        </n-form-item>
        <n-form-item path="groupCode" label="会员套餐">
          <n-select
              v-model:value="state.update.data.groupCode"
              :options="groupOptions"
          ></n-select>
        </n-form-item>
        <n-form-item path="groupExpAt" label="会员到期时间">
          <n-space vertical style="width: 100%">
            <n-date-picker
                v-model:value="state.update.data.groupExpAt"
                type="datetime"
                clearable
                placeholder="留空表示永久"
                style="width: 100%"
            ></n-date-picker>
            <span style="font-size: 12px; color: #999">留空表示永久；设置到期时间后，到期自动回落到下方“到期回落组”</span>
          </n-space>
        </n-form-item>
        <n-form-item v-if="state.update.data.groupExpAt > 0" path="fallbackGroupCode" label="到期回落组">
          <n-space vertical style="width: 100%">
            <n-select
                v-model:value="state.update.data.fallbackGroupCode"
                :options="groupOptions"
                placeholder="留空=到期回落平台默认免费套餐"
            ></n-select>
            <span style="font-size: 12px; color: #999">到期后自动切换到该套餐；留空则回落平台默认免费套餐（基础配置·注册默认会员套餐）</span>
          </n-space>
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

    <Modal
        :show="state.ban.open"
        title="封禁用户"
        width="400px"
        confirm-text="确认封禁"
        cancel-text="取消"
        :confirm-loading="state.ban.loading"
        @on-confirm="banFunc"
        @on-cancel="closeBan"
        mask-close
    >
      <n-form :model="state.ban.data">
        <n-form-item label="账号">
          <n-input :value="state.ban.data.account" disabled></n-input>
        </n-form-item>
        <n-form-item label="封禁原因">
          <n-input
              v-model:value="state.ban.data.reason"
              type="textarea"
              placeholder="选填，最多500字，将展示给被封禁用户"
              maxlength="500"
              :autosize="{minRows: 2, maxRows: 4}"
          ></n-input>
        </n-form-item>
      </n-form>
    </Modal>

    <Modal
        :show="state.quota.open"
        :title="`配额覆盖 - ${state.quota.account}`"
        width="460px"
        confirm-text="保存"
        cancel-text="取消"
        :confirm-loading="state.quota.loading"
        @on-confirm="quotaFunc"
        @on-cancel="closeQuota"
        mask-close
    >
      <n-form :model="state.quota.data">
        <n-form-item label="组基线">
          <span style="font-size: 12px; color: #999">
            {{ state.quota.info.groupName || '无组' }}：隧道 {{ limitText(state.quota.info.groupTunnelLimit) }}，月流量 {{ trafficText(state.quota.info.groupMonthTraffic) }}
          </span>
        </n-form-item>
        <n-form-item label="当前生效">
          <span style="font-size: 12px; color: #999">
            {{ state.quota.info.effectiveName || '无限制' }}：隧道 {{ limitText(state.quota.info.effectiveTunnelLimit) }}，月流量 {{ trafficText(state.quota.info.effectiveMonthTraffic) }}
          </span>
        </n-form-item>
        <n-form-item label="隧道数量上限">
          <n-space vertical style="width: 100%">
            <n-input-number v-model:value="state.quota.data.tunnelLimit" :min="-1" :precision="0" style="width: 100%"></n-input-number>
            <span style="font-size: 12px; color: #999">-1=继承会员套餐，0=不限制，&gt;0=显式上限</span>
          </n-space>
        </n-form-item>
        <n-form-item label="每月流量上限(GB)">
          <n-space vertical style="width: 100%">
            <n-input-number v-model:value="state.quota.data.monthTraffic" :min="-1" :precision="0" style="width: 100%"></n-input-number>
            <span style="font-size: 12px; color: #999">-1=继承会员套餐，0=不限制，&gt;0=显式上限</span>
          </n-space>
        </n-form-item>
        <n-form-item label="节点白名单">
          <n-input v-model:value="state.quota.data.nodeCodes" placeholder="空=继承，*=全部，逗号分隔=覆盖"></n-input>
        </n-form-item>
        <n-form-item label="套餐白名单">
          <n-input v-model:value="state.quota.data.configCodes" placeholder="空=继承，*=全部，逗号分隔=覆盖"></n-input>
        </n-form-item>
        <n-form-item label="备注">
          <n-input
              v-model:value="state.quota.data.remark"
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