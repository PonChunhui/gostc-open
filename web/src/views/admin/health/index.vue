<script setup>
import {computed, h, onBeforeMount, ref} from "vue";
import {useI18n} from "vue-i18n";
import {NTag} from "naive-ui";
import {apiAdminHealthPage, apiAdminHealthOverview} from "../../../api/admin/health.js";
import AppCard from "../../../layout/components/AppCard.vue";
import SearchCard from "../../../layout/components/SearchCard.vue";
import SearchItem from "../../../layout/components/SearchItem.vue";

const {t} = useI18n()

const typeOptions = computed(() => [
  {key: 1, value: t('health.typeHost')},
  {key: 2, value: t('health.typeForward')},
  {key: 3, value: t('health.typeProxy')},
  {key: 4, value: t('health.typeTunnel')},
  {key: 5, value: t('health.typeP2P')},
])
const statusOptions = computed(() => [
  {key: 1, value: t('health.healthy')},
  {key: 2, value: t('health.abnormal')},
  {key: 0, value: t('health.unknown')},
])
const typeText = (v) => ({
  1: t('health.typeHost'), 2: t('health.typeForward'), 3: t('health.typeProxy'),
  4: t('health.typeTunnel'), 5: t('health.typeP2P'),
}[v] || t('common.unknown'))

const state = ref({
  overview: {total: 0, healthy: 0, abnormal: 0, unknown: 0, clientOffline: 0, unregistered: 0, backendBad: 0},
  table: {
    searchLoading: false,
    search: {page: 1, size: 10, userName: null, nodeName: null, tunnelType: null, healthStatus: null, keyword: null},
    list: [],
    total: 0,
    minWidth: 1400,
  },
})

const overviewCards = computed(() => [
  {label: t('health.total'), value: state.value.overview.total, type: 'default'},
  {label: t('health.healthy'), value: state.value.overview.healthy, type: 'success'},
  {label: t('health.abnormal'), value: state.value.overview.abnormal, type: 'error'},
  {label: t('health.unknown'), value: state.value.overview.unknown, type: 'default'},
  {label: t('health.clientOffline'), value: state.value.overview.clientOffline, type: 'warning'},
  {label: t('health.unregistered'), value: state.value.overview.unregistered, type: 'warning'},
  {label: t('health.backendBad'), value: state.value.overview.backendBad, type: 'error'},
])

const tableColumns = computed(() => [
  {
    title: t('health.tunnelName'), key: 'name', ellipsis: {tooltip: true}, minWidth: 180, render(row) {
      return h('div', {}, [
        h('div', {style: 'font-weight:500'}, row.name || '-'),
        h('div', {style: 'font-size:12px;color:#999'}, row.tunnelCode),
      ])
    }
  },
  {title: t('health.tunnelType'), key: 'tunnelType', width: 100, render: (row) => typeText(row.tunnelType)},
  {title: t('common.user'), key: 'account', width: 120, ellipsis: {tooltip: true}, render: (row) => row.account || row.userCode || '-'},
  {title: t('common.node'), key: 'nodeName', width: 120, ellipsis: {tooltip: true}, render: (row) => row.nodeName || row.nodeCode || '-'},
  {
    title: t('health.clientOnline'), key: 'clientOnline', width: 100, render(row) {
      return h(NTag, {size: 'small', type: row.clientOnline === 1 ? 'success' : 'error'}, {default: () => row.clientOnline === 1 ? t('health.online') : t('health.offline')})
    }
  },
  {
    title: t('health.tunnelRegistered'), key: 'tunnelRegistered', width: 90, render(row) {
      return h(NTag, {size: 'small', type: row.tunnelRegistered === 1 ? 'success' : 'warning'}, {default: () => row.tunnelRegistered === 1 ? t('health.registered') : t('health.notRegistered')})
    }
  },
  {
    title: t('health.backendReachable'), key: 'backendReachable', width: 100, render(row) {
      const map = {0: {type: 'default', text: t('health.reachableUnknown')}, 1: {type: 'success', text: t('health.reachableYes')}, 2: {type: 'error', text: t('health.reachableNo')}}
      const m = map[row.backendReachable] || map[0]
      return h(NTag, {size: 'small', type: m.type}, {default: () => m.text})
    }
  },
  {
    title: t('health.healthStatus'), key: 'healthStatus', width: 90, render(row) {
      const map = {0: {type: 'default', text: t('health.unknown')}, 1: {type: 'success', text: t('health.healthy')}, 2: {type: 'error', text: t('health.abnormal')}}
      const m = map[row.healthStatus] || map[0]
      return h(NTag, {size: 'small', type: m.type}, {default: () => m.text})
    }
  },
  {title: t('health.lastCheckAt'), key: 'lastCheckAt', width: 170, ellipsis: {tooltip: true}},
  {title: t('health.lastError'), key: 'lastError', ellipsis: {tooltip: true}, minWidth: 160},
])

const overviewFunc = async () => {
  const s = state.value.table.search
  const res = await apiAdminHealthOverview({userName: s.userName, nodeName: s.nodeName, tunnelType: s.tunnelType})
  if (res.data) {
    state.value.overview = res.data
  }
}
const refreshTable = () => {
  pageFunc()
  overviewFunc()
}
const searchTable = () => {
  state.value.table.search.page = 1
  pageFunc()
  overviewFunc()
}
const resetSearch = () => {
  Object.assign(state.value.table.search, {
    userName: null, nodeName: null, tunnelType: null, healthStatus: null, keyword: null,
  })
  searchTable()
}
const pageFunc = async () => {
  try {
    state.value.table.searchLoading = true
    const res = await apiAdminHealthPage(state.value.table.search)
    state.value.table.list = res.data.list || []
    state.value.table.total = res.data.total || 0
  } finally {
    state.value.table.searchLoading = false
  }
}

onBeforeMount(() => {
  pageFunc()
  overviewFunc()
})
</script>

<template>
  <div>
    <AppCard :show-border="false">
      <div class="overview-row">
        <div v-for="card in overviewCards" :key="card.label" class="overview-card">
          <n-statistic :label="card.label" :value="card.value"
                       :label-style="{fontSize: '12px'}" :value-style="{fontSize: '20px', lineHeight: '26px'}">
            <template #prefix>
              <span class="health-dot" :class="'dot-' + card.type"></span>
            </template>
          </n-statistic>
        </div>
      </div>
    </AppCard>

    <SearchCard :show-border="false" space>
      <SearchItem type="input" :label-width="80" :label="t('health.userName')" :placeholder="t('health.searchWildcardTip')" clearable
                  :default="state.table.search.userName" @onChange="value => state.table.search.userName = value"/>
      <SearchItem type="input" :label-width="80" :label="t('health.nodeName')" :placeholder="t('health.searchWildcardTip')" clearable
                  :default="state.table.search.nodeName" @onChange="value => state.table.search.nodeName = value"/>
      <SearchItem type="select" :label-width="80" :label="t('health.tunnelType')" :options="typeOptions"
                  :options-key-value="{key:'key',value:'value'}" clearable :default="state.table.search.tunnelType"
                  @onChange="value => state.table.search.tunnelType = value"/>
      <SearchItem type="select" :label-width="80" :label="t('health.healthStatus')" :options="statusOptions"
                  :options-key-value="{key:'key',value:'value'}" clearable :default="state.table.search.healthStatus"
                  @onChange="value => state.table.search.healthStatus = value"/>
      <SearchItem type="input" :label-width="80" :label="t('common.keyword')" clearable
                  :default="state.table.search.keyword" @onChange="value => state.table.search.keyword = value"/>
      <SearchItem type="custom">
        <n-space>
          <n-button type="info" :focusable="false" @click="searchTable">{{ t('common.search') }}</n-button>
          <n-button type="info" :focusable="false" @click="refreshTable">{{ t('common.refresh') }}</n-button>
          <n-button quaternary :focusable="false" @click="resetSearch">{{ t('health.reset') }}</n-button>
        </n-space>
      </SearchItem>
    </SearchCard>

    <AppCard>
      <n-data-table remote :columns="tableColumns" :data="state.table.list" :bordered="false"
                    :loading="state.table.searchLoading" :scroll-x="state.table.minWidth"
                    :row-key="row => row.tunnelCode">
        <template #empty>
          <n-empty :description="t('common.noData')"/>
        </template>
      </n-data-table>
    </AppCard>

    <AppCard :show-border="false">
      <div class="pager">
        <n-pagination :page-size="state.table.search.size" :page="state.table.search.page"
                      :item-count="state.table.total" :show-size-picker="true" :page-sizes="[10, 20, 50, 100]"
                      :on-update-page="(val) => {state.table.search.page = val;refreshTable()}"
                      :on-update-page-size="(val) => {state.table.search.size = val;refreshTable()}">
          <template #prefix>{{ t('health.totalRows', {n: state.table.total}) }}</template>
        </n-pagination>
      </div>
    </AppCard>
  </div>
</template>

<style scoped lang="scss">
.overview-row {
  display: grid;
  grid-template-columns: repeat(7, minmax(128px, 1fr));
  gap: 12px;
  overflow-x: auto;
  padding-bottom: 2px;
}

.overview-card {
  min-width: 128px;
  padding: 10px 12px;
  border: 1px solid var(--border-color, #f0f0f0);
  border-radius: 8px;
  background: var(--card-color, #fff);
  box-sizing: border-box;
}

.health-dot {
  display: inline-block;
  width: 8px;
  height: 8px;
  border-radius: 50%;
  margin-right: 6px;
  vertical-align: middle;

  &.dot-success {
    background: var(--success-color, #18a058);
  }

  &.dot-error {
    background: var(--error-color, #d03050);
  }

  &.dot-warning {
    background: var(--warning-color, #f0a020);
  }

  &.dot-default {
    background: var(--text-color-3, #999);
  }
}

.pager {
  display: flex;
  justify-content: flex-end;
}
</style>
