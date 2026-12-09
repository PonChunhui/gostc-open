<script setup>
import {onBeforeMount, ref, h} from "vue";
import {
  apiAdminGostLoadBalancerPage,
  apiAdminGostLoadBalancerDetail,
  apiAdminGostLoadBalancerUpdate,
  apiAdminGostLoadBalancerDelete
} from "../../../api/admin/gost_load_balancer.js";
import AppCard from "../../../layout/components/AppCard.vue";
import SearchCard from "../../../layout/components/SearchCard.vue";
import SearchItem from "../../../layout/components/SearchItem.vue";
import Modal from "../../../components/Modal.vue";
import {NButton, NPopconfirm, NSpace, NTag} from "naive-ui";

const typeText = (t) => ({tcp: 'TCP', http: 'HTTP', https: 'HTTPS'}[t] || t)

const state = ref({
  table: {
    searchLoading: false,
    search: {page: 1, size: 12, name: '', type: null, nodeCode: '', userCode: ''},
    list: [],
    total: 0,
  },
  detail: {open: false, loading: false, data: null},
})

const pageFunc = async () => {
  try {
    state.value.table.searchLoading = true
    let res = await apiAdminGostLoadBalancerPage(state.value.table.search)
    state.value.table.list = res.data.list
    state.value.table.total = res.data.total
  } finally {
    state.value.table.searchLoading = false
  }
}
const searchTable = () => {
  state.value.table.search.page = 1
  pageFunc()
}
const refreshTable = () => pageFunc()

const toggleEnable = async (row) => {
  await apiAdminGostLoadBalancerUpdate({code: row.code, name: row.name, remark: row.remark, enable: row.enable === 1 ? 2 : 1})
  window.$message.success(row.enable === 1 ? '已停用' : '已启用')
  pageFunc()
}
const deleteFunc = async (row) => {
  await apiAdminGostLoadBalancerDelete({code: row.code})
  window.$message.success('删除成功')
  pageFunc()
}
const openDetail = async (row) => {
  state.value.detail.open = true
  state.value.detail.loading = true
  try {
    let res = await apiAdminGostLoadBalancerDetail({code: row.code})
    state.value.detail.data = res.data
  } finally {
    state.value.detail.loading = false
  }
}
const closeDetail = () => state.value.detail.open = false

const copyText = async (text) => {
  try {
    await navigator.clipboard.writeText(text)
    window.$message.success('已复制')
  } catch (e) {
    const ta = document.createElement('textarea')
    ta.value = text
    document.body.appendChild(ta)
    ta.select()
    document.execCommand('copy')
    document.body.removeChild(ta)
    window.$message.success('已复制')
  }
}

const columns = [
  {title: '组名称', key: 'name'},
  {title: '类型', key: 'type', render: (row) => typeText(row.type)},
  {title: '节点', key: 'nodeName'},
  {title: '入口', key: 'entry', render: (row) => row.type === 'tcp' ? `端口 ${row.port}` : row.domain},
  {title: '成员', key: 'memberCount'},
  {title: '所属用户', key: 'userAccount'},
  {
    title: '状态', key: 'enable',
    render: (row) => h(NTag, {size: 'small', type: row.enable === 1 ? 'success' : 'warning', bordered: true},
        {default: () => row.enable === 1 ? '启用' : '停用'})
  },
  {title: '创建时间', key: 'createdAt'},
  {
    title: '操作', key: 'actions',
    render: (row) => h(NSpace, {justify: 'end'}, {
      default: () => [
        h(NButton, {size: 'tiny', quaternary: true, type: 'info', focusable: false, onClick: () => openDetail(row)}, {default: () => '详情'}),
        h(NButton, {size: 'tiny', quaternary: true, type: 'warning', focusable: false, onClick: () => toggleEnable(row)}, {default: () => row.enable === 1 ? '停用' : '启用'}),
        h(NPopconfirm, {onPositiveClick: () => deleteFunc(row)}, {
          trigger: () => h(NButton, {size: 'tiny', quaternary: true, type: 'error', focusable: false}, {default: () => '删除'}),
          default: () => '删除前请先移除组内全部成员，确认删除吗？'
        }),
      ]
    })
  },
]

const memberColumns = [
  {title: '名称', key: 'name'},
  {title: '类型', key: 'kind', render: (row) => row.kind === 'forward' ? '端口转发' : '域名解析'},
  {title: '内网目标', key: 'target', render: (row) => `${row.targetIp}:${row.targetPort}`},
  {title: '客户端', key: 'clientName'},
  {title: '客户端状态', key: 'clientOnline', render: (row) => row.clientOnline === 1 ? '在线' : '离线'},
  {title: '健康', key: 'healthStatus', render: (row) => ({0: '未知', 1: '健康', 2: '异常'}[row.healthStatus] || '未知')},
]

onBeforeMount(() => pageFunc())
</script>

<template>
  <div>
    <SearchCard :show-border="false" space>
      <SearchItem type="input" :label-width="70" clearable label="名称"
                  @onChange="value => state.table.search.name=value"></SearchItem>
      <SearchItem type="input" :label-width="90" clearable label="节点Code"
                  @onChange="value => state.table.search.nodeCode=value"></SearchItem>
      <SearchItem type="input" :label-width="90" clearable label="用户Code"
                  @onChange="value => state.table.search.userCode=value"></SearchItem>
      <SearchItem type="custom">
        <n-space>
          <n-button type="primary" :focusable="false" @click="searchTable">搜索</n-button>
          <n-button :focusable="false" @click="refreshTable">刷新</n-button>
        </n-space>
      </SearchItem>
    </SearchCard>

    <AppCard :show-border="false" :loading="state.table.searchLoading">
      <n-data-table :columns="columns" :data="state.table.list" size="small" :bordered="false"
                    :scroll-x="1100"/>
    </AppCard>

    <AppCard :show-border="false">
      <div style="display: flex; justify-content: flex-end">
      <n-pagination :page-size="state.table.search.size" :page="state.table.search.page"
                    :item-count="state.table.total"
                    :on-update-page="(val) => {state.table.search.page = val;refreshTable()}":show-size-picker="true" :page-sizes="[10, 20, 50, 100]">
        <template #prefix>共 {{ state.table.total }} 条</template>
      </n-pagination>
    </div>
    </AppCard>

    <Modal :show="state.detail.open" title="组详情" width="760px" confirm-text="" cancel-text="关闭"
           @on-cancel="closeDetail" mask-close>
      <div v-if="state.detail.data">
        <n-space vertical>
          <n-alert type="info" :show-icon="false">
            <div>组名（frp group）：{{ state.detail.data.code }}</div>
            <div>
              加入密钥（group key）：{{ state.detail.data.groupKey }}
              <n-button size="tiny" quaternary type="info" @click="copyText(state.detail.data.groupKey)">复制</n-button>
            </div>
            <div>所属用户：{{ state.detail.data.userAccount }}（{{ state.detail.data.userCode }}）</div>
          </n-alert>
          <n-data-table :columns="memberColumns" :data="state.detail.data.members || []"
                        :loading="state.detail.loading" size="small" :bordered="false"/>
        </n-space>
      </div>
    </Modal>
  </div>
</template>

<style scoped lang="scss">
</style>
