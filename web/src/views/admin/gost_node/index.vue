<script setup>
import {onBeforeMount, ref, watch} from "vue";
import {
  apiAdminGostNodeCleanPort,
  apiAdminGostNodeCreate,
  apiAdminGostNodeDelete,
  apiAdminGostNodePage,
  apiAdminGostNodeUpdate
} from "../../../api/admin/gost_node.js";
import AppCard from "../../../layout/components/AppCard.vue";
import SearchCard from "../../../layout/components/SearchCard.vue";
import SearchItem from "../../../layout/components/SearchItem.vue";
import Modal from "../../../components/Modal.vue";
import {requiredRule} from "../../../utils/formDataRule.js";
import {protocols, wireProtocols} from "./protocols.js"
import {apiAdminGostNodeRuleList} from "../../../api/admin/gost_node_rule.js";
import {apiAdminSystemUserList} from "../../../api/admin/system_user.js";
import {apiNormalGostNodeBindUpdate} from "../../../api/admin/gost_node_bind.js";
import {flowFormat} from "../../../utils/flow.js";
import {nodeFull, nodeTunnelText, nodeLoadText} from "../../../utils/nodeLoad.js";
import {NButton, NPopconfirm, NSpace} from "naive-ui";
import Empty from "../../../components/Empty.vue";
import StatusBadge from "../../../components/StatusBadge.vue";
import InfoGrid from "../../../components/InfoGrid.vue";
import moment from "moment/moment.js";
import {apiNormalGostObsNodeMonth} from "../../../api/normal/gost_obs.js";
import Obs from "../../../components/Obs.vue";
import {localStore} from "../../../store/local.js";

const state = ref({
  table: {
    searchLoading: false,
    search: {
      page: 1,
      size: 12,
      name: '',
      bind: 2,
    },
    list: [],
    total: 0,
    minWidth: 2600,
  },
  create: {
    open: false,
    loading: false,
    data: {
      name: '',
      remark: '',
      web: 1,
      tunnel: 1,
      forward: 1,
      proxy: 2,
      p2p: 1,
      domain: '',
      denyDomainPrefix: '',
      address: '',
      replaceAddress: '',
      protocol: protocols[0].value,
      wireProtocol: 'v1',
      allowDomainMatcher: 0,
      urlTpl: '',
      httpPort: '',
      forwardPorts: '',
      p2pDisableForward: 0,
      rules: [],
      tags: [],
      indexValue: 1000,
      limitResetIndex: 0,
      limitTotal: 1,
      limitKind: 0,
      maxPoolCount: 10,
      tunnelLimit: 0,
      metricsPort: 0,
      metricsUser: '',
      metricsPassword: '',
      sshGateway: 0,
      sshPort: 0,
      allowMultiplexer: 1,
      allowPortRange: 1,
    },
    dataRules: {
      name: requiredRule('请输入名称'),
      address: requiredRule('请输入服务器地址'),
    },
  },
  update: {
    open: false,
    loading: false,
    data: {
      code: '',
      name: '',
      remark: '',
      web: 2,
      tunnel: 2,
      forward: 2,
      proxy: 2,
      p2p: 1,
      domain: '',
      denyDomainPrefix: '',
      address: '',
      replaceAddress: '',
      protocol: protocols[0].value,
      wireProtocol: 'v1',
      allowDomainMatcher: 0,
      urlTpl: '',
      httpPort: '',
      forwardPorts: '',
      p2pDisableForward: 0,
      rules: [],
      tags: [],
      indexValue: 1000,
      limitResetIndex: 0,
      limitTotal: 1,
      limitKind: 0,
      maxPoolCount: 10,
      tunnelLimit: 0,
      metricsPort: 0,
      metricsUser: '',
      metricsPassword: '',
      sshGateway: 0,
      sshPort: 0,
      allowMultiplexer: 1,
      allowPortRange: 1,
    },
    dataRules: {
      name: requiredRule('请输入名称'),
      address: requiredRule('请输入服务器地址'),
    },
  },
  rules: [],
  bind: {
    loading: false,
    open: false,
    users: [],
    usersLoading: false,
    data: {
      nodeCode: '',
      userCode: '',
    },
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
    let res = await apiAdminGostNodePage(state.value.table.search)
    state.value.table.list = res.data.list
    state.value.table.total = res.data.total
  } finally {
    state.value.table.searchLoading = false
  }
}

const openCreate = () => {
  state.value.create.data = {
    name: '',
    remark: '',
    web: 1,
    tunnel: 1,
    forward: 1,
    proxy: 2,
    p2p: 1,
    domain: '',
    denyDomainPrefix: '',
    address: '',
    replaceAddress: '',
    protocol: protocols[0].value,
    wireProtocol: 'v1',
    allowDomainMatcher: 0,
    urlTpl: '',
    httpPort: '',
    forwardPorts: '',
    p2pDisableForward: 0,
    rules: [],
    tags: [],
    indexValue: 1000,
    limitResetIndex: 0,
    limitTotal: 1,
    limitKind: 0,
    maxPoolCount: 10,
    tunnelLimit: 0,
    metricsPort: 0,
    metricsUser: '',
    metricsPassword: '',
    sshGateway: 0,
    sshPort: 0,
    allowMultiplexer: 1,
    allowPortRange: 1,
  }
  state.value.create.open = true
}

const closeCreate = () => {
  state.value.create.open = false
}

const openUpdate = (row) => {
  const data = JSON.parse(JSON.stringify(row))
  if (Array.isArray(data.tags) && data.tags.length === 1 && data.tags[0] === '暂无标签') {
    data.tags = []
  }
  data.wireProtocol = data.wireProtocol || 'v1'
  data.metricsPort = data.metricsPort || 0
  data.metricsUser = data.metricsUser || ''
  data.metricsPassword = data.metricsPassword || ''
  data.sshGateway = data.sshGateway || 0
  data.sshPort = data.sshPort || 0
  data.allowMultiplexer = data.allowMultiplexer ?? 1
  data.allowPortRange = data.allowPortRange ?? 1
  state.value.update.data = data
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
        await apiAdminGostNodeCreate(state.value.create.data)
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
        await apiAdminGostNodeUpdate(state.value.update.data)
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
    await apiAdminGostNodeDelete({code: row.code})
    searchTable()
  } finally {
  }
}

const openBind = (row) => {
  state.value.bind.data.nodeCode = row.code
  state.value.bind.data.userCode = null
  state.value.bind.open = true
}

const closeBind = () => {
  state.value.bind.open = false
}

const bindRef = ref()
const bindFunc = () => {
  bindRef.value.validate(async valid => {
    if (!valid) {
      try {
        state.value.bind.loading = true
        await apiNormalGostNodeBindUpdate(state.value.bind.data)
        refreshTable()
        closeBind()
      } finally {
        state.value.bind.loading = false
      }
    }
  })
}

const getRules = async () => {
  try {
    let res = await apiAdminGostNodeRuleList()
    state.value.rules = res.data || []
  } finally {

  }
}

const searchUsers = async (account) => {
  if (!account) {
    return
  }
  try {
    state.value.bind.usersLoading = true
    let res = await apiAdminSystemUserList({account: account})
    state.value.bind.users = res.data || []
  } finally {
    state.value.bind.usersLoading = false
  }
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
    let res = await apiNormalGostObsNodeMonth(data)
    state.value.obs.data = res.data || []
  } finally {
    state.value.obs.loading = false
  }
}

watch(() => ({type: state.value.obs.dataRange}), () => {
  obsFunc()
})

const nodeCleanPortFunc = async (row) => {
  try {
    await apiAdminGostNodeCleanPort({code: row.code})
    $message.create('清除成功', {
      duration: 1500,
      closable: true,
      type: "success"
    })
  } finally {

  }
}

const nodeObsLimitFunc = (row) => {
  if (row.limitResetIndex === 0 || row.limitUseTotal === -1) {
    return '未配置'
  }
  return flowFormat(row.limitUseTotal) + " | " + row.limitTotal + 'GB'
}

// 详细配置键值表（折叠区内展示）
const nodeInfoItems = (row) => [
  {label: '归属用户', value: row.userAccount || '系统'},
  {label: '版本', value: row.version || '未知'},
  {label: '地址', value: row.address, span: 2},
  {label: '协议', value: row.protocol},
  {label: 'Wire协议', value: row.wireProtocol || 'v1'},
  {label: '监控端点', value: row.metricsPort > 0 ? row.metricsPort : '关闭'},
  {label: 'SSH网关', value: row.sshGateway === 1 && row.sshPort > 0 ? row.sshPort : '关闭'},
  {label: '流量循环', value: nodeObsLimitFunc(row)},
  {label: '代理隧道', value: row.proxy === 1 ? '启用' : '禁用'},
  {label: '实时负载', value: nodeLoadText(row), span: 2},
  {label: '标签', value: row.tags?.join('、') || '暂无', span: 2},
  {label: '规则', value: row.ruleNames?.join('、') || '暂无', span: 2},
  {label: '介绍', value: row.remark || '暂无', span: 2},
]

// 密钥脱敏：默认掩码，可切换明文/复制
const toggleKey = (row) => {
  row.keyVisible = !row.keyVisible
}
const copyKey = async (row) => {
  try {
    await navigator.clipboard.writeText(row.key)
    $message.create('密钥已复制', {type: 'success', duration: 1500})
  } catch (e) {
    $message.create('复制失败，请显示密钥后手动复制', {type: 'warning', duration: 2000})
  }
}

// 低频操作收进「更多」菜单
const nodeMoreOptions = [
  {label: '流量', key: 'obs'},
  {label: '绑定', key: 'bind'},
  {label: '清除端口占用缓存', key: 'clean'},
  {type: 'divider', key: 'd1'},
  {label: '删除', key: 'delete'},
]
const onNodeMoreSelect = (key, row) => {
  if (key === 'obs') {
    openObsModal(row)
  } else if (key === 'bind') {
    openBind(row)
  } else if (key === 'clean') {
    nodeCleanPortFunc(row)
  } else if (key === 'delete') {
    $dialog.warning({
      title: '删除节点',
      content: '此操作会删除使用该节点的所有隧道，确认删除吗？',
      positiveText: '删除',
      negativeText: '取消',
      onPositiveClick: () => deleteFunc(row),
    })
  }
}

onBeforeMount(() => {
  pageFunc()
  getRules()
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
          :label-width="120"
          label="节点类型"
          :default="state.table.search.bind"
          :options="[
              {value:'全部',key:0},
              {value:'用户节点',key:1},
              {value:'系统节点',key:2}
          ]"
          @onChange="value => state.table.search.bind=value"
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
      <Empty v-if="state.table.list.length===0" border description="暂无节点"></Empty>
      <n-grid v-else x-gap="12" y-gap="12" cols="1 520:2 900:3 1400:4">
        <n-grid-item v-for="row in state.table.list">
          <n-el class="client-item" tag="div" :style="{
                border: '1px solid var(--border-color)', background: 'var(--card-color)',
                borderRadius:'var(--border-radius)',
                padding: '12px'}">
            <div class="node-head">
              <span class="node-name">{{ row.name }}</span>
              <n-tag size="small" :bordered="false" :type="row.userAccount ? 'default' : 'info'">
                {{ row.userAccount ? '用户节点' : '系统节点' }}
              </n-tag>
              <StatusBadge :online="row.online === 1"/>
            </div>
            <div class="node-metrics">
              <div class="metric">
                <div class="m-value">{{ flowFormat(row.inputBytes) }} | {{ flowFormat(row.outputBytes) }}</div>
                <div class="m-label">30天流量 IN|OUT</div>
              </div>
              <div class="metric">
                <div class="m-value">
                  {{ nodeTunnelText(row) }}
                  <n-tag v-if="nodeFull(row)" size="small" type="warning" :bordered="false">满载</n-tag>
                </div>
                <div class="m-label">隧道用量</div>
              </div>
              <div class="metric">
                <div class="m-value">{{ row.online === 1 ? (row.load?.connectionCount || 0) : '—' }}</div>
                <div class="m-label">实时连接</div>
              </div>
            </div>
            <div class="node-key">
              <span class="key-label">密钥</span>
              <span class="key-value">{{ row.keyVisible ? row.key : '••••••••' }}</span>
              <n-button text size="tiny" type="info" :focusable="false" @click="toggleKey(row)">
                {{ row.keyVisible ? '隐藏' : '显示' }}
              </n-button>
              <n-button text size="tiny" type="info" :focusable="false" @click="copyKey(row)">复制</n-button>
            </div>
            <n-collapse :bordered="false" class="node-detail">
              <n-collapse-item title="详细配置" name="detail">
                <InfoGrid :items="nodeInfoItems(row)"/>
                <n-tabs animated size="small" style="margin-top: 8px">
                  <n-tab-pane name="web" tab="域名解析">
                    <InfoGrid :items="[
                      {label: '访问端口', value: row.httpPort},
                      {label: '基础域名', value: row.domain},
                      {label: '不允许的域名前缀', value: row.denyDomainPrefix || '暂无', span: 2},
                      {label: '绑定域名', value: row.customDomain === 1 ? '支持' : '不支持'},
                      {label: '域名匹配', value: row.allowDomainMatcher === 1 ? '允许' : '禁止'},
                    ]"/>
                  </n-tab-pane>
                  <n-tab-pane name="forward" tab="端口转发">
                    <InfoGrid :items="[{label: '开放端口', value: row.forwardPorts, span: 2}]"/>
                  </n-tab-pane>
                  <n-tab-pane name="p2p" tab="P2P隧道">
                    <InfoGrid :items="[{label: '中继转发', value: row.p2pDisableForward === 0 ? '启用' : '禁用', span: 2}]"/>
                  </n-tab-pane>
                </n-tabs>
              </n-collapse-item>
            </n-collapse>
            <div class="node-actions">
              <n-button size="tiny" type="primary" :focusable="false" @click="openUpdate(row)">编辑</n-button>
              <n-dropdown trigger="click" :options="nodeMoreOptions" @select="key => onNodeMoreSelect(key, row)">
                <n-button size="tiny" quaternary :focusable="false">更多</n-button>
              </n-dropdown>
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

    <Modal
        :show="state.create.open"
        title="新增节点"
        width="600px"
        confirm-text="保存"
        cancel-text="取消"
        :confirm-loading="state.create.loading"
        @on-confirm="createFunc"
        @on-cancel="closeCreate"
    >
      <n-form ref="createRef" :rules="state.create.dataRules" :model="state.create.data">
        <n-form-item path="name" label="名称">
          <n-input v-model:value.trim="state.create.data.name"></n-input>
        </n-form-item>
        <n-form-item path="tags" label="标签">
          <n-select
              v-model:value="state.create.data.tags"
              filterable multiple tag
              :options="[]"
              :ignore-composition="false"
              placeholder="请输入"
          />
        </n-form-item>
        <n-form-item path="rules" label="规则">
          <n-select
              v-model:value="state.create.data.rules"
              multiple
              label-field="name"
              value-field="code"
              placeholder="请选择"
              :options="state.rules"
          />
        </n-form-item>
        <n-form-item path="remark" label="介绍">
          <n-input type="textarea" v-model:value.trim="state.create.data.remark"></n-input>
        </n-form-item>
        <n-form-item path="indexValue" label="排序(升序)">
          <n-input-number v-model:value="state.create.data.indexValue"></n-input-number>
        </n-form-item>
        <n-form-item path="address" label="地址">
          <n-input v-model:value.trim="state.create.data.address" placeholder="1.1.1.1:7000"></n-input>
        </n-form-item>
        <n-form-item path="replaceAddress" label="替换地址(一般留空)">
          <n-input v-model:value.trim="state.create.data.replaceAddress" placeholder="www.example.com:443"></n-input>
        </n-form-item>
        <n-form-item path="tunnelProtocol" label="连接协议">
          <n-select
              :default-value="state.create.data.protocol"
              v-model:value="state.create.data.protocol"
              :options="protocols"
              label-field="label"
              value-field="value"
          ></n-select>
        </n-form-item>
        <n-form-item path="wireProtocol" label="Wire协议(v2需客户端≥0.69)">
          <n-select
              :default-value="state.create.data.wireProtocol"
              v-model:value="state.create.data.wireProtocol"
              :options="wireProtocols"
              label-field="label"
              value-field="value"
          ></n-select>
        </n-form-item>
        <n-form-item path="maxPoolCount" label="最大复用连接数量">
          <n-input-number v-model:value="state.create.data.maxPoolCount" :min="0"></n-input-number>
        </n-form-item>
        <n-form-item path="tunnelLimit" label="隧道数量上限(0表示不限制)">
          <n-input-number v-model:value="state.create.data.tunnelLimit" :min="0"></n-input-number>
        </n-form-item>
        <n-form-item path="metricsPort" label="监控端点端口(0关闭)">
          <n-input-number v-model:value="state.create.data.metricsPort" :min="0" :max="65535"></n-input-number>
          <template #feedback>开启后节点 frps 暴露 /metrics 与 /healthz，平台周期抓取活跃连接/代理数；必须设置用户名和密码</template>
        </n-form-item>
        <n-form-item path="metricsUser" label="监控端点用户名">
          <n-input v-model:value="state.create.data.metricsUser" placeholder="开启监控端点时必填"></n-input>
        </n-form-item>
        <n-form-item path="metricsPassword" label="监控端点密码">
          <n-input v-model:value="state.create.data.metricsPassword" type="password" show-password-on="click" placeholder="开启监控端点时必填"></n-input>
        </n-form-item>
        <n-form-item path="sshGateway" label="SSH隧道网关">
          <n-switch v-model:value="state.create.data.sshGateway" :checked-value="1" :unchecked-value="0" :round="false"></n-switch>
          <template #feedback>开启后用户无需 frpc，标准 ssh -R 即可建代理：ssh -R :80:127.0.0.1:8080 v0@节点地址 -p SSH端口 tcp --proxy_name 隧道Code_ssh --remote_port 9090 --token 节点Code --metadatas user=隧道用户,password=隧道密码</template>
        </n-form-item>
        <n-form-item path="sshPort" label="SSH网关端口">
          <n-input-number v-model:value="state.create.data.sshPort" :min="0" :max="65535"></n-input-number>
        </n-form-item>
        <n-form-item label="功能">
          <n-space>
            <n-checkbox
                v-model:checked="state.create.data.web"
                :focusable="false"
                :checked-value="1"
                :unchecked-value="2"
                :on-update-checked="value=>{state.create.data.web = value}"
            >域名解析
            </n-checkbox>
            <n-checkbox
                v-model:checked="state.create.data.tunnel"
                :focusable="false"
                :checked-value="1"
                :unchecked-value="2"
                :on-update-checked="value=>{state.create.data.tunnel = value}"
            >私有隧道
            </n-checkbox>
            <n-checkbox
                v-model:checked="state.create.data.forward"
                :focusable="false"
                :checked-value="1"
                :unchecked-value="2"
                :on-update-checked="value=>{state.create.data.forward = value}"
            >端口转发
            </n-checkbox>
            <n-checkbox
                v-model:checked="state.create.data.proxy"
                :focusable="false"
                :checked-value="1"
                :unchecked-value="2"
                :on-update-checked="value=>{state.create.data.proxy = value}"
            >代理隧道
            </n-checkbox>
            <n-checkbox
                v-model:checked="state.create.data.p2p"
                :focusable="false"
                :checked-value="1"
                :unchecked-value="2"
                :on-update-checked="value=>{state.create.data.p2p = value}"
            >P2P隧道
            </n-checkbox>
          </n-space>
        </n-form-item>
        <n-tabs type="line" animated>
          <n-tab-pane name="web" tab="域名解析">
            <div v-show="state.create.data.web !==1">
              <n-alert type="warning" :show-icon="false">
                未启用域名解析
              </n-alert>
              <br>
            </div>
            <n-form-item path="httpPort" label="访问端口">
              <n-input v-model:value.trim="state.create.data.httpPort" placeholder="3333"></n-input>
            </n-form-item>
            <n-form-item path="domain" label="基础域名">
              <n-input v-model:value.trim="state.create.data.domain" placeholder="example.com"></n-input>
            </n-form-item>
            <n-form-item path="urlTpl" label="域名模板(展示域名解析访问地址)">
              <n-input v-model:value.trim="state.create.data.urlTpl" placeholder="https://{{DOMAIN}}:443"></n-input>
            </n-form-item>
            <n-form-item path="denyDomainPrefix" label="不允许的域名前缀">
              <n-input
                  type="textarea"
                  v-model:value.trim="state.create.data.denyDomainPrefix"
                  placeholder="一行一个"
              ></n-input>
            </n-form-item>
            <n-alert type="warning" show-icon>用户如果绑定泛域名，不利于隧道审查</n-alert>
            <p/>
            <n-form-item path="allowDomainMatcher" label="绑定泛域名">
              <n-switch v-model:value="state.create.data.allowDomainMatcher" :unchecked-value="0" :checked-value="1"
                        :round="false">
                <template #checked>允许</template>
                <template #unchecked>禁止</template>
              </n-switch>
            </n-form-item>
          </n-tab-pane>
          <n-tab-pane name="forward" tab="端口转发">
            <div v-show="state.create.data.forward!==1">
              <n-alert type="warning" :show-icon="false">
                未启用端口转发
              </n-alert>
              <br>
            </div>
            <n-form-item path="forwardPorts" label="端口配额">
              <n-input v-model:value="state.create.data.forwardPorts" placeholder="10001-11000,20000,30000"></n-input>
            </n-form-item>
            <n-form-item path="allowMultiplexer" label="允许复用器">
              <n-switch v-model:value="state.create.data.allowMultiplexer" :checked-value="1" :unchecked-value="0" :round="false"></n-switch>
              <template #feedback>关闭后，该节点下端口转发无法启用多路复用器/按HTTP用户路由。</template>
            </n-form-item>
            <n-form-item path="allowPortRange" label="允许范围端口">
              <n-switch v-model:value="state.create.data.allowPortRange" :checked-value="1" :unchecked-value="0" :round="false"></n-switch>
              <template #feedback>关闭后，该节点下端口转发无法设置范围端口。</template>
            </n-form-item>
          </n-tab-pane>
          <n-tab-pane name="p2p" tab="P2P隧道">
            <div v-show="state.create.data.p2p!==1">
              <n-alert type="warning" :show-icon="false">
                未启用P2P隧道
              </n-alert>
              <br>
            </div>
            <n-form-item path="p2pDisableForward" label="中继转发">
              <n-switch
                  :round="false"
                  :default-value="state.create.data.p2pDisableForward"
                  :checked-value="0"
                  :unchecked-value="1"
                  :on-update-value="value => {state.create.data.p2pDisableForward = value}"
              >
                <template #checked>启用转发</template>
                <template #unchecked>禁用转发</template>
              </n-switch>
            </n-form-item>
          </n-tab-pane>
          <n-tab-pane name="limit" tab="流量循环">
            <n-form-item path="limitResetIndex" label="重置日期(0表示流量不循环计算)">
              <n-input-number
                  :min="0" :max="31"
                  v-model:value="state.create.data.limitResetIndex"
              ></n-input-number>
            </n-form-item>
            <n-form-item path="limitTotal" label="预警流量(GB)">
              <n-input-number
                  :min="1"
                  v-model:value="state.create.data.limitTotal"
              ></n-input-number>
            </n-form-item>
            <n-form-item path="limitKind" label="计算方式">
              <n-select
                  v-model:value="state.create.data.limitKind"
                  :default-value="state.create.data.limitKind"
                  :options="[{label:'全部',value:0},{label:'上行',value:1},{label:'下行',value:2}]"
              ></n-select>
            </n-form-item>
          </n-tab-pane>
        </n-tabs>
      </n-form>
    </Modal>

    <Modal
        :show="state.update.open"
        title="修改节点"
        width="600px"
        confirm-text="保存"
        cancel-text="取消"
        :confirm-loading="state.update.loading"
        @on-confirm="updateFunc"
        @on-cancel="closeUpdate"
        mask-close
    >
      <n-form ref="updateRef" :rules="state.update.dataRules" :model="state.update.data">
        <n-form-item path="name" label="名称">
          <n-input v-model:value.trim="state.update.data.name"></n-input>
        </n-form-item>
        <n-form-item path="tags" label="标签">
          <n-select
              v-model:value="state.update.data.tags"
              filterable multiple tag
              :options="[]"
              :ignore-composition="false"
              placeholder="请输入"
          />
        </n-form-item>
        <n-form-item path="rules" label="规则">
          <n-select
              v-model:value="state.update.data.rules"
              multiple
              label-field="name"
              value-field="code"
              placeholder="请选择"
              :options="state.rules"
          />
        </n-form-item>
        <n-form-item path="remark" label="介绍">
          <n-input type="textarea" v-model:value.trim="state.update.data.remark"></n-input>
        </n-form-item>
        <n-form-item path="indexValue" label="排序(升序)">
          <n-input-number v-model:value="state.update.data.indexValue"></n-input-number>
        </n-form-item>
        <n-form-item path="address" label="地址">
          <n-input v-model:value.trim="state.update.data.address" placeholder="1.1.1.1:7000"></n-input>
        </n-form-item>
        <n-form-item path="replaceAddress" label="替换地址(一般留空)">
          <n-input v-model:value.trim="state.update.data.replaceAddress" placeholder="www.example.com:443"></n-input>
        </n-form-item>
        <n-form-item path="tunnelProtocol" label="连接协议">
          <n-select
              :default-value="state.update.data.protocol"
              v-model:value="state.update.data.protocol"
              :options="protocols"
              label-field="label"
              value-field="value"
          ></n-select>
        </n-form-item>
        <n-form-item path="wireProtocol" label="Wire协议(v2需客户端≥0.69)">
          <n-select
              :default-value="state.update.data.wireProtocol"
              v-model:value="state.update.data.wireProtocol"
              :options="wireProtocols"
              label-field="label"
              value-field="value"
          ></n-select>
        </n-form-item>
        <n-form-item path="maxPoolCount" label="最大复用连接数量">
          <n-input-number v-model:value="state.update.data.maxPoolCount" :min="0"></n-input-number>
        </n-form-item>
        <n-form-item path="tunnelLimit" label="隧道数量上限(0表示不限制)">
          <n-input-number v-model:value="state.update.data.tunnelLimit" :min="0"></n-input-number>
        </n-form-item>
        <n-form-item path="metricsPort" label="监控端点端口(0关闭)">
          <n-input-number v-model:value="state.update.data.metricsPort" :min="0" :max="65535"></n-input-number>
          <template #feedback>开启后节点 frps 暴露 /metrics 与 /healthz，平台周期抓取活跃连接/代理数；必须设置用户名和密码</template>
        </n-form-item>
        <n-form-item path="metricsUser" label="监控端点用户名">
          <n-input v-model:value="state.update.data.metricsUser" placeholder="开启监控端点时必填"></n-input>
        </n-form-item>
        <n-form-item path="metricsPassword" label="监控端点密码">
          <n-input v-model:value="state.update.data.metricsPassword" type="password" show-password-on="click" placeholder="开启监控端点时必填"></n-input>
        </n-form-item>
        <n-form-item path="sshGateway" label="SSH隧道网关">
          <n-switch v-model:value="state.update.data.sshGateway" :checked-value="1" :unchecked-value="0" :round="false"></n-switch>
          <template #feedback>开启后用户无需 frpc，标准 ssh -R 即可建代理：ssh -R :80:127.0.0.1:8080 v0@节点地址 -p SSH端口 tcp --proxy_name 隧道Code_ssh --remote_port 9090 --token 节点Code --metadatas user=隧道用户,password=隧道密码</template>
        </n-form-item>
        <n-form-item path="sshPort" label="SSH网关端口">
          <n-input-number v-model:value="state.update.data.sshPort" :min="0" :max="65535"></n-input-number>
        </n-form-item>
        <n-form-item label="功能">
          <n-space>
            <n-checkbox
                v-model:checked="state.update.data.web"
                :focusable="false"
                :checked-value="1"
                :unchecked-value="2"
                :on-update-checked="value=>{state.update.data.web = value}"
            >域名解析
            </n-checkbox>
            <n-checkbox
                v-model:checked="state.update.data.tunnel"
                :focusable="false"
                :checked-value="1"
                :unchecked-value="2"
                :on-update-checked="value=>{state.update.data.tunnel = value}"
            >私有隧道
            </n-checkbox>
            <n-checkbox
                v-model:checked="state.update.data.forward"
                :focusable="false"
                :checked-value="1"
                :unchecked-value="2"
                :on-update-checked="value=>{state.update.data.forward = value}"
            >端口转发
            </n-checkbox>
            <n-checkbox
                v-model:checked="state.update.data.proxy"
                :focusable="false"
                :checked-value="1"
                :unchecked-value="2"
                :on-update-checked="value=>{state.update.data.proxy = value}"
            >代理隧道
            </n-checkbox>
            <n-checkbox
                v-model:checked="state.update.data.p2p"
                :focusable="false"
                :checked-value="1"
                :unchecked-value="2"
                :on-update-checked="value=>{state.update.data.p2p = value}"
            >P2P隧道
            </n-checkbox>
          </n-space>
        </n-form-item>
        <n-tabs type="line" animated>
          <n-tab-pane name="web" tab="域名解析">
            <div v-show="state.update.data.web !==1">
              <n-alert type="warning" :show-icon="false">
                未启用域名解析
              </n-alert>
              <br>
            </div>
            <n-form-item path="httpPort" label="访问端口">
              <n-input v-model:value.trim="state.update.data.httpPort" placeholder="3333"></n-input>
            </n-form-item>
            <n-form-item path="domain" label="基础域名">
              <n-input v-model:value.trim="state.update.data.domain" placeholder="example.com"></n-input>
            </n-form-item>
            <n-form-item path="urlTpl" label="域名模板(展示域名解析访问地址)">
              <n-input v-model:value.trim="state.update.data.urlTpl" placeholder="https://{{DOMAIN}}:443"></n-input>
            </n-form-item>
            <n-form-item path="denyDomainPrefix" label="不允许的域名前缀">
              <n-input
                  type="textarea"
                  v-model:value.trim="state.update.data.denyDomainPrefix"
                  placeholder="一行一个"
              ></n-input>
            </n-form-item>
            <n-alert type="warning" show-icon>用户如果绑定泛域名，不利于隧道审查</n-alert>
            <p/>
            <n-form-item path="allowDomainMatcher" label="绑定泛域名">
              <n-switch v-model:value="state.update.data.allowDomainMatcher" :unchecked-value="0" :checked-value="1"
                        :round="false">
                <template #checked>允许</template>
                <template #unchecked>禁止</template>
              </n-switch>
            </n-form-item>
          </n-tab-pane>
          <n-tab-pane name="forward" tab="端口转发">
            <div v-show="state.update.data.forward!==1">
              <n-alert type="warning" :show-icon="false">
                未启用端口转发
              </n-alert>
              <br>
            </div>
            <n-form-item path="forwardPorts" label="端口配额">
              <n-input v-model:value="state.update.data.forwardPorts" placeholder="10001-11000,20000,30000"></n-input>
            </n-form-item>
            <n-form-item path="allowMultiplexer" label="允许复用器">
              <n-switch v-model:value="state.update.data.allowMultiplexer" :checked-value="1" :unchecked-value="0" :round="false"></n-switch>
              <template #feedback>关闭后，该节点下端口转发无法启用多路复用器/按HTTP用户路由。</template>
            </n-form-item>
            <n-form-item path="allowPortRange" label="允许范围端口">
              <n-switch v-model:value="state.update.data.allowPortRange" :checked-value="1" :unchecked-value="0" :round="false"></n-switch>
              <template #feedback>关闭后，该节点下端口转发无法设置范围端口。</template>
            </n-form-item>
          </n-tab-pane>
          <n-tab-pane name="p2p" tab="P2P隧道">
            <div v-show="state.update.data.p2p!==1">
              <n-alert type="warning" :show-icon="false">
                未启用P2P隧道
              </n-alert>
              <br>
            </div>
            <n-form-item path="p2pDisableForward" label="中继转发">
              <n-switch
                  :round="false"
                  :default-value="state.update.data.p2pDisableForward"
                  :checked-value="0"
                  :unchecked-value="1"
                  :on-update-value="value => {state.update.data.p2pDisableForward = value}"
              >
                <template #checked>启用转发</template>
                <template #unchecked>禁用转发</template>
              </n-switch>
            </n-form-item>
          </n-tab-pane>
          <n-tab-pane name="limit" tab="流量循环">
            <n-form-item path="limitResetIndex" label="重置日期(0表示流量不循环计算)">
              <n-input-number
                  :min="0" :max="31"
                  v-model:value="state.update.data.limitResetIndex"
              ></n-input-number>
            </n-form-item>
            <n-form-item path="limitTotal" label="预警流量(GB)">
              <n-input-number
                  :min="1"
                  v-model:value="state.update.data.limitTotal"
              ></n-input-number>
            </n-form-item>
            <n-form-item path="limitKind" label="计算方式">
              <n-select
                  v-model:value="state.update.data.limitKind"
                  :default-value="state.update.data.limitKind"
                  :options="[{label:'全部',value:0},{label:'上行',value:1},{label:'下行',value:2}]"
              ></n-select>
            </n-form-item>
          </n-tab-pane>
        </n-tabs>
      </n-form>
    </Modal>

    <Modal
        :show="state.bind.open"
        title="绑定用户"
        width="400px"
        confirm-text="保存"
        cancel-text="取消"
        :confirm-loading="state.bind.loading"
        @on-confirm="bindFunc"
        @on-cancel="closeBind"
        mask-close
    >
      <n-form ref="bindRef" :model="state.bind.data">
        <n-form-item path="userCode" label="用户">
          <n-select
              v-model:value="state.bind.data.userCode"
              filterable
              placeholder="搜索用户"
              :options="state.bind.users"
              :loading="state.bind.usersLoading"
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
.node-head {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 10px;

  .node-name {
    font-weight: 700;
    font-size: 15px;
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
}

.node-metrics {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 8px;
  padding: 8px 10px;
  border-radius: var(--border-radius);
  background: var(--action-color);

  .metric {
    min-width: 0;
  }

  .m-value {
    font-size: 13px;
    font-weight: 600;
    line-height: 1.5;
    word-break: break-all;
  }

  .m-label {
    font-size: 12px;
    color: var(--text-color-3, #999);
  }
}

.node-key {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 8px;
  font-size: 12px;

  .key-label {
    color: var(--text-color-3, #999);
    flex-shrink: 0;
  }

  .key-value {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-family: monospace;
  }
}

.node-detail {
  margin-top: 4px;

  :deep(.n-collapse-item__header-main) {
    font-size: 12px;
    color: var(--text-color-3, #999);
  }
}

.node-actions {
  display: flex;
  justify-content: flex-end;
  align-items: center;
  gap: 8px;
  margin-top: 8px;
}
</style>