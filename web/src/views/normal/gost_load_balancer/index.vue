<script setup>
import {onBeforeMount, ref} from "vue";
import router from "../../../router/index.js";
import {
  apiNormalGostLoadBalancerCreate,
  apiNormalGostLoadBalancerPage,
  apiNormalGostLoadBalancerDetail,
  apiNormalGostLoadBalancerUpdate,
  apiNormalGostLoadBalancerDelete
} from "../../../api/normal/gost_load_balancer.js";
import {apiNormalGostNodeList} from "../../../api/normal/gost_node.js";
import AppCard from "../../../layout/components/AppCard.vue";
import SearchCard from "../../../layout/components/SearchCard.vue";
import SearchItem from "../../../layout/components/SearchItem.vue";
import Modal from "../../../components/Modal.vue";
import Empty from "../../../components/Empty.vue";
import {requiredRule} from "../../../utils/formDataRule.js";
import {NButton, NPopconfirm, NSpace} from "naive-ui";

const typeOptions = [
  {label: 'TCP（端口转发）', value: 'tcp'},
  {label: 'HTTP（域名解析）', value: 'http'},
  {label: 'HTTPS（域名解析）', value: 'https'},
]
const typeText = (t) => ({tcp: 'TCP', http: 'HTTP', https: 'HTTPS'}[t] || t)

const state = ref({
  table: {
    searchLoading: false,
    search: {page: 1, size: 12, name: '', type: null},
    list: [],
    total: 0,
  },
  nodes: [],
  create: {
    open: false,
    loading: false,
    data: {name: '', nodeCode: null, type: 'tcp', port: '', domain: '', locations: '', remark: ''},
    dataRules: {
      name: requiredRule('请输入组名称'),
      nodeCode: requiredRule('请选择节点'),
    },
  },
  update: {
    open: false,
    loading: false,
    data: {code: '', name: '', remark: ''},
    dataRules: {name: requiredRule('请输入组名称')},
  },
  detail: {
    open: false,
    loading: false,
    data: null,
  },
})

const nodeOptions = () => state.value.nodes.map(n => ({label: n.name, value: n.code}))

const loadNodes = async () => {
  let res = await apiNormalGostNodeList({})
  state.value.nodes = res.data || []
}

const pageFunc = async () => {
  try {
    state.value.table.searchLoading = true
    let res = await apiNormalGostLoadBalancerPage(state.value.table.search)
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

const openCreate = () => {
  state.value.create.data = {name: '', nodeCode: null, type: 'tcp', port: '', domain: '', locations: '', remark: ''}
  state.value.create.open = true
}
const closeCreate = () => state.value.create.open = false
const createRef = ref()
const createFunc = () => {
  createRef.value.validate(async valid => {
    if (!valid) {
      try {
        state.value.create.loading = true
        const d = state.value.create.data
        const payload = {
          name: d.name, nodeCode: d.nodeCode, type: d.type, port: d.port,
          domain: d.domain, remark: d.remark,
          locations: d.locations ? d.locations.split('\n').map(s => s.trim()).filter(s => s) : [],
        }
        await apiNormalGostLoadBalancerCreate(payload)
        window.$message.success('创建成功')
        searchTable()
        closeCreate()
      } finally {
        state.value.create.loading = false
      }
    }
  })
}

const openUpdate = (row) => {
  state.value.update.data = {code: row.code, name: row.name, remark: row.remark}
  state.value.update.open = true
}
const closeUpdate = () => state.value.update.open = false
const updateRef = ref()
const updateFunc = () => {
  updateRef.value.validate(async valid => {
    if (!valid) {
      try {
        state.value.update.loading = true
        await apiNormalGostLoadBalancerUpdate(state.value.update.data)
        window.$message.success('保存成功')
        searchTable()
        closeUpdate()
      } finally {
        state.value.update.loading = false
      }
    }
  })
}

const deleteFunc = async (row) => {
  await apiNormalGostLoadBalancerDelete({code: row.code})
  window.$message.success('删除成功')
  searchTable()
}

const openDetail = async (row) => {
  state.value.detail.open = true
  state.value.detail.loading = true
  try {
    let res = await apiNormalGostLoadBalancerDetail({code: row.code})
    state.value.detail.data = res.data
  } finally {
    state.value.detail.loading = false
  }
}
const closeDetail = () => state.value.detail.open = false

const addMember = (row) => {
  if (row.type !== 'tcp') {
    window.$message.warning('HTTP/HTTPS 组的成员接入即将支持，当前请使用 TCP（端口转发）组')
    return
  }
  router.push({path: '/normal/gost/client/forward/create', query: {groupCode: row.code, nodeCode: row.nodeCode}})
}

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

const memberColumns = [
  {title: '名称', key: 'name'},
  {title: '类型', key: 'kind', render: (row) => row.kind === 'forward' ? '端口转发' : '域名解析'},
  {title: '内网目标', key: 'target', render: (row) => `${row.targetIp}:${row.targetPort}`},
  {title: '客户端', key: 'clientName'},
  {
    title: '客户端状态', key: 'clientOnline',
    render: (row) => row.clientOnline === 1 ? '在线' : '离线'
  },
  {
    title: '健康', key: 'healthStatus',
    render: (row) => row.enable !== 1 ? '已停用' : ({0: '未知', 1: '健康', 2: '异常'}[row.healthStatus] || '未知')
  },
]

onBeforeMount(() => {
  loadNodes()
  pageFunc()
})
</script>

<template>
  <div>
    <AppCard :show-border="false">
      <n-alert type="info" :show-icon="false">
        负载均衡组：把同一个公网入口的流量分摊到多台内网后端（同一节点内），实现互备与分担。
        组名与加入密钥由平台自动生成与管理，无需手动填写。TCP 组共享一个公网端口，组内每条端口转发隧道复用该端口。
      </n-alert>
    </AppCard>

    <SearchCard :show-border="false" space>
      <SearchItem type="input" :label-width="70" clearable label="名称"
                  @onChange="value => state.table.search.name=value"></SearchItem>
      <SearchItem type="custom">
        <n-space>
          <n-button type="info" :focusable="false" @click="searchTable">搜索</n-button>
          <n-button type="info" :focusable="false" @click="refreshTable">刷新</n-button>
          <n-button type="info" :focusable="false" @click="openCreate">新建组</n-button>
        </n-space>
      </SearchItem>
    </SearchCard>

    <AppCard :show-border="false" :loading="state.table.searchLoading">
      <Empty v-if="state.table.list.length===0" border description="暂无负载均衡组"></Empty>
      <n-grid v-else x-gap="12" y-gap="12" cols="1 520:2 900:3 1400:4">
        <n-grid-item v-for="row in state.table.list" :key="row.code">
          <n-el tag="div" :style="{border:'1px solid var(--border-color)',background:'var(--card-color)',borderRadius:'var(--border-radius)',padding:'12px'}">
            <n-h4 style="margin-bottom: 8px !important;">
              <n-space justify="space-between">
                <span style="font-weight: bold">{{ row.name }}</span>
                <n-tag size="small" :type="row.enable===1?'success':'warning'" bordered>
                  {{ row.enable === 1 ? '启用' : '停用' }}
                </n-tag>
              </n-space>
            </n-h4>
            <div>
              <span>类型：{{ typeText(row.type) }}</span><br>
              <span>节点：{{ row.nodeName }}</span><br>
              <span v-if="row.type==='tcp'">共享端口：{{ row.port }}</span>
              <span v-else>域名：{{ row.domain }}</span><br>
              <span>成员数：{{ row.memberCount }}</span><br>
              <span>创建时间：{{ row.createdAt }}</span><br>
              <span>备注：{{ row.remark || '暂无' }}</span><br>
            </div>
            <n-space justify="end" style="width: 100%">
              <n-button size="tiny" :focusable="false" quaternary type="primary" @click="addMember(row)">添加成员</n-button>
              <n-button size="tiny" :focusable="false" quaternary type="info" @click="openDetail(row)">详情</n-button>
              <n-button size="tiny" :focusable="false" quaternary type="success" @click="openUpdate(row)">编辑</n-button>
              <n-popconfirm @positive-click="deleteFunc(row)">
                <template #trigger>
                  <n-button size="tiny" :focusable="false" type="error" quaternary>删除</n-button>
                </template>
                删除前请先移除组内全部成员，确认删除吗？
              </n-popconfirm>
            </n-space>
          </n-el>
        </n-grid-item>
      </n-grid>
    </AppCard>

    <AppCard :show-border="false">
      <n-pagination :page-size="state.table.search.size" :page="state.table.search.page"
                    :item-count="state.table.total" :simple="true"
                    :on-update-page="(val) => {state.table.search.page = val;refreshTable()}"/>
    </AppCard>

    <Modal :show="state.create.open" title="新建负载均衡组" width="600px" confirm-text="创建" cancel-text="取消"
           :confirm-loading="state.create.loading" @on-confirm="createFunc" @on-cancel="closeCreate">
      <n-form ref="createRef" :rules="state.create.dataRules" :model="state.create.data">
        <n-form-item path="name" label="组名称">
          <n-input v-model:value.trim="state.create.data.name" placeholder="例如：web-backend"></n-input>
        </n-form-item>
        <n-form-item path="nodeCode" label="节点">
          <n-select v-model:value="state.create.data.nodeCode" :options="nodeOptions()"
                    label-field="label" value-field="value" placeholder="选择节点"></n-select>
        </n-form-item>
        <n-form-item path="type" label="类型">
          <n-select v-model:value="state.create.data.type" :options="typeOptions"
                    label-field="label" value-field="value"></n-select>
        </n-form-item>
        <n-form-item v-if="state.create.data.type==='tcp'" path="port" label="共享端口（留空自动分配）">
          <n-input v-model:value.trim="state.create.data.port" placeholder="留空自动分配，或填写节点开放端口"></n-input>
        </n-form-item>
        <template v-if="state.create.data.type!=='tcp'">
          <n-form-item path="domain" label="域名">
            <n-input v-model:value.trim="state.create.data.domain" placeholder="lb.example.com"></n-input>
          </n-form-item>
          <n-form-item path="locations" label="路径（一行一个，留空为 /）">
            <n-input type="textarea" v-model:value="state.create.data.locations" placeholder="/"></n-input>
          </n-form-item>
        </template>
        <n-form-item path="remark" label="备注">
          <n-input type="textarea" v-model:value.trim="state.create.data.remark"></n-input>
        </n-form-item>
        <n-alert type="warning" :show-icon="false">
          HTTP/HTTPS 组用于域名解析（host）隧道；当前版本端口转发（TCP）组可直接在创建端口转发时加入。
        </n-alert>
      </n-form>
    </Modal>

    <Modal :show="state.update.open" title="编辑组" width="500px" confirm-text="保存" cancel-text="取消"
           :confirm-loading="state.update.loading" @on-confirm="updateFunc" @on-cancel="closeUpdate" mask-close>
      <n-form ref="updateRef" :rules="state.update.dataRules" :model="state.update.data">
        <n-form-item path="name" label="组名称">
          <n-input v-model:value.trim="state.update.data.name"></n-input>
        </n-form-item>
        <n-form-item path="remark" label="备注">
          <n-input type="textarea" v-model:value.trim="state.update.data.remark"></n-input>
        </n-form-item>
      </n-form>
    </Modal>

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
            <div>密钥由平台管理，用于防止他人冒名加入本组；一般无需手动使用。</div>
          </n-alert>
          <n-space justify="end" style="width: 100%">
            <n-button size="small" type="primary" :focusable="false" @click="addMember(state.detail.data)">添加成员</n-button>
          </n-space>
          <n-data-table :columns="memberColumns" :data="state.detail.data.members || []"
                        :loading="state.detail.loading" size="small" :bordered="false"/>
          <Empty v-if="(state.detail.data.members||[]).length===0" description="暂无成员，点击右上「添加成员」创建一条端口转发隧道加入本组"></Empty>
        </n-space>
      </div>
    </Modal>
  </div>
</template>

<style scoped lang="scss">
</style>
