<script setup>
import {computed, onBeforeMount, ref, watch} from "vue";
import {
  apiAdminDashboardClientForwardObsDate,
  apiAdminDashboardClientHostObsDate,
  apiAdminDashboardClientObsDate,
  apiAdminDashboardClientTunnelObsDate,
  apiAdminDashboardCount,
  apiAdminDashboardNodeObs,
  apiAdminDashboardNodeObsDate,
  apiAdminDashboardUserObs,
  apiAdminDashboardUserObsDate
} from "../../../api/admin/dashboard.js";
import {flowFormat} from "../../../utils/flow.js";
import AppCard from "../../../layout/components/AppCard.vue";
import RankList from "../../../components/RankList.vue";
import DatePicker from "../../../components/DatePicker.vue";
import moment from "moment";

const state = ref({
  count: {
    client: 0,
    clientOnline: 0,
    node: 0,
    nodeOnline: 0,
    host: 0,
    forward: 0,
    tunnel: 0,
    proxy: 0,
    p2p: 0,
    user: 0,
    inputBytes: 0,
    outputBytes: 0,
    checkInTotal: 0,
  },
  userObs: [],
  nodeObs: [],
  userObsDate: [],
  nodeObsDate: [],
  clientObsDate: [],
  clientHostObsDate: [],
  clientForwardObsDate: [],
  clientTunnelObsDate: [],
  rankTab: 'node',
  rankDate: new Date(),
  monthTab: 'node',
})

const nodeObsFunc = async () => {
  try {
    let res = await apiAdminDashboardNodeObs()
    state.value.nodeObs = res.data || []
  } finally {

  }
}
const userObsFunc = async () => {
  try {
    let res = await apiAdminDashboardUserObs()
    state.value.userObs = res.data || []
  } finally {

  }
}

const nodeObsDateFunc = async (date) => {
  try {
    if (date) {
      date = moment(date).format('yyyy-MM-DD')
    }
    let res = await apiAdminDashboardNodeObsDate(date)
    state.value.nodeObsDate = res.data || []
  } finally {

  }
}
const userObsDateFunc = async (date) => {
  try {
    if (date) {
      date = moment(date).format('yyyy-MM-DD')
    }
    let res = await apiAdminDashboardUserObsDate(date)
    state.value.userObsDate = res.data || []
  } finally {

  }
}

const clientObsDateFunc = async (date) => {
  try {
    if (date) {
      date = moment(date).format('yyyy-MM-DD')
    }
    let res = await apiAdminDashboardClientObsDate(date)
    state.value.clientObsDate = res.data || []
  } finally {

  }
}

const clientHostObsDateFunc = async (date) => {
  try {
    if (date) {
      date = moment(date).format('yyyy-MM-DD')
    }
    let res = await apiAdminDashboardClientHostObsDate(date)
    state.value.clientHostObsDate = res.data || []
  } finally {

  }
}

const clientForwardObsDateFunc = async (date) => {
  try {
    if (date) {
      date = moment(date).format('yyyy-MM-DD')
    }
    let res = await apiAdminDashboardClientForwardObsDate(date)
    state.value.clientForwardObsDate = res.data || []
  } finally {

  }
}

const clientTunnelObsDateFunc = async (date) => {
  try {
    if (date) {
      date = moment(date).format('yyyy-MM-DD')
    }
    let res = await apiAdminDashboardClientTunnelObsDate(date)
    state.value.clientTunnelObsDate = res.data || []
  } finally {

  }
}

const countFunc = async () => {
  try {
    let res = await apiAdminDashboardCount()
    state.value.count = res.data
  } finally {

  }
}

// 今日排行：六类页签共享日期选择，切换页签按当前日期请求
const rankTabs = [
  {key: 'node', label: '节点', func: nodeObsDateFunc, data: 'nodeObsDate', nameField: 'name', showOnline: true},
  {key: 'user', label: '用户', func: userObsDateFunc, data: 'userObsDate', nameField: 'account', showOnline: false},
  {key: 'client', label: '客户端', func: clientObsDateFunc, data: 'clientObsDate', nameField: 'name', showOnline: true},
  {key: 'host', label: '域名解析', func: clientHostObsDateFunc, data: 'clientHostObsDate', nameField: 'name', showOnline: false},
  {key: 'forward', label: '端口转发', func: clientForwardObsDateFunc, data: 'clientForwardObsDate', nameField: 'name', showOnline: false},
  {key: 'tunnel', label: '私有隧道', func: clientTunnelObsDateFunc, data: 'clientTunnelObsDate', nameField: 'name', showOnline: false},
]
const activeRank = computed(() => rankTabs.find(t => t.key === state.value.rankTab) || rankTabs[0])
const rankItems = computed(() => state.value[activeRank.value.data] || [])
const onRankDate = (date) => {
  state.value.rankDate = date
  activeRank.value.func(date)
}
watch(() => state.value.rankTab, () => {
  activeRank.value.func(state.value.rankDate)
})

// 近30天排行
const monthTabs = [
  {key: 'node', label: '节点', data: 'nodeObs', nameField: 'name', showOnline: true},
  {key: 'user', label: '用户', data: 'userObs', nameField: 'account', showOnline: false},
]
const activeMonth = computed(() => monthTabs.find(t => t.key === state.value.monthTab) || monthTabs[0])
const monthItems = computed(() => state.value[activeMonth.value.data] || [])

// Hero KPI
const nodeRate = computed(() => state.value.count.node > 0
    ? Math.round(state.value.count.nodeOnline / state.value.count.node * 100) : 0)
const clientRate = computed(() => state.value.count.client > 0
    ? Math.round(state.value.count.clientOnline / state.value.count.client * 100) : 0)

const scaleItems = computed(() => [
  {label: '域名解析', value: state.value.count.host},
  {label: '端口转发', value: state.value.count.forward},
  {label: '私有隧道', value: state.value.count.tunnel},
  {label: '代理隧道', value: state.value.count.proxy},
  {label: 'P2P隧道', value: state.value.count.p2p},
])

// 今日流量 IN/OUT 占比（流量 tile 的比例条）
const flowInPct = computed(() => {
  const total = (state.value.count.inputBytes || 0) + (state.value.count.outputBytes || 0)
  return total > 0 ? Math.round(state.value.count.inputBytes / total * 100) : 0
})

onBeforeMount(() => {
  nodeObsFunc()
  userObsFunc()
  let date = new Date()
  nodeObsDateFunc(date)
  userObsDateFunc(date)
  clientObsDateFunc(date)
  clientHostObsDateFunc(date)
  clientForwardObsDateFunc(date)
  clientTunnelObsDateFunc(date)
  countFunc()
})

</script>

<template>
  <div>
    <AppCard :show-border="false">
      <!-- 实时概览：四张 hero tile 固定一行 -->
      <div class="section-title">实时概览</div>
      <n-grid cols="4" :x-gap="12" :y-gap="12">
        <n-grid-item>
          <div class="hero-tile">
            <div class="hero-label">节点在线</div>
            <div class="hero-value">
              {{ state.count.nodeOnline }}<span class="hero-sub">/ {{ state.count.node }}</span>
            </div>
            <div class="hero-viz">
              <n-progress type="line" :percentage="nodeRate" :height="6" :border-radius="3"
                          :show-indicator="false" color="var(--success-color, #18a058)"/>
              <div class="hero-foot">在线率 {{ nodeRate }}%</div>
            </div>
          </div>
        </n-grid-item>
        <n-grid-item>
          <div class="hero-tile">
            <div class="hero-label">客户端在线</div>
            <div class="hero-value">
              {{ state.count.clientOnline }}<span class="hero-sub">/ {{ state.count.client }}</span>
            </div>
            <div class="hero-viz">
              <n-progress type="line" :percentage="clientRate" :height="6" :border-radius="3"
                          :show-indicator="false" color="var(--success-color, #18a058)"/>
              <div class="hero-foot">在线率 {{ clientRate }}%</div>
            </div>
          </div>
        </n-grid-item>
        <n-grid-item>
          <div class="hero-tile">
            <div class="hero-label">今日流量</div>
            <div class="hero-flow">
              <div class="flow-line">
                <span class="flow-dir in">↓</span>
                <span class="flow-num">{{ flowFormat(state.count.inputBytes) }}</span>
              </div>
              <div class="flow-line">
                <span class="flow-dir out">↑</span>
                <span class="flow-num">{{ flowFormat(state.count.outputBytes) }}</span>
              </div>
            </div>
            <div class="hero-viz">
              <div class="flow-bar">
                <span class="in" :style="{width: flowInPct + '%'}"></span>
                <span class="out" :style="{width: (100 - flowInPct) + '%'}"></span>
              </div>
              <div class="hero-foot">下行 {{ flowInPct }}% · 上行 {{ 100 - flowInPct }}%</div>
            </div>
          </div>
        </n-grid-item>
        <n-grid-item>
          <div class="hero-tile">
            <div class="hero-label">用户总数</div>
            <div class="hero-value">{{ state.count.user }}</div>
            <div class="hero-viz">
              <div class="hero-foot checkin">今日签到 <b>{{ state.count.checkInTotal }}</b> 人</div>
            </div>
          </div>
        </n-grid-item>
      </n-grid>

      <!-- 资源规模 -->
      <div class="section-title">资源规模</div>
      <n-grid cols="2 400:3 800:5" :x-gap="8" :y-gap="8" responsive="screen">
        <n-grid-item v-for="item in scaleItems" :key="item.label">
          <div class="scale-chip">
            <div class="scale-value">{{ item.value }}</div>
            <div class="scale-label">{{ item.label }}</div>
          </div>
        </n-grid-item>
      </n-grid>

      <!-- 流量排行：两卡头部等高，页签起点水平对齐 -->
      <div class="section-title">流量排行</div>
      <n-grid cols="1 900:2" :x-gap="12" :y-gap="12" responsive="screen">
        <n-grid-item>
          <n-card size="small" :content-style="{padding: '6px 16px !important'}">
            <template #header>
              <div class="rank-header">
                <span>今日流量排行 ( IN | OUT )</span>
                <DatePicker :max-value="new Date()" @on-before="onRankDate" @on-after="onRankDate"></DatePicker>
              </div>
            </template>
            <n-tabs v-model:value="state.rankTab" size="small" type="line" animated>
              <n-tab-pane v-for="tab in rankTabs" :key="tab.key" :name="tab.key" :tab="tab.label">
                <RankList :items="rankItems" :name-field="tab.nameField" :show-online="tab.showOnline"
                          :height="380"/>
              </n-tab-pane>
            </n-tabs>
          </n-card>
        </n-grid-item>
        <n-grid-item>
          <n-card size="small" :content-style="{padding: '6px 16px !important'}">
            <template #header>
              <div class="rank-header">
                <span>流量排行 ( IN | OUT )</span>
                <n-tag size="small" :bordered="false" type="info">近30天</n-tag>
              </div>
            </template>
            <n-tabs v-model:value="state.monthTab" size="small" type="segment" animated>
              <n-tab-pane v-for="tab in monthTabs" :key="tab.key" :name="tab.key" :tab="tab.label">
                <RankList :items="monthItems" :name-field="tab.nameField" :show-online="tab.showOnline"
                          :height="380"/>
              </n-tab-pane>
            </n-tabs>
          </n-card>
        </n-grid-item>
      </n-grid>
    </AppCard>
  </div>
</template>

<style scoped lang="scss">
.section-title {
  margin: 16px 0 8px;
  font-size: 13px;
  font-weight: 600;
  color: var(--text-color-3, #999);

  &:first-child {
    margin-top: 0;
  }
}

.hero-tile {
  display: flex;
  flex-direction: column;
  min-height: 132px;
  padding: 14px 16px;
  border: 1px solid var(--border-color);
  border-radius: var(--border-radius);
  background: var(--card-color);
  box-shadow: 0 1px 2px rgba(0, 0, 0, .04);
  box-sizing: border-box;

  .hero-label {
    font-size: 13px;
    color: var(--text-color-3, #999);
  }

  .hero-value {
    margin: 6px 0 8px;
    font-size: 26px;
    font-weight: 700;
    line-height: 1.2;

    .hero-sub {
      font-size: 14px;
      font-weight: 400;
      color: var(--text-color-3, #999);
      margin-left: 4px;
    }
  }

  .hero-flow {
    flex: 1;
    display: flex;
    flex-direction: column;
    justify-content: center;
    gap: 2px;
    margin: 4px 0;

    .flow-line {
      display: flex;
      align-items: baseline;
      gap: 6px;
    }

    .flow-dir {
      font-size: 13px;
      font-weight: 700;

      &.in {
        color: var(--info-color, #2299dd);
      }

      &.out {
        color: var(--success-color, #18a058);
      }
    }

    .flow-num {
      font-size: 16px;
      font-weight: 700;
    }
  }

  // 可视化脚注统一沉底，保证四卡底边对齐
  .hero-viz {
    margin-top: auto;
  }

  .hero-foot {
    margin-top: 6px;
    font-size: 12px;
    color: var(--text-color-3, #999);

    &.checkin {
      margin-top: 0;
      padding-top: 8px;
      border-top: 1px dashed var(--border-color);

      b {
        color: var(--primary-color, #2299dd);
        font-size: 14px;
      }
    }
  }

  .flow-bar {
    display: flex;
    height: 6px;
    border-radius: 3px;
    overflow: hidden;
    background: var(--action-color);

    .in {
      background: var(--info-color, #2299dd);
    }

    .out {
      background: var(--success-color, #18a058);
    }
  }
}

.scale-chip {
  padding: 8px 12px;
  border-radius: var(--border-radius);
  background: var(--action-color);

  .scale-value {
    font-size: 18px;
    font-weight: 600;
    line-height: 1.4;
  }

  .scale-label {
    margin-top: 2px;
    font-size: 12px;
    color: var(--text-color-3, #999);
  }
}

.rank-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 8px;
  min-height: 28px;
}

:deep(.n-card) {
  border: none;
}

// 窄屏四列降级：压缩内边距与字号，保证一行不溢出
@media screen and (max-width: 768px) {
  .hero-tile {
    min-height: 110px;
    padding: 10px;

    .hero-value {
      font-size: 20px;
    }

    .hero-flow .flow-num {
      font-size: 13px;
    }

    .hero-foot {
      font-size: 11px;
    }
  }
}
</style>
