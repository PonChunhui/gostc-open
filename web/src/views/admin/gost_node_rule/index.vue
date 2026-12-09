<script setup>
import {onBeforeMount, ref} from "vue";
import {
  apiAdminGostNodeRuleCreate,
  apiAdminGostNodeRuleDelete,
  apiAdminGostNodeRuleList,
  apiAdminGostNodeRuleUpdate
} from "../../../api/admin/gost_node_rule.js";
import {apiAdminSystemUserList} from "../../../api/admin/system_user.js";
import AppCard from "../../../layout/components/AppCard.vue";
import Modal from "../../../components/Modal.vue";
import {generateTableColumns} from "./tableColumns.js";
import {requiredRule} from "../../../utils/formDataRule.js";

const kindOptions = [
  {label: '指定用户独享', value: 'exclusive_user'},
]

const emptyData = () => ({
  name: '',
  kind: 'exclusive_user',
  userCode: null,
})

const dataRules = {
  name: requiredRule('规则名称不能为空'),
  userCode: requiredRule('请选择独享用户'),
}

const state = ref({
  table: {
    loading: false,
    list: [],
    minWidth: 900,
  },
  create: {
    open: false,
    loading: false,
    data: emptyData(),
    dataRules,
  },
  update: {
    open: false,
    loading: false,
    data: {code: '', ...emptyData()},
    dataRules,
  },
  users: [],
  usersLoading: false,
})

const loadList = async () => {
  try {
    state.value.table.loading = true
    let res = await apiAdminGostNodeRuleList({})
    state.value.table.list = res.data || []
  } finally {
    state.value.table.loading = false
  }
}

const searchUsers = async (account) => {
  if (!account) {
    state.value.users = []
    return
  }
  try {
    state.value.usersLoading = true
    let res = await apiAdminSystemUserList({account: account})
    state.value.users = res.data || []
  } finally {
    state.value.usersLoading = false
  }
}

const openCreate = () => {
  state.value.create.data = emptyData()
  state.value.users = []
  state.value.create.open = true
}

const closeCreate = () => {
  state.value.create.open = false
}

const openUpdate = (row) => {
  state.value.update.data = {
    code: row.code,
    name: row.name,
    kind: row.kind,
    userCode: row.userCode,
  }
  state.value.users = row.userCode ? [{code: row.userCode, account: row.userAccount || row.userCode}] : []
  state.value.update.open = true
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
        await apiAdminGostNodeRuleCreate(state.value.create.data)
        await loadList()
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
        await apiAdminGostNodeRuleUpdate(state.value.update.data)
        await loadList()
        closeUpdate()
      } finally {
        state.value.update.loading = false
      }
    }
  })
}

const deleteFunc = async (row) => {
  await apiAdminGostNodeRuleDelete({code: row.code})
  await loadList()
}

const tableColumns = generateTableColumns(openUpdate, deleteFunc)

onBeforeMount(() => {
  loadList()
})
</script>

<template>
  <div>
    <AppCard :show-border="false">
      <n-alert type="info" :closable="false">
        规则是节点的使用门槛：普通用户在该节点新建隧道/转发/代理/P2P/域名解析时校验，已创建的服务不受影响。
        独享用户在新建规则时指定，节点编辑中勾选规则即可生效；同一节点挂多条独享规则时，名单内任一用户可用；
        修改规则的目标用户会影响所有使用该规则的节点。如需让节点对其他用户隐藏，请使用节点管理中的「绑定」。
      </n-alert>
    </AppCard>

    <AppCard>
      <n-space justify="end" style="margin-bottom: 12px">
        <n-button type="info" :focusable="false" @click="loadList">刷新</n-button>
        <n-button type="primary" :focusable="false" @click="openCreate">新增规则</n-button>
      </n-space>
      <n-data-table
          :columns="tableColumns"
          :data="state.table.list"
          :bordered="false"
          :loading="state.table.loading"
          :scroll-x="state.table.minWidth"
      />
    </AppCard>

    <Modal
        :show="state.create.open"
        title="新增节点规则"
        width="460px"
        confirm-text="保存"
        cancel-text="取消"
        :confirm-loading="state.create.loading"
        @on-confirm="createFunc"
        @on-cancel="closeCreate"
        mask-close
    >
      <n-form ref="createRef" :rules="state.create.dataRules" :model="state.create.data">
        <n-form-item path="name" label="规则名称">
          <n-input v-model:value.trim="state.create.data.name" placeholder="如：张三独享"></n-input>
        </n-form-item>
        <n-form-item path="kind" label="规则类型">
          <n-select
              v-model:value="state.create.data.kind"
              :options="kindOptions"
          ></n-select>
        </n-form-item>
        <n-form-item path="userCode" label="独享用户">
          <n-select
              v-model:value="state.create.data.userCode"
              filterable
              placeholder="输入账号搜索用户"
              :options="state.users"
              :loading="state.usersLoading"
              label-field="account"
              value-field="code"
              remote
              clearable
              @search="searchUsers"
          />
        </n-form-item>
      </n-form>
    </Modal>

    <Modal
        :show="state.update.open"
        title="修改节点规则"
        width="460px"
        confirm-text="保存"
        cancel-text="取消"
        :confirm-loading="state.update.loading"
        @on-confirm="updateFunc"
        @on-cancel="closeUpdate"
        mask-close
    >
      <n-form ref="updateRef" :rules="state.update.dataRules" :model="state.update.data">
        <n-form-item path="name" label="规则名称">
          <n-input v-model:value.trim="state.update.data.name"></n-input>
        </n-form-item>
        <n-form-item path="kind" label="规则类型">
          <n-select
              v-model:value="state.update.data.kind"
              :options="kindOptions"
              disabled
          ></n-select>
        </n-form-item>
        <n-form-item path="userCode" label="独享用户">
          <n-select
              v-model:value="state.update.data.userCode"
              filterable
              placeholder="输入账号搜索用户"
              :options="state.users"
              :loading="state.usersLoading"
              label-field="account"
              value-field="code"
              remote
              clearable
              @search="searchUsers"
          />
        </n-form-item>
        <n-alert type="warning" :closable="false">
          修改独享用户后，所有使用该规则的节点立即按新名单校验。
        </n-alert>
      </n-form>
    </Modal>
  </div>
</template>

<style scoped lang="scss">

</style>