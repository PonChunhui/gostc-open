<script setup>
import {onBeforeMount, ref, watch} from "vue";
import {
  apiAdminGostClientCreate,
  apiAdminGostClientDelete,
  apiAdminGostClientPage
} from "../../../api/admin/gost_client.js";
import AppCard from "../../../layout/components/AppCard.vue";
import SearchCard from "../../../layout/components/SearchCard.vue";
import SearchItem from "../../../layout/components/SearchItem.vue";
import Modal from "../../../components/Modal.vue";
import {requiredRule} from "../../../utils/formDataRule.js";
import {apiAdminSystemUserList} from "../../../api/admin/system_user.js";
import {NButton, NPopconfirm, NSpace} from "naive-ui";
import Empty from "../../../components/Empty.vue";
import StatusBadge from "../../../components/StatusBadge.vue";
import InfoGrid from "../../../components/InfoGrid.vue";
import {copyToClipboard} from "../../../utils/copy.js";
import {flowFormat} from "../../../utils/flow.js";
import {apiNormalGostObsClientMonth} from "../../../api/normal/gost_obs.js";
import Obs from "../../../components/Obs.vue";
import moment from "moment";
import {localStore} from "../../../store/local.js";
import router from "../../../router/index.js";

const state = ref({
  table: {
    searchLoading: false,
    search: {
      page: 1,
      size: 12,
      account: '',
      name: '',
    },
    list: [],
    total: 0,
    minWidth: 1100,
  },
  create: {
    open: false,
    loading: false,
    data: {
      userCode: '',
      name: '',
    },
    dataRules: {
      userCode: requiredRule('用户不能为空'),
      name: requiredRule('名称不能为空'),
    },
    users: [],
    usersLoading: false,
  },
  look: {
    open: false,
    key: '',
  },
  obs: {
    open: false,
    code: '',
    loading: false,
    data: [],
    dataRange: 1,
  },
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
    let res = await apiAdminGostClientPage(state.value.table.search)
    state.value.table.list = res.data.list
    state.value.table.total = res.data.total
  } finally {
    state.value.table.searchLoading = false
  }
}

const openCreate = () => {
  state.value.create.data = {
    userCode: '',
    name: '',
  }
  state.value.create.open = true
}

const closeCreate = () => {
  state.value.create.open = false
}

const createRef = ref()
const createFunc = () => {
  createRef.value.validate(async valid => {
    if (!valid) {
      try {
        state.value.create.loading = true
        await apiAdminGostClientCreate(state.value.create.data)
        searchTable()
        closeCreate()
      } finally {
        state.value.create.loading = false
      }
    }
  })
}

const deleteFunc = async (row) => {
  try {
    await apiAdminGostClientDelete({code: row.code})
    searchTable()
  } finally {
  }
}

const searchUsers = async (account) => {
  if (!account) {
    return
  }
  try {
    state.value.create.usersLoading = true
    let res = await apiAdminSystemUserList({account: account})
    state.value.create.users = res.data || []
  } finally {
    state.value.create.usersLoading = false
  }
}


const openLookFunc = (key) => {
  state.value.look.open = true
  state.value.look.key = key
}

const copyFunc = async () => {
  try {
    await copyToClipboard(state.value.look.key)
    $message.create('已复制到剪切板', {
      type: "success",
      closable: true,
      duration: 1500,
    })
    state.value.look.open = false
  } catch (err) {
    $message.create('复制失败' + err, {
      type: "error",
      closable: true,
      duration: 1500,
    })
  }
}


const osText = (os) => {
  if (!os) return '未知'
  const map = {windows: 'Windows', linux: 'Linux', darwin: 'macOS', android: 'Android'}
  return map[os] || os
}

const openObsModal = (row) => {
  state.value.obs.code = row.code
  obsFunc()
  state.value.obs.open = true
}

const closeObsModal = () => {
  state.value.obs.open = false
}

const obsFunc = async () => {
  try {
    state.value.obs.loading = false
    state.value.obsLoading = true
    let data = {
      start: moment().add(-29, 'days').format('yyyy-MM-DD'),
      end: moment().format('yyyy-MM-DD'),
      code: state.value.obs.code,
    }
    if (state.value.obs.dataRange === 1) {
      data = {
        start: moment().add(-6, 'days').format('yyyy-MM-DD'),
        end: moment().format('yyyy-MM-DD'),
        code: state.value.obs.code,
      }
    }
    let res = await apiNormalGostObsClientMonth(data)
    state.value.obs.data = res.data || []
  } finally {
    state.value.obs.loading = false
  }
}

watch(() => ({type: state.value.obs.dataRange}), () => {
  obsFunc()
})

onBeforeMount(() => {
  pageFunc()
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
          type="input"
          :label-width="70"
          clearable
          label="账号"
          @onChange="value => state.table.search.account=value"
      ></SearchItem>
      <SearchItem type="custom">
        <n-space>
          <n-button type="primary" :focusable="false" @click="searchTable">搜索</n-button>
          <n-button :focusable="false" @click="refreshTable">刷新</n-button>
          <n-button type="primary" :focusable="false" @click="openCreate">新增</n-button>
        </n-space>
      </SearchItem>
    </SearchCard>

    <AppCard :show-border="false" :loading="state.table.searchLoading">
      <Empty v-if="state.table.list.length===0" border description="暂无客户端"></Empty>
      <n-grid v-else x-gap="12" y-gap="12" cols="1 520:2 900:3 1400:4">
        <n-grid-item v-for="row in state.table.list">
          <n-el class="client-item" tag="div" :style="{
                border: '1px solid var(--border-color)', background: 'var(--card-color)',
                borderRadius:'var(--border-radius)',
                padding: '12px'}">
            <div class="client-head">
              <span class="client-name">{{ row.name }}</span>
              <StatusBadge :online="row.online === 1"/>
            </div>
            <InfoGrid :items="[
              {label: '所属用户', value: row.userAccount},
              {label: '版本', value: row.version || '未知'},
              {label: '系统', value: osText(row.os)},
              {label: '上线时间', value: row.lastTime || '未知'},
            ]"/>
            <div class="client-flow">
              <span class="flow-label">流量 IN|OUT</span>
              <span class="flow-value">{{ flowFormat(row.inputBytes) }} | {{ flowFormat(row.outputBytes) }}</span>
            </div>
            <div class="client-actions">
              <n-button size="tiny" :focusable="false" quaternary type="info"
                        @click="router.push({name:'AdminGostClientLogger',query:{clientCode:row.code}})">
                日志
              </n-button>
              <n-button size="tiny" :focusable="false" quaternary type="info" @click="openObsModal(row)">
                流量
              </n-button>
              <n-button size="tiny" :focusable="false" quaternary type="info" @click="openLookFunc(row.key)">
                连接密钥
              </n-button>
              <n-popconfirm
                  @positive-click="deleteFunc(row)"
                  :positive-button-props="{loading:row.deleteLoading}"
              >
                <template #trigger>
                  <n-button
                      size="tiny"
                      :focusable="false"
                      type="error"
                      quaternary
                  >删除
                  </n-button>
                </template>
                确认删除吗？
              </n-popconfirm>
            </div>
          </n-el>
        </n-grid-item>
      </n-grid>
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

    <Modal title="客户端密钥" :show="state.look.open"
           @on-confirm="copyFunc"
           confirm-text="复制"
           cancel-text="关闭"
           @on-cancel="state.look.open = false"
           :auto-focus="false"
    >
      <n-p>{{ state.look.key }}</n-p>
    </Modal>

    <Modal
        :show="state.create.open"
        title="新增客户端"
        width="400px"
        confirm-text="保存"
        cancel-text="取消"
        :confirm-loading="state.create.loading"
        @on-confirm="createFunc"
        @on-cancel="closeCreate"
        mask-close
    >
      <n-form ref="createRef" :rules="state.create.dataRules" :model="state.create.data">
        <n-form-item path="userCode" label="用户">
          <n-select
              v-model:value="state.create.data.userCode"
              filterable
              placeholder="搜索用户"
              :options="state.create.users"
              :loading="state.create.usersLoading"
              label-field="account"
              value-field="code"
              remote
              @search="searchUsers"
          />
        </n-form-item>
        <n-form-item path="name" label="名称">
          <n-input v-model:value.trim="state.create.data.name"></n-input>
        </n-form-item>
      </n-form>
    </Modal>

    <Modal
        title="流量情况"
        :show="state.obs.open"
        confirm-text=""
        cancel-text="关闭"
        @on-cancel="closeObsModal"
        mask-close
    >
      <n-space justify="space-between">
        <n-h4 style="font-weight: bold">最近{{ state.obs.dataRange === 1 ? '7' : '30' }}天流量使用趋势</n-h4>
        <n-radio-group size="small" v-model:value="state.obs.dataRange">
          <n-radio-button :value="1">最近7天</n-radio-button>
          <n-radio-button :value="2">最近30天</n-radio-button>
        </n-radio-group>
      </n-space>
      <Obs :data="state.obs.data" style="width:100%" :loading="state.obs.loading" :dark="localStore().darkTheme"></Obs>
    </Modal>
  </div>
</template>

<style scoped lang="scss">
.client-head {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 10px;

  .client-name {
    font-weight: 700;
    font-size: 15px;
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
}

.client-flow {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-top: 8px;
  padding: 6px 10px;
  border-radius: var(--border-radius);
  background: var(--action-color);
  font-size: 12px;

  .flow-label {
    color: var(--text-color-3, #999);
  }

  .flow-value {
    font-weight: 600;
    font-size: 13px;
  }
}

.client-actions {
  display: flex;
  justify-content: flex-end;
  align-items: center;
  gap: 4px;
  margin-top: 8px;
}
</style>