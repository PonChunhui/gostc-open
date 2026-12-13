<script setup>
import {computed, h, onBeforeMount, ref, watch} from "vue";
import {
  apiNormalGostClientHostDelete,
  apiNormalGostClientHostDomain,
  apiNormalGostClientHostEnable,
  apiNormalGostClientHostMigrate,
  apiNormalGostClientHostPage,
  apiNormalGostClientHostRenew,
  apiNormalGostClientHostUpdate,
  apiNormalGostClientHostAdvanced,
  apiNormalGostClientHostExportFrpc
} from "../../../api/normal/gost_client_host.js";
import AppCard from "../../../layout/components/AppCard.vue";
import SearchCard from "../../../layout/components/SearchCard.vue";
import SearchItem from "../../../layout/components/SearchItem.vue";
import router from "../../../router/index.js";
import {regexpRule, requiredRule} from "../../../utils/formDataRule.js";
import {regexpDomainPrefix, regexpLocalIp, regexpPort} from "../../../utils/regexp.js";
import Modal from "../../../components/Modal.vue";
import Empty from "../../../components/Empty.vue";
import Alert from "../../../icon/alert.vue";
import Online from "../../../icon/online.vue";
import {configExpText, configText, limitTotalText, limiterText, rLimiterText, connRateText} from "./index.js";
import {flowFormat} from "../../../utils/flow.js";
import {NButton, NSpace} from "naive-ui";
import moment from "moment/moment.js";
import {apiNormalGostObsTunnelMonth} from "../../../api/normal/gost_obs.js";
import Obs from "../../../components/Obs.vue";
import {localStore} from "../../../store/local.js";
import {apiNormalGostClientList} from "../../../api/normal/gost_client.js";
import {apiNormalCertPage} from "../../../api/normal/cert.js";
import {useI18n} from "vue-i18n";
import {useHealth, useBatch} from "../../../utils/useTunnelEnhance.js";

const {t} = useI18n()
const {loadHealth, healthTag} = useHealth()
const {selected: batchSelected, batchLoading, isSelected: batchIsSelected, toggle: batchToggle, run: batchRun} = useBatch('host')

const state = ref({
  table: {
    searchLoading: false,
    search: {
      page: 1,
      size: 12,
      name: '',
    },
    list: [],
    total: 0,
    minWidth: 1100,
  },
  update: {
    data: {
      name: '',
      targetIp: '',
      targetPort: '',
      targetHttps: 0,
      domainPrefix: '',
      useEncryption: 1,
      useCompression: 1,
      poolCount: 0,
    },
    dataRules: {
      name: requiredRule('请输入名称'),
      targetIp: regexpRule(regexpLocalIp, '内网IP格式错误'),
      targetPort: regexpRule(regexpPort, '内网端口格式错误'),
      domainPrefix: regexpRule(regexpDomainPrefix, '只允许数字、小写字母和-，开头结尾不能是-'),
    },
    open: false,
    loading: false,
  },
  admission: {
    open: false,
    loading: false,
    data: {
      whiteEnable: 2,
      blackEnable: 2,
      white: [],
      black: [],
    },
    white: '',
    black: '',
  },
  obs: {
    open: false,
    code: '',
    loading: false,
    data: [],
    dataRange: 1,
  },
  domain: {
    open: false,
    loading: false,
    data: {
      code: '',
      customDomain: '',
      certCode: '',
      customForceHttps: 0,
      domainMatcher: 0,
    },
    nodeAddress: '',
    customEnable: 2,
    allowDomainMatcher: 0,
    certList: [],
    certLoading: false,
  },
  clients: [],
  migrate: {
    open: false,
    data: {
      code: '',
      clientCode: '',
    },
    loading: false,
  },
  advanced: {
    locationsStr: '',
    hostHeaderRewrite: '',
    loadBalancerGroup: '',
    loadBalancerGroupKey: '',
    healthCheckType: '',
    healthCheckPath: '',
    healthCheckInterval: 0,
    healthCheckTimeout: 0,
    healthCheckMaxFailed: 0,
  },
  exportFrpc: {
    open: false,
    loading: false,
    code: '',
    content: '',
    filename: '',
    nodeAddress: '',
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
    let res = await apiNormalGostClientHostPage(state.value.table.search)
    state.value.table.list = res.data.list
    state.value.table.total = res.data.total
  } finally {
    state.value.table.searchLoading = false
  }
}

const openCreate = () => {
  router.push({name: 'NormalGostClientHostCreate'})
}

const openUpdate = (row) => {
  state.value.update.data = JSON.parse(JSON.stringify(row))
  state.value.advanced = {
    locationsStr: Array.isArray(row.locations) ? row.locations.join(',') : (row.locations || ''),
    hostHeaderRewrite: row.hostHeaderRewrite || '',
    loadBalancerGroup: row.loadBalancerGroup || '',
    loadBalancerGroupKey: row.loadBalancerGroupKey || '',
    healthCheckType: row.healthCheckType || '',
    healthCheckPath: row.healthCheckPath || '',
    healthCheckInterval: row.healthCheckInterval || 0,
    healthCheckTimeout: row.healthCheckTimeout || 0,
    healthCheckMaxFailed: row.healthCheckMaxFailed || 0,
  }
  state.value.update.open = true
}

const closeUpdate = () => {
  state.value.update.open = false
}

const updateRef = ref()
const updateFunc = () => {
  updateRef.value.validate(async valid => {
    if (!valid) {
      try {
        state.value.update.loading = true
        await apiNormalGostClientHostUpdate(state.value.update.data)
        const adv = state.value.advanced
        await apiNormalGostClientHostAdvanced({
          code: state.value.update.data.code,
          locations: adv.locationsStr ? adv.locationsStr.split(',').map(s => s.trim()).filter(Boolean) : [],
          hostHeaderRewrite: adv.hostHeaderRewrite,
          loadBalancerGroup: adv.loadBalancerGroup,
          loadBalancerGroupKey: adv.loadBalancerGroupKey,
          healthCheckType: adv.healthCheckType,
          healthCheckPath: adv.healthCheckPath,
          healthCheckInterval: adv.healthCheckInterval,
          healthCheckTimeout: adv.healthCheckTimeout,
          healthCheckMaxFailed: adv.healthCheckMaxFailed,
        })
        refreshTable()
        closeUpdate()
      } finally {
        state.value.update.loading = false
      }
    }
  })
}

const enableFunc = async (enable, row) => {
  try {
    row.enableLoading = true
    await apiNormalGostClientHostEnable({code: row.code, enable: enable})
    refreshTable()
  } finally {
    row.enableLoading = false
  }
}

const renewFunc = async (row) => {
  try {
    row.renewLoading = true
    await apiNormalGostClientHostRenew({code: row.code})
    refreshTable()
  } finally {
    row.renewLoading = false
  }
}

const deleteFunc = async (row) => {
  try {
    await apiNormalGostClientHostDelete({code: row.code})
    searchTable()
  } finally {
  }
}

const openDomainModal = (row) => {
  state.value.domain.code = row.code
  state.value.domain.nodeAddress = row.node.address
  state.value.domain.customEnable = row.customEnable
  state.value.domain.allowDomainMatcher = row.node.allowDomainMatcher
  if (row.node.allowDomainMatcher !== 1) {
    row.customDomainMatcher = 0
  }
  state.value.domain.data = {
    code: row.code,
    customDomain: row.customDomain,
    certCode: row.certCode || '',
    customForceHttps: row.customForceHttps,
    domainMatcher: row.customDomainMatcher,
  }
  state.value.domain.open = true
  loadCertOptions()
}

const closeDomainModal = () => {
  state.value.domain.open = false
}

// 证书域名是否覆盖绑定域名：精确相等，或证书为泛域名 *.base 且绑定域名是 base(或其子域)
const certCovers = (certDomain, bound) => {
  const c = (certDomain || '').toLowerCase().replace(/\.$/, '')
  const b = (bound || '').toLowerCase().replace(/\.$/, '')
  if (!c || !b) return false
  if (c === b) return true
  if (c.startsWith('*.')) {
    const base = c.slice(2)
    const bb = b.startsWith('*.') ? b.slice(2) : b
    return bb === base || bb.endsWith('.' + base)
  }
  return false
}

// 当前绑定生效域名（泛域名加 *. 前缀）
const boundDomain = computed(() => {
  const d = (state.value.domain.data.customDomain || '').trim()
  if (!d) return ''
  return (state.value.domain.data.domainMatcher === 1 ? '*.' : '') + d
})

const loadCertOptions = async () => {
  try {
    state.value.domain.certLoading = true
    const res = await apiNormalCertPage({page: 1, size: 200})
    state.value.domain.certList = (res.data.list || []).filter(c => c.status === 1)
  } finally {
    state.value.domain.certLoading = false
  }
}

// 下拉选项：按绑定域名过滤；绑定域名为空显示全部有效证书；保留当前已选(即使不匹配, 便于回显+告警)
const certOptions = computed(() => {
  const bound = boundDomain.value
  const list = state.value.domain.certList
  let matched = bound ? list.filter(c => certCovers(c.domain, bound)) : list.slice()
  const sel = state.value.domain.data.certCode
  if (sel && !matched.some(c => c.code === sel)) {
    const s = list.find(c => c.code === sel)
    if (s) matched = [s, ...matched]
  }
  return matched.map(c => ({label: c.domain, value: c.code}))
})

const certMismatch = computed(() => {
  const sel = state.value.domain.data.certCode
  const bound = boundDomain.value
  if (!sel || !bound) return false
  const c = state.value.domain.certList.find(x => x.code === sel)
  return !!c && !certCovers(c.domain, bound)
})

const domainFunc = async () => {
  try {
    state.value.domain.loading = true
    await apiNormalGostClientHostDomain(state.value.domain.data)
    closeDomainModal()
    refreshTable()
  } finally {
    state.value.domain.loading = false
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
    let res = await apiNormalGostObsTunnelMonth(data)
    state.value.obs.data = res.data || []
  } finally {
    state.value.obs.loading = false
  }
}

watch(() => ({type: state.value.obs.dataRange}), () => {
  obsFunc()
})

const clientListFunc = async () => {
  try {
    let res = await apiNormalGostClientList()
    state.value.clients = res.data || []
  } finally {

  }
}

const openMigrateModal = (row) => {
  state.value.migrate.data.code = row.code
  state.value.migrate.data.clientCode = row.client.code
  state.value.migrate.open = true
}

const closeMigrateModal = () => {
  state.value.migrate.open = false
}

const migrateFunc = async () => {
  try {
    state.value.migrate.loading = true
    await apiNormalGostClientHostMigrate(state.value.migrate.data)
    closeMigrateModal()
    refreshTable()
  } finally {
    state.value.migrate.loading = false
  }
}

const openExportFrpc = async (row) => {
  state.value.exportFrpc = {open: true, loading: true, code: row.code, content: '', filename: '', nodeAddress: ''}
  try {
    const res = await apiNormalGostClientHostExportFrpc({code: row.code})
    state.value.exportFrpc.content = res.data.content
    state.value.exportFrpc.filename = res.data.filename
    state.value.exportFrpc.nodeAddress = res.data.nodeAddress
  } finally {
    state.value.exportFrpc.loading = false
  }
}
const closeExportFrpc = () => {
  state.value.exportFrpc.open = false
}
const copyExportFrpc = async () => {
  try {
    await navigator.clipboard.writeText(state.value.exportFrpc.content)
    window.$message.success(t('common.copied'))
  } catch (e) {
    const textarea = document.createElement('textarea')
    textarea.value = state.value.exportFrpc.content
    document.body.appendChild(textarea)
    textarea.select()
    try {
      document.execCommand('copy')
      window.$message.success(t('common.copied'))
    } finally {
      document.body.removeChild(textarea)
    }
  }
}
const downloadExportFrpc = () => {
  if (!state.value.exportFrpc.content) {
    return
  }
  const blob = new Blob([state.value.exportFrpc.content], {type: 'application/toml'})
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = state.value.exportFrpc.filename || 'frpc.toml'
  document.body.appendChild(a)
  a.click()
  document.body.removeChild(a)
  URL.revokeObjectURL(url)
}

onBeforeMount(() => {
  pageFunc()
  clientListFunc()
  loadHealth()
})

const operatorOptions = [
  {
    label: '流量统计',
    key: 'obs',
    disabled: false,
    func: openObsModal,
  },
  {
    label: '绑定域名',
    key: 'domain',
    disabled: false,
    func: openDomainModal,
  },
  {
    label: '转移隧道',
    key: 'migrate',
    disabled: false,
    func: openMigrateModal,
  },
  {
    label: '导出 frpc 配置',
    key: 'exportFrpc',
    disabled: false,
    func: openExportFrpc,
  },
]
const operatorSelect = (key, row) => {
  for (let i = 0; i < operatorOptions.length; i++) {
    if (operatorOptions[i].key === key) {
      operatorOptions[i].func(row)
      return
    }
  }
}

const operatorRenderLabel = (option) => {
  return h(NButton, {
    text: true,
    size: "tiny",
    focusable: false,
    type: "info",
  }, {
    default: () => option.label,
  })
}

</script>

<template>
  <div>
    <AppCard :show-border="false">
      <n-alert type="info">
        请注意，删除隧道不会退还积分
      </n-alert>
    </AppCard>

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
          :label-width="70"
          label="客户端"
          :default="null"
          :options="state.clients"
          :optionsKeyValue="{key: 'code',value: 'name'}"
          @onChange="value => state.table.search.clientCode=value"
          clearable
      ></SearchItem>
      <SearchItem
          type="select"
          :label-width="70"
          label="状态"
          :default="0"
          :options="[
              {value:'全部',key:0},
              {value:'启用',key:1},
              {value:'停用',key:2}
          ]"
          @onChange="value => state.table.search.enable=value"
      ></SearchItem>
      <SearchItem type="custom">
        <n-space>
          <n-button type="info" :focusable="false" @click="searchTable">搜索</n-button>
          <n-button type="info" :focusable="false" @click="refreshTable">刷新</n-button>
          <n-button type="info" :focusable="false" @click="openCreate">新增</n-button>
        </n-space>
      </SearchItem>
    </SearchCard>

    <AppCard :show-border="false" v-if="batchSelected.length > 0">
      <n-space align="center">
        <span>{{ t('common.selected', {n: batchSelected.length}) }}</span>
        <n-button size="small" type="info" :loading="batchLoading" :focusable="false"
                  @click="batchRun('enable', refreshTable)">{{ t('common.batchEnable') }}</n-button>
        <n-button size="small" type="warning" :loading="batchLoading" :focusable="false"
                  @click="batchRun('disable', refreshTable)">{{ t('common.batchDisable') }}</n-button>
        <n-popconfirm @positive-click="batchRun('delete', searchTable)">
          <template #trigger>
            <n-button size="small" type="error" :loading="batchLoading" :focusable="false">{{ t('common.batchDelete') }}</n-button>
          </template>
          {{ t('common.deleteConfirm') }}
        </n-popconfirm>
      </n-space>
    </AppCard>

    <AppCard :show-border="false" :loading="state.table.searchLoading">
      <Empty v-if="state.table.list.length===0" border description="暂无数据"></Empty>
      <n-grid v-else x-gap="12" y-gap="12" cols="1 520:2 900:3 1400:4">
        <n-grid-item v-for="row in state.table.list">
          <n-el class="client-item" tag="div" :style="{
                border: '1px solid var(--border-color)', background: 'var(--card-color)',
                borderRadius:'var(--border-radius)',
                padding: '12px',
                cursor: 'pointer'}">
            <n-h4 style="margin-bottom: 8px !important;">
              <n-space justify="space-between">
                <n-space align="center" :size="6" :wrap="false">
                  <n-checkbox :checked="batchIsSelected(row.code)"
                              :on-update:checked="v => batchToggle(row.code, v)"/>
                  <span style="font-weight: bold">{{ row.name }}</span>
                  <n-tag size="small" :type="healthTag(row.code).type" :bordered="false">{{ healthTag(row.code).text }}</n-tag>
                  <n-tag v-if="row.status===2" size="small" type="error" :bordered="false">已封禁</n-tag>
                </n-space>
                <div style="display: flex;justify-content: center">
                  <n-tooltip v-if="row?.warnMsg">
                    <template #trigger>
                      <Alert :size="20"></Alert>
                    </template>
                    {{ row.warnMsg }}
                  </n-tooltip>
                  <n-switch
                      style="margin-left: 8px"
                      size="small"
                      :loading="row.enableLoading"
                      v-model:value="row.enable"
                      :checked-value="1"
                      :unchecked-value="2"
                      :disabled="row.status===2"
                      :on-update:value="value => {enableFunc(value,row)}"
                  ></n-switch>
                </div>
              </n-space>
            </n-h4>
            <div>
              <span>节点：
                <Online :size="10" :online="row.node.online===1"></Online>
                &nbsp&nbsp{{ row.node.name }}</span><br>
              <span>客户端：<Online :size="10" :online="row.client.online===1"></Online>&nbsp&nbsp{{
                  row.client.name
                }}</span><br>
              <span>内网目标：{{ row.targetIp + ':' + row.targetPort }}</span><br>
              <span>访问地址：{{ row.domainFull }}</span><br>
              <span>速率：{{ limiterText(row.config.limiter) }}</span><br>
              <span>并发：{{ rLimiterText(row.config.rLimiter) }}</span><br>
              <span>连接速率：{{ connRateText(row.config.connRate) }}</span><br>
              <span>流量包：{{ limitTotalText(row.config.limitTotal) }}</span><br>
              <span>套餐：{{ configText(row.config) }}</span><br>
              <span>到期时间：{{ configExpText(row.config) }}</span><br>
              <span>流量( IN | OUT )：{{ flowFormat(row.inputBytes) + ' | ' + flowFormat(row.outputBytes) }}</span><br>
            </div>
            <n-space justify="end" style="width: 100%">
              <n-dropdown trigger="hover" size="small" :options="operatorOptions"
                          @select="value => operatorSelect(value,row)" :render-label="operatorRenderLabel">
                <n-button size="tiny" :focusable="false" quaternary type="info">更多操作</n-button>
              </n-dropdown>

              <n-popconfirm
                  v-if="row.config.chargingType===2"
                  @positive-click="renewFunc(row)"
                  :positive-button-props="{loading:row.renewLoading}"
              >
                <template #trigger>
                  <n-button
                      size="tiny"
                      :focusable="false"
                      quaternary
                      type="info"
                  >续费
                  </n-button>
                </template>
                确认续费吗？
              </n-popconfirm>

              <n-button size="tiny" :focusable="false" quaternary type="success" @click="openUpdate(row)">
                编辑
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
            </n-space>
          </n-el>
        </n-grid-item>
      </n-grid>
    </AppCard>

    <AppCard :show-border="false">
      <n-pagination
          :page-size="state.table.search.size"
          :page="state.table.search.page"
          :item-count="state.table.total"
          :simple="true"
          :on-update-page="(val) => {state.table.search.page = val;refreshTable()}"
          :on-update-page-size="(val) => {state.table.search.size = val;refreshTable()}"
      />
    </AppCard>

    <Modal
        title="修改"
        :show="state.update.open"
        @on-confirm="updateFunc"
        @on-cancel="closeUpdate"
        :confirm-loading="state.update.loading"
    >
      <n-form
          ref="updateRef"
          :model="state.update.data"
          :rules="state.update.dataRules"
          :show-label="true"
          size="medium"
      >
        <n-form-item path="name" label="名称">
          <n-input v-model:value="state.update.data.name" placeholder="我的服务"></n-input>
        </n-form-item>
        <n-form-item path="targetHttps" label="内网协议">
          <n-radio-group v-model:value="state.update.data.targetHttps">
            <n-radio-button :value="0">HTTP</n-radio-button>
            <n-radio-button :value="1">HTTPS</n-radio-button>
          </n-radio-group>
        </n-form-item>
        <n-form-item path="targetIp" label="内网IP">
          <n-input v-model:value="state.update.data.targetIp" placeholder="127.0.0.1"></n-input>
        </n-form-item>
        <n-form-item path="targetPort" label="内网端口">
          <n-input v-model:value="state.update.data.targetPort" placeholder="80"></n-input>
        </n-form-item>
        <n-form-item path="domainPrefix" label="域名前缀">
          <n-input v-model:value="state.update.data.domainPrefix" placeholder="域名前缀">
            <template #suffix>
              {{ '.' + state.update.data.node.domain }}
            </template>
          </n-input>
        </n-form-item>
        <n-form-item label="加密(开启后，会增加一些延迟)">
          <n-select
              :options="[{label:'停用',value:2},{label:'启用',value:1}]"
              v-model:value="state.update.data.useEncryption"
          ></n-select>
        </n-form-item>
        <n-form-item label="压缩(开启后，会增加一些延迟)">
          <n-select
              :options="[{label:'停用',value:2},{label:'启用',value:1}]"
              v-model:value="state.update.data.useCompression"
          ></n-select>
        </n-form-item>
        <n-alert :show-icon="false" type="info">并发请求数很高的服务，推荐适量设置一下连接复用数量，一般情况设置为0</n-alert>
        <p/>
        <n-form-item label="连接复用数量">
          <n-input-number
              v-model:value="state.update.data.poolCount" :min="0"
              :max="state.update.data.node.maxPoolCount"
          ></n-input-number>
        </n-form-item>
        <n-collapse>
          <n-collapse-item :title="t('common.advanced')" name="advanced">
            <n-form-item :label="t('advanced.locations')">
              <n-input v-model:value="state.advanced.locationsStr" :placeholder="t('advanced.locationsHint')"/>
            </n-form-item>
            <n-form-item :label="t('advanced.hostHeaderRewrite')">
              <n-input v-model:value="state.advanced.hostHeaderRewrite"/>
            </n-form-item>
            <n-form-item :label="t('advanced.loadBalancerGroup')">
              <n-space v-if="state.update.data.loadBalancerGroupCode" align="center">
                <n-tag type="success" size="small" bordered>{{ state.update.data.loadBalancerGroupName || state.update.data.loadBalancerGroupCode }}</n-tag>
                <span style="font-size:0.85em;opacity:0.7">由负载均衡组统一管理，前往「负载均衡」页查看成员与密钥</span>
              </n-space>
              <n-tag v-else-if="state.advanced.loadBalancerGroup" type="warning" size="small" bordered>
                {{ state.advanced.loadBalancerGroup }}（旧版自由文本组）
              </n-tag>
              <span v-else style="font-size:0.85em;opacity:0.7">未加入组。HTTP/HTTPS 负载均衡组可在「负载均衡」页创建。</span>
            </n-form-item>
            <n-form-item :label="t('advanced.healthCheckType')">
              <n-select v-model:value="state.advanced.healthCheckType"
                        :options="[{label:t('advanced.healthCheckNone'),value:''},{label:t('advanced.healthCheckTcp'),value:'tcp'},{label:t('advanced.healthCheckHttp'),value:'http'}]"/>
            </n-form-item>
            <n-form-item :label="t('advanced.healthCheckPath')">
              <n-input v-model:value="state.advanced.healthCheckPath"/>
            </n-form-item>
            <n-form-item :label="t('advanced.healthCheckInterval')">
              <n-input-number v-model:value="state.advanced.healthCheckInterval" :min="0"/>
            </n-form-item>
            <n-form-item :label="t('advanced.healthCheckTimeout')">
              <n-input-number v-model:value="state.advanced.healthCheckTimeout" :min="0"/>
            </n-form-item>
            <n-form-item :label="t('advanced.healthCheckMaxFailed')">
              <n-input-number v-model:value="state.advanced.healthCheckMaxFailed" :min="0"/>
              <template #feedback>
                <span style="font-size:0.85em;opacity:0.7">{{ t('advanced.healthCheckMaxFailedHint') }}</span>
              </template>
            </n-form-item>
          </n-collapse-item>
        </n-collapse>
      </n-form>
    </Modal>

    <Modal
        title="白/黑名单"
        :show="state.admission.open"
        @on-confirm="admissionFunc"
        @on-cancel="closeAdmission"
        :confirm-loading="state.admission.loading"
    >
      <n-alert type="info">
        白名单：启用后，只有配置的IP允许访问
      </n-alert>
      <p></p>
      <n-switch v-model:value="state.admission.data.whiteEnable" :checked-value="1" :unchecked-value="2"
                :round="false">
        <template #checked>开启白名单</template>
        <template #unchecked>关闭白名单</template>
      </n-switch>
      <p></p>
      <n-input type="textarea" :autosize="{minRows:5,maxRows:20}" v-model:value="state.admission.white"
               :placeholder="`127.0.0.1\nxxx.xxx.xxx.xxx`"></n-input>
    </Modal>

    <Modal
        title="绑定域名"
        :show="state.domain.open"
        @on-confirm="domainFunc"
        @on-cancel="closeDomainModal"
        :confirm-loading="state.domain.loading"
    >
      <n-form
          ref="updateRef"
          :model="state.update.data"
          :rules="state.update.dataRules"
          :show-label="true"
          size="medium"
      >
        <n-alert type="info" v-if="state.domain.customEnable===1">
          请将域名解析到{{ state.domain.nodeAddress }}
        </n-alert>
        <n-alert type="warning" v-else>
          此隧道使用的节点不支持绑定域名
        </n-alert>
        <p></p>
        <div v-if="state.domain.allowDomainMatcher!==1">
          <n-alert type="warning">此隧道使用的节点不支持绑定泛域名</n-alert>
          <p/>
        </div>
        <n-switch
            v-model:value="state.domain.data.customForceHttps"
            :unchecked-value="0"
            :checked-value="1"
            :default-value="state.domain.data.customForceHttps"
            :round="false">
          <template #unchecked>关闭自动HTTPS</template>
          <template #checked>开启自动HTTPS</template>
        </n-switch>
        <p></p>
        <n-form-item path="customDomain" label="域名(空则移除绑定域名)">
          <n-input-group>
            <n-select
                :disabled="state.domain.allowDomainMatcher!==1"
                style="width: 120px"
                :options="[{label:'普通域名',value:0},{label:'泛域名',value:1}]"
                v-model:value="state.domain.data.domainMatcher"
            ></n-select>
            <n-input v-model:value="state.domain.data.customDomain" placeholder="www.example.com"></n-input>
          </n-input-group>
        </n-form-item>
        <n-alert type="info" show-icon>
          绑定后，通过此域名访问隧道：<strong>{{
            (state.domain.data.domainMatcher === 1 ? '*.' : '') + state.domain.data.customDomain
          }}</strong>
        </n-alert>
        <p/>
        <n-form-item path="certCode" label="引用证书(不设置，则使用默认TLS)">
          <n-select
              clearable
              filterable
              :loading="state.domain.certLoading"
              :options="certOptions"
              v-model:value="state.domain.data.certCode"
              placeholder="选择证书管理中的有效证书"
          ></n-select>
        </n-form-item>
        <n-alert type="warning" v-if="certMismatch" show-icon>
          证书域名与绑定域名不匹配
        </n-alert>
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

    <Modal
        title="转移隧道"
        :show="state.migrate.open"
        @on-confirm="migrateFunc"
        @on-cancel="closeMigrateModal"
        :confirm-loading="state.migrate.loading"
        width="400px"
    >
      <n-alert type="info">
        请注意，迁移到新的客户端后，请确认新的客户端依然能正常访问到内网目标地址
      </n-alert>
      <br>
      <n-form>
        <n-form-item label="新客户端" path="clientCode">
          <n-select
              :options="state.clients"
              label-field="name"
              value-field="code"
              v-model:value="state.migrate.data.clientCode"
              :default-value="state.migrate.data.clientCode"
              placeholder="请选择目标客户端"
          ></n-select>
        </n-form-item>
      </n-form>
    </Modal>

    <Modal
        title="导出 frpc 配置"
        :show="state.exportFrpc.open"
        confirm-text="下载配置"
        cancel-text="关闭"
        @on-confirm="downloadExportFrpc"
        @on-cancel="closeExportFrpc"
        :confirm-loading="state.exportFrpc.loading"
        width="640px"
    >
      <n-alert type="info" :bordered="false">
        适用于 frpc 0.72+ 官方客户端：下载后运行 frpc -c {{ state.exportFrpc.filename || 'frpc.toml' }} 即可建立隧道，无需 gostc 客户端。配置含访问凭据，请妥善保管。
      </n-alert>
      <n-alert type="warning" :bordered="false" style="margin-top: 8px">
        使用官方 frpc 运行期间，面板的「客户端在线 / 隧道健康」状态不适用（官方 frpc 不向面板上报状态），请以实际连通性为准。
      </n-alert>
      <p></p>
      <n-spin :show="state.exportFrpc.loading">
        <n-input
            type="textarea"
            :value="state.exportFrpc.content"
            readonly
            :autosize="{minRows: 8, maxRows: 18}"
            style="font-family: monospace"
        ></n-input>
      </n-spin>
      <n-space justify="end" style="margin-top: 8px">
        <n-button size="small" type="info" :focusable="false" @click="copyExportFrpc">复制配置</n-button>
      </n-space>
    </Modal>
  </div>
</template>

<style scoped lang="scss">

</style>