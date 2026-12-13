<script setup>
import {h, onBeforeMount, ref} from "vue";
import {
  apiNormalGostClientP2PDelete,
  apiNormalGostClientP2PEnable,
  apiNormalGostClientP2PMigrate,
  apiNormalGostClientP2PPage,
  apiNormalGostClientP2PRenew,
  apiNormalGostClientP2PUpdate,
  apiNormalGostClientP2PNatCheck,
  apiNormalGostClientP2PExportFrpc
} from "../../../api/normal/gost_client_p2p.js";
import AppCard from "../../../layout/components/AppCard.vue";
import SearchCard from "../../../layout/components/SearchCard.vue";
import SearchItem from "../../../layout/components/SearchItem.vue";
import router from "../../../router/index.js";
import {regexpRule, requiredRule} from "../../../utils/formDataRule.js";
import {regexpLocalIp, regexpPort} from "../../../utils/regexp.js";
import Modal from "../../../components/Modal.vue";
import {cLimiterText, configText, limitTotalText, limiterText, rLimiterText, connRateText} from "../gost_client_forward/index.js";
import Empty from "../../../components/Empty.vue";
import Alert from "../../../icon/alert.vue";
import Online from "../../../icon/online.vue";
import {configExpText} from "../gost_client_host/index.js";
import {copyToClipboard} from "../../../utils/copy.js";
import {NButton, NSpace} from "naive-ui";
import {apiNormalGostClientList} from "../../../api/normal/gost_client.js";
import {useI18n} from "vue-i18n";

const {t} = useI18n()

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
      forward: 0,
      useEncryption: 1,
      useCompression: 1,
      poolCount: 0,
    },
    dataRules: {
      name: requiredRule('请输入名称'),
      targetIp: regexpRule(regexpLocalIp, '内网IP格式错误'),
      targetPort: regexpRule(regexpPort, '内网端口格式错误'),
    },
    open: false,
    loading: false,
  },
  look: {
    open: false,
    key: '',
  },
  clients:[],
  migrate: {
    open: false,
    data: {
      code: '',
      clientCode: '',
    },
    loading: false,
  },
  nat: {
    open: false,
    loading: false,
    data: {
      stunServers: [],
      natType: '',
      directAdvice: '',
      relayFallback: false,
      relayBytes: 0,
    },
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
    let res = await apiNormalGostClientP2PPage(state.value.table.search)
    state.value.table.list = res.data.list
    state.value.table.total = res.data.total
  } finally {
    state.value.table.searchLoading = false
  }
}

const openCreate = () => {
  router.push({name: 'NormalGostClientP2PCreate'})
}

const openUpdate = (row) => {
  state.value.update.data = JSON.parse(JSON.stringify(row))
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
        await apiNormalGostClientP2PUpdate(state.value.update.data)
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
    await apiNormalGostClientP2PEnable({code: row.code, enable: enable})
    refreshTable()
  } finally {
    row.enableLoading = false
  }
}

const renewFunc = async (row) => {
  try {
    row.renewLoading = true
    await apiNormalGostClientP2PRenew({code: row.code})
    refreshTable()
  } finally {
    row.renewLoading = false
  }
}

const deleteFunc = async (row) => {
  try {
    await apiNormalGostClientP2PDelete({code: row.code})
    searchTable()
  } finally {
  }
}


const openLookFunc = (row) => {
  state.value.look.open = true
  state.value.look.key = row.vKey
}

const copyFunc = () => {
  copyToClipboard(state.value.look.key).then(() => {
    $message.create('已复制到剪切板', {
      type: "success",
      closable: true,
      duration: 1500,
    })
  }).catch(err => {
    $message.create('复制失败' + err, {
      type: "error",
      closable: true,
      duration: 1500,
    })
  })
  state.value.look.open = false
}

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
    await apiNormalGostClientP2PMigrate(state.value.migrate.data)
    closeMigrateModal()
    refreshTable()
  } finally {
    state.value.migrate.loading = false
  }
}

const openExportFrpc = async (row) => {
  state.value.exportFrpc = {open: true, loading: true, code: row.code, content: '', filename: '', nodeAddress: ''}
  try {
    const res = await apiNormalGostClientP2PExportFrpc({code: row.code})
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
})

const generateCmdString = () => {
  let tls = ' --tls=false'
  if (window.location.protocol.indexOf('https') > -1) {
    tls = ''
  }
  return './gostc' + tls + ' -addr ' + window.location.host + ' -p2p -vts aaaaaa:8080,bbbbbb:8081'
}

const openNatModal = async (row) => {
  state.value.nat.open = true
  state.value.nat.loading = true
  state.value.nat.data = {stunServers: [], natType: '', directAdvice: '', relayFallback: false, relayBytes: 0}
  try {
    const res = await apiNormalGostClientP2PNatCheck({code: row.code, natType: row.natType || ''})
    state.value.nat.data = res.data || {}
  } finally {
    state.value.nat.loading = false
  }
}

const operatorOptions = [
  {
    label: '访问密钥',
    key: 'look',
    disabled: false,
    func:openLookFunc,
  },
  {
    label: 'NAT预检',
    key: 'nat',
    disabled: false,
    func: openNatModal,
  },
  {
    label: '转移隧道',
    key: 'migrate',
    disabled: false,
    func:openMigrateModal,
  },
  {
    label: '导出 frpc 配置',
    key: 'exportFrpc',
    disabled: false,
    func: openExportFrpc,
  },
]
const operatorSelect = (key,row)=>{
  for (let i=0;i<operatorOptions.length;i++){
    if (operatorOptions[i].key===key){
      operatorOptions[i].func(row)
      return
    }
  }
}

const operatorRenderLabel = (option)=>{
  return h(NButton,{
    text:true,
    size:"tiny",
    focusable:false,
    type:"info",
  },{
    default:()=> option.label,
  })
}
</script>

<template>
  <div>
    <AppCard :show-border="false">
      <n-alert type="info">
        访客端运行命令：
        <div>{{ generateCmdString() }}</div>
        <div>含义：当前有两条P2P隧道，他们的访问密钥分别为aaaaaa、bbbbbb，访客端运行后，会把aaaaaa密钥的隧道配置的内网服务在访客端设备开启监听8080端口，访问8080端口就相当于访问隧道指向的内网服务，bbbbbb密钥的隧道同理</div>
        <div>其他问题：Linux可能会碰到权限问题，执行以下命令解决：sudo chmod +x gostc</div>
      </n-alert>
    </AppCard>
    <AppCard :show-border="false">
      <n-alert type="info">
        P2P隧道的方案采用的frp的stcp和xtcp组合，直连失败时，会使用节点转发，转发速率受套餐速率限制，直连成功则不受速率限制
      </n-alert>
    </AppCard>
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
                  <span style="font-weight: bold">{{ row.name }}</span>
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
              <span>速率：{{ limiterText(row.config.limiter) }}</span><br>
              <span>并发：{{ rLimiterText(row.config.rLimiter) }}</span><br>
              <span>连接速率：{{ connRateText(row.config.connRate) }}</span><br>
              <span>流量包：{{ limitTotalText(row.config.limitTotal) }}</span><br>
              <span>套餐：{{ configText(row.config) }}</span><br>
              <span>中继转发：{{ (row.node.p2pDisableForward !== 1 && row.forward === 1) ? '生效' : '失效' }}</span><br>
              <span>到期时间：{{ configExpText(row.config) }}</span><br>
            </div>
            <n-space justify="end" style="width: 100%">
              <n-dropdown trigger="hover" size="small" :options="operatorOptions" @select="value => operatorSelect(value,row)" :render-label="operatorRenderLabel">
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

    <Modal title="访问密钥" :show="state.look.open"
           @on-confirm="copyFunc"
           confirm-text="复制"
           cancel-text="关闭"
           @on-cancel="state.look.open = false"
           :auto-focus="false"
    >
      <n-p>{{ state.look.key }}</n-p>
    </Modal>

    <Modal title="NAT预检" :show="state.nat.open"
           confirm-text=""
           cancel-text="关闭"
           @on-cancel="state.nat.open = false"
           mask-close
           width="480px"
    >
      <n-spin :show="state.nat.loading">
        <n-space vertical :size="12">
          <n-alert type="info" :show-icon="false">
            NAT类型决定直连打洞成功率；直连失败时由节点中继保底（中继流量受套餐速率限制）。
          </n-alert>
          <div><strong>NAT类型：</strong>
            <n-tag size="small" :type="state.nat.data.natType==='SymmetricNAT' ? 'warning' : 'success'">
              {{ state.nat.data.natType || '未知' }}
            </n-tag>
          </div>
          <div><strong>直连建议：</strong>{{ state.nat.data.directAdvice || '-' }}</div>
          <div><strong>中继保底：</strong>
            <n-tag size="small" :type="state.nat.data.relayFallback ? 'success' : 'default'">
              {{ state.nat.data.relayFallback ? '已启用' : '未启用' }}
            </n-tag>
          </div>
          <div><strong>累计中继流量：</strong>{{ state.nat.data.relayBytes || 0 }} 字节</div>
          <div v-if="state.nat.data.stunServers && state.nat.data.stunServers.length">
            <strong>STUN服务器：</strong>
            <n-tag v-for="s in state.nat.data.stunServers" :key="s" size="small" style="margin-right:6px">{{ s }}</n-tag>
          </div>
        </n-space>
      </n-spin>
    </Modal>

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
        <n-form-item path="targetIp" label="内网IP">
          <n-input v-model:value="state.update.data.targetIp" placeholder="127.0.0.1"></n-input>
        </n-form-item>
        <n-form-item path="targetPort" label="内网端口">
          <n-input v-model:value="state.update.data.targetPort" placeholder="80"></n-input>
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
        <n-form-item path="forward" label="是否中继">
          <n-switch
              v-model:value="state.update.data.forward"
              :unchecked-value="0"
              :checked-value="1"
              :round="false"
          >
            <template #unchecked>禁用中继</template>
            <template #checked>启用中继</template>
          </n-switch>
        </n-form-item>
        <n-alert type="warning" v-if="state.update.data?.node?.p2pDisableForward===1">
          该隧道使用的节点已禁止中继转发，启用中继无效
        </n-alert>
      </n-form>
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