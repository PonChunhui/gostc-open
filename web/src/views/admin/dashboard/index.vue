<script setup>
import {computed, nextTick, onBeforeMount, onBeforeUnmount, onMounted, ref, watch} from "vue";
import * as echarts from "echarts";
import {
  apiAdminDashboardClientForwardObsDate,
  apiAdminDashboardClientHostObsDate,
  apiAdminDashboardClientObsDate,
  apiAdminDashboardClientTunnelObsDate,
  apiAdminDashboardCount,
  apiAdminDashboardNodeObs,
  apiAdminDashboardNodeObsDate,
  apiAdminDashboardTrend,
  apiAdminDashboardUserObs,
  apiAdminDashboardUserObsDate
} from "../../../api/admin/dashboard.js";
import {flowFormat} from "../../../utils/flow.js";
import {barOption, bytesText, lineOption, CHART_COLORS} from "../../../utils/chartTheme.js";
import AppCard from "../../../layout/components/AppCard.vue";
import StatCard from "../../../components/StatCard.vue";
import RankList from "../../../components/RankList.vue";
import DatePicker from "../../../components/DatePicker.vue";
import moment from "moment";

const state = ref({
  count: {
    client: 0, clientOnline: 0, node: 0, nodeOnline: 0,
    host: 0, forward: 0, tunnel: 0, proxy: 0, p2p: 0,
    user: 0, inputBytes: 0, outputBytes: 0, checkInTotal: 0,
  },
  trend: {weeklyTraffic: [], recharge: [], income: {total: 0, month: 0, week: 0, day: 0}},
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
  let res = await apiAdminDashboardNodeObs()
  state.value.nodeObs = res.data || []
}
const userObsFunc = async () => {
  let res = await apiAdminDashboardUserObs()
  state.value.userObs = res.data || []
}
const nodeObsDateFunc = async (date) => {
  let d = date ? moment(date).format('yyyy-MM-DD') : ''
  let res = await apiAdminDashboardNodeObsDate(d)
  state.value.nodeObsDate = res.data || []
}
const userObsDateFunc = async (date) => {
  let d = date ? moment(date).format('yyyy-MM-DD') : ''
  let res = await apiAdminDashboardUserObsDate(d)
  state.value.userObsDate = res.data || []
}
const clientObsDateFunc = async (date) => {
  let d = date ? moment(date).format('yyyy-MM-DD') : ''
  let res = await apiAdminDashboardClientObsDate(d)
  state.value.clientObsDate = res.data || []
}
const clientHostObsDateFunc = async (date) => {
  let d = date ? moment(date).format('yyyy-MM-DD') : ''
  let res = await apiAdminDashboardClientHostObsDate(d)
  state.value.clientHostObsDate = res.data || []
}
const clientForwardObsDateFunc = async (date) => {
  let d = date ? moment(date).format('yyyy-MM-DD') : ''
  let res = await apiAdminDashboardClientForwardObsDate(d)
  state.value.clientForwardObsDate = res.data || []
}
const clientTunnelObsDateFunc = async (date) => {
  let d = date ? moment(date).format('yyyy-MM-DD') : ''
  let res = await apiAdminDashboardClientTunnelObsDate(d)
  state.value.clientTunnelObsDate = res.data || []
}
const countFunc = async () => {
  let res = await apiAdminDashboardCount()
  state.value.count = res.data
}
const trendFunc = async () => {
  let res = await apiAdminDashboardTrend()
  state.value.trend = res.data || {weeklyTraffic: [], recharge: [], income: {total: 0, month: 0, week: 0, day: 0}}
  await nextTick()
  renderCharts()
}

// 今日排行：六类页签共享日期选择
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

const monthTabs = [
  {key: 'node', label: '节点', data: 'nodeObs', nameField: 'name', showOnline: true},
  {key: 'user', label: '用户', data: 'userObs', nameField: 'account', showOnline: false},
]
const activeMonth = computed(() => monthTabs.find(t => t.key === state.value.monthTab) || monthTabs[0])
const monthItems = computed(() => state.value[activeMonth.value.data] || [])

// ---- KPI（沿用现有统计口径，不新增业务字段）----
const nodeRate = computed(() => state.value.count.node > 0
    ? Math.round(state.value.count.nodeOnline / state.value.count.node * 100) : 0)
const clientRate = computed(() => state.value.count.client > 0
    ? Math.round(state.value.count.clientOnline / state.value.count.client * 100) : 0)
const tunnelTotal = computed(() =>
    (state.value.count.host || 0) + (state.value.count.forward || 0) + (state.value.count.tunnel || 0)
    + (state.value.count.proxy || 0) + (state.value.count.p2p || 0))
const todayTotalBytes = computed(() => (state.value.count.inputBytes || 0) + (state.value.count.outputBytes || 0))

// 今日流量较昨日涨跌（近7天流量序列末两位）
const trafficTrend = computed(() => {
  const list = state.value.trend.weeklyTraffic || []
  if (list.length < 2) return {text: '', up: true}
  const today = list[list.length - 1].total || 0
  const yesterday = list[list.length - 2].total || 0
  if (yesterday === 0) return {text: today > 0 ? '+100%' : '0%', up: today >= 0}
  const pct = Math.round((today - yesterday) / yesterday * 100)
  return {text: (pct >= 0 ? '+' : '') + pct + '%', up: pct >= 0}
})

const kpiCards = computed(() => [
  {
    label: '节点在线', value: `${state.value.count.nodeOnline}`,
    sub: `/ ${state.value.count.node}`, color: '#1677ff',
    icon: 'M512 64C280.3 64 92.8 251.5 92.8 483.2S280.3 902.4 512 902.4s419.2-187.5 419.2-419.2S743.7 64 512 64z m0 128c161.1 0 291.2 130.1 291.2 291.2S673.1 774.4 512 774.4 220.8 644.3 220.8 483.2 350.9 192 512 192z',
  },
  {
    label: '客户端在线', value: `${state.value.count.clientOnline}`,
    sub: `/ ${state.value.count.client}`, color: '#13c2c2',
    icon: 'M832 128H192c-35.3 0-64 28.7-64 64v512c0 35.3 28.7 64 64 64h192v64H320v64h384v-64H448v-64h384c35.3 0 64-28.7 64-64V192c0-35.3-28.7-64-64-64z m0 576H192V192h640v512z',
  },
  {
    label: '用户总数', value: state.value.count.user, color: '#faad14',
    icon: 'M512 512c94.4 0 170.7-76.3 170.7-170.7S606.4 170.7 512 170.7s-170.7 76.2-170.7 170.6S417.6 512 512 512z m0 85.3c-141.4 0-256 114.6-256 256h512c0-141.4-114.6-256-256-256z',
  },
  {
    label: '隧道总数', value: tunnelTotal.value, color: '#52c41a',
    icon: 'M896 128H128c-35.3 0-64 28.7-64 64v640c0 35.3 28.7 64 64 64h768c35.3 0 64-28.7 64-64V192c0-35.3-28.7-64-64-64z m0 704H128V256h768v576z M256 384h512v64H256z m0 192h512v64H256z',
  },
  {
    label: '今日流量', value: bytesText(todayTotalBytes.value), color: '#f5222d',
    trend: trafficTrend.value.text, trendUp: trafficTrend.value.up,
    icon: 'M512 64l192 192h-128v256h-128V256H320z m0 896L320 768h128V512h128v256h128z',
  },
  {
    label: '今日签到', value: state.value.count.checkInTotal, color: '#722ed1',
    icon: 'M384 512l-60 60 148 148 288-288-60-60-228 228z M512 64C280.3 64 92.8 251.5 92.8 483.2S280.3 902.4 512 902.4s419.2-187.5 419.2-419.2S743.7 64 512 64z',
  },
])

const scaleItems = computed(() => [
  {label: '域名解析', value: state.value.count.host},
  {label: '端口转发', value: state.value.count.forward},
  {label: '私有隧道', value: state.value.count.tunnel},
  {label: '代理隧道', value: state.value.count.proxy},
  {label: 'P2P隧道', value: state.value.count.p2p},
])

const incomeItems = computed(() => [
  {label: '总收入', value: state.value.trend.income.total, color: '#1677ff'},
  {label: '月收入', value: state.value.trend.income.month, color: '#52c41a'},
  {label: '周收入', value: state.value.trend.income.week, color: '#faad14'},
  {label: '日收入', value: state.value.trend.income.day, color: '#f5222d'},
])

// ---- 图表（echarts）----
const trafficChartRef = ref(null)
const rechargeChartRef = ref(null)
let trafficChart = null
let rechargeChart = null

const renderCharts = () => {
  // 本周流量：上行/下行柱状
  if (trafficChartRef.value) {
    if (!trafficChart) trafficChart = echarts.init(trafficChartRef.value)
    const list = state.value.trend.weeklyTraffic || []
    trafficChart.setOption(barOption({
      dates: list.map(d => d.date),
      series: [
        {name: '下行流量', data: list.map(d => d.input)},
        {name: '上行流量', data: list.map(d => d.output)},
      ],
      yFormatter: (v) => bytesText(v),
    }), true)
  }
  // 充值统计：近15天金额折线
  if (rechargeChartRef.value) {
    if (!rechargeChart) rechargeChart = echarts.init(rechargeChartRef.value)
    const list = state.value.trend.recharge || []
    const option = lineOption({
      dates: list.map(d => d.date),
      series: [{name: '充值金额', data: list.map(d => d.amount)}],
      area: true,
      yFormatter: (v) => '¥' + v,
    })
    option.color = [CHART_COLORS[0]]
    rechargeChart.setOption(option, true)
  }
}

const resizeHandler = () => {
  trafficChart && trafficChart.resize()
  rechargeChart && rechargeChart.resize()
}

const refreshing = ref(false)
const refreshAll = async () => {
  try {
    refreshing.value = true
    await Promise.all([countFunc(), trendFunc()])
  } finally {
    refreshing.value = false
  }
}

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
  trendFunc()
})

onMounted(() => {
  window.addEventListener('resize', resizeHandler)
  renderCharts()
})

onBeforeUnmount(() => {
  window.removeEventListener('resize', resizeHandler)
  trafficChart && trafficChart.dispose()
  rechargeChart && rechargeChart.dispose()
  trafficChart = null
  rechargeChart = null
})

</script>

<template>
  <div class="workbench">
    <!-- 页头：标题 + 刷新（对齐竞品工作台） -->
    <div class="page-head">
      <span class="page-title">工作台</span>
      <n-button size="small" type="primary" :loading="refreshing" :focusable="false" @click="refreshAll">
        刷新
      </n-button>
    </div>

    <!-- KPI 卡行：对齐竞品工作台 6 卡布局 -->
    <n-grid cols="1 s:2 m:3 l:6" :x-gap="12" :y-gap="12" responsive="screen">
      <n-grid-item v-for="c in kpiCards" :key="c.label" style="height:100%">
        <StatCard :label="c.label" :value="c.value" :sub="c.sub" :icon="c.icon" :color="c.color"
                  :trend="c.trend || ''" :trend-up="c.trendUp !== false"/>
      </n-grid-item>
    </n-grid>

    <!-- 图表区 -->
    <n-grid cols="1 l:2" :x-gap="12" :y-gap="12" responsive="screen" style="margin-top:12px">
      <n-grid-item style="height:100%">
        <section class="panel">
          <header class="panel-header">本周流量统计</header>
          <div ref="trafficChartRef" class="chart-box"></div>
          <footer class="panel-footer income-row">
            <div class="income-cell">
              <div class="income-label">总流量</div>
              <div class="income-value">{{ flowFormat(state.trend.weeklyTraffic.reduce((s, d) => s + d.total, 0)) }}</div>
            </div>
            <div class="income-cell">
              <div class="income-label">今日流量</div>
              <div class="income-value">{{ flowFormat(todayTotalBytes) }}</div>
            </div>
            <div class="income-cell">
              <div class="income-label">下行</div>
              <div class="income-value">{{ flowFormat(state.count.inputBytes) }}</div>
            </div>
            <div class="income-cell">
              <div class="income-label">上行</div>
              <div class="income-value">{{ flowFormat(state.count.outputBytes) }}</div>
            </div>
          </footer>
        </section>
      </n-grid-item>
      <n-grid-item style="height:100%">
        <section class="panel">
          <header class="panel-header">充值统计 · 过去15天充值金额统计</header>
          <div ref="rechargeChartRef" class="chart-box"></div>
          <footer class="panel-footer income-row">
            <div class="income-cell" v-for="item in incomeItems" :key="item.label">
              <div class="income-label">{{ item.label }}</div>
              <div class="income-value" :style="{color: item.color}">¥{{ item.value.toFixed(2) }}</div>
            </div>
          </footer>
        </section>
      </n-grid-item>
    </n-grid>

    <!-- 资源规模 -->
    <section class="panel panel-gap">
      <header class="panel-header">资源规模</header>
      <n-grid cols="2 s:3 m:5" :x-gap="8" :y-gap="8" responsive="screen">
        <n-grid-item v-for="item in scaleItems" :key="item.label">
          <div class="scale-chip">
            <div class="scale-value">{{ item.value }}</div>
            <div class="scale-label">{{ item.label }}</div>
          </div>
        </n-grid-item>
      </n-grid>
    </section>

    <!-- 流量排行 -->
    <n-grid cols="1 l:2" :x-gap="12" :y-gap="12" responsive="screen" style="margin-top:12px">
      <n-grid-item>
        <section class="panel">
          <header class="panel-header with-tool">
            <span>今日流量排行 ( IN | OUT )</span>
            <DatePicker :max-value="new Date()" @on-before="onRankDate" @on-after="onRankDate"></DatePicker>
          </header>
          <n-tabs v-model:value="state.rankTab" size="small" type="line" animated>
            <n-tab-pane v-for="tab in rankTabs" :key="tab.key" :name="tab.key" :tab="tab.label">
              <RankList :items="rankItems" :name-field="tab.nameField" :show-online="tab.showOnline" :height="380"/>
            </n-tab-pane>
          </n-tabs>
        </section>
      </n-grid-item>
      <n-grid-item>
        <section class="panel">
          <header class="panel-header with-tool">
            <span>流量排行 ( IN | OUT )</span>
            <n-tag size="small" :bordered="false" type="info">近30天</n-tag>
          </header>
          <n-tabs v-model:value="state.monthTab" size="small" type="segment" animated>
            <n-tab-pane v-for="tab in monthTabs" :key="tab.key" :name="tab.key" :tab="tab.label">
              <RankList :items="monthItems" :name-field="tab.nameField" :show-online="tab.showOnline" :height="380"/>
            </n-tab-pane>
          </n-tabs>
        </section>
      </n-grid-item>
    </n-grid>
  </div>
</template>

<style scoped lang="scss">
.workbench {
  /* 与 AppCard/SearchCard 一致的页面边距（本页为裸容器 + 卡片，需自带外边距） */
  margin: 20px;
  width: calc(100% - 40px);
  padding-bottom: 12px;
}

.page-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 12px;
}

.page-title {
  font-size: 16px;
  font-weight: 600;
  color: var(--text-color-1, #1f2225);
}

.panel {
  background: var(--card-color, #fff);
  border: 1px solid var(--border-color, #f0f0f0);
  border-radius: 10px;
  box-shadow: 0 1px 2px rgba(0, 0, 0, .04), 0 2px 6px rgba(0, 0, 0, .03);
  padding: 14px 16px 10px;
}

.panel-gap {
  margin-top: 12px;
}

.row-gap {
  margin-top: 12px;
}

.panel-header {
  font-size: 14px;
  font-weight: 600;
  color: var(--text-color-1, #1f2225);
  line-height: 22px;
  margin-bottom: 6px;
}

.panel-header.with-tool {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.chart-box {
  width: 100%;
  height: 260px;
}

.panel-footer {
  margin-top: 8px;
  padding-top: 10px;
  border-top: 1px solid var(--border-color, #f0f0f0);
}

.income-row {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: 8px;
}

.income-cell {
  text-align: center;
}

.income-label {
  font-size: 12px;
  color: var(--text-color-3, #999);
  line-height: 18px;
}

.income-value {
  font-size: 15px;
  font-weight: 600;
  line-height: 22px;
  color: var(--text-color-1, #1f2225);
}

.scale-chip {
  display: flex;
  flex-direction: column;
  align-items: center;
  padding: 10px 8px;
  background: var(--body-color, #f7f8fa);
  border-radius: 8px;
}

.scale-value {
  font-size: 20px;
  font-weight: 600;
  color: var(--text-color-1, #1f2225);
  line-height: 26px;
}

.scale-label {
  font-size: 12px;
  color: var(--text-color-3, #999);
  line-height: 18px;
}
</style>
