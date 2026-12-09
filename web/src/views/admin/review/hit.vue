<script setup>
import {computed, h, onBeforeMount, ref} from "vue";
import {useI18n} from "vue-i18n";
import {useRouter} from "vue-router";
import {NTag, NButton} from "naive-ui";
import {apiAdminReviewHitPage} from "../../../api/admin/review.js";
import {apiAdminGostClientHostBan} from "../../../api/admin/gost_client_host.js";
import AppCard from "../../../layout/components/AppCard.vue";
import SearchCard from "../../../layout/components/SearchCard.vue";
import SearchItem from "../../../layout/components/SearchItem.vue";
import Modal from "../../../components/Modal.vue";
import {generateTextButton} from "../../../utils/tableHelper.js";

const {t} = useI18n()
const router = useRouter()

const actionOptions = computed(() => [
  {key: 1, value: t('review.hitActionRecord')},
  {key: 2, value: t('review.hitActionBanned')},
])

const state = ref({
  searchLoading: false,
  search: {page: 1, size: 10, domain: null, keyword: null, tunnelCode: null, action: null},
  startTs: null,
  endTs: null,
  list: [],
  total: 0,
  minWidth: 1350,
  unban: {open: false, loading: false, row: null},
})

const refreshTable = () => pageFunc()
const searchTable = () => {
  state.value.search.page = 1
  pageFunc()
}
const pageFunc = async () => {
  try {
    state.value.searchLoading = true
    const params = {...state.value.search}
    if (state.value.startTs) params.start = Math.floor(state.value.startTs / 1000)
    if (state.value.endTs) params.end = Math.floor(state.value.endTs / 1000)
    const res = await apiAdminReviewHitPage(params)
    state.value.list = res.data.list || []
    state.value.total = res.data.total || 0
  } finally {
    state.value.searchLoading = false
  }
}

// 隧道编号跳转域名解析（host）管理页。
const gotoHost = () => {
  router.push({name: 'AdminGostClientHost'})
}

const tableColumns = computed(() => [
  {
    type: 'expand', width: 50, renderExpand(row) {
      const details = [
        [t('review.direction'), row.direction],
        [t('review.method'), row.method],
        [t('review.path'), row.path],
        [t('review.remoteAddr'), row.remoteAddr],
        [t('review.gatewayId'), row.gatewayId],
        [t('review.configCode'), row.configCode],
        [t('common.nodeCode'), row.nodeCode],
        [t('common.createdAt'), row.createdAt],
      ].map(([k, v]) => `${k}: ${v || '-'}`).join('　|　')
      return h('div', {style: 'padding:8px 16px'}, [
        h('div', {style: 'font-weight:600;margin-bottom:4px'}, t('review.hitSnippet')),
        h('div', {style: 'white-space:pre-wrap;word-break:break-all;font-family:monospace;font-size:12px'}, row.snippet || '-'),
        h('div', {style: 'margin-top:8px;font-size:12px;color:var(--text-color-3)'}, details),
      ])
    }
  },
  {title: t('review.hitDomain'), key: 'domain', minWidth: 160, ellipsis: {tooltip: true}},
  {title: t('common.keyword'), key: 'keyword', width: 120, ellipsis: {tooltip: true}},
  {
    title: t('common.tunnelCode'), key: 'tunnelCode', width: 190, render(row) {
      if (!row.tunnelCode) {
        return h('span', {style: 'color:var(--text-color-3)'}, t('review.unassigned'))
      }
      return h(NButton, {
        size: 'small', text: true, type: 'info', focusable: false,
        onClick: gotoHost,
      }, {default: () => row.tunnelCode})
    }
  },
  {title: t('review.hitAccount'), key: 'account', width: 120, ellipsis: {tooltip: true}, render: (row) => row.account || row.userCode || '-'},
  {
    title: t('review.hitAction'), key: 'action', width: 100, render(row) {
      return h(NTag, {size: 'small', type: row.action === 2 ? 'error' : 'default'}, {default: () => row.action === 2 ? t('review.hitActionBanned') : t('review.hitActionRecord')})
    }
  },
  {title: t('review.hitCount'), key: 'hitCount', width: 90},
  {title: t('review.hitSnippet'), key: 'snippet', minWidth: 200, ellipsis: {tooltip: true}, render: (row) => row.snippet || '-'},
  {title: t('review.hitLastHitAt'), key: 'lastHitAt', width: 170, ellipsis: {tooltip: true}},
  {
    title: t('common.operate'), key: 'operator', width: 90, fixed: 'right', render(row) {
      if (row.action === 2 && row.tunnelCode) {
        return generateTextButton(t('review.unban'), row, openUnban, 'warning')
      }
      return null
    }
  },
])

// 解封：复用封禁弹窗交互，走既有 host ban 接口（status=1 即解封）。
const openUnban = (row) => {
  state.value.unban.row = row
  state.value.unban.open = true
}
const closeUnban = () => {
  state.value.unban.open = false
}
const unbanFunc = async () => {
  const row = state.value.unban.row
  if (!row) return
  try {
    state.value.unban.loading = true
    await apiAdminGostClientHostBan({code: row.tunnelCode, status: 1, reason: ''})
    $message.success(t('review.unbanSuccess'))
    closeUnban()
    pageFunc()
  } finally {
    state.value.unban.loading = false
  }
}

onBeforeMount(() => {
  pageFunc()
})
</script>

<template>
  <div>
    <SearchCard :show-border="false" space>
      <SearchItem type="input" :label-width="80" :label="t('review.hitDomain')" clearable
                  @onChange="value => state.search.domain = value"/>
      <SearchItem type="input" :label-width="80" :label="t('common.keyword')" clearable
                  @onChange="value => state.search.keyword = value"/>
      <SearchItem type="input" :label-width="80" :label="t('common.tunnelCode')" clearable
                  @onChange="value => state.search.tunnelCode = value"/>
      <SearchItem type="select" :label-width="80" :label="t('review.hitAction')" :options="actionOptions"
                  :options-key-value="{key:'key',value:'value'}" clearable
                  @onChange="value => state.search.action = value"/>
      <SearchItem type="custom">
        <n-space align="center">
          <n-date-picker v-model:value="state.startTs" type="datetime" clearable
                         :placeholder="t('review.startTs')" style="width:200px"/>
          <n-date-picker v-model:value="state.endTs" type="datetime" clearable
                         :placeholder="t('review.endTs')" style="width:200px"/>
        </n-space>
      </SearchItem>
      <SearchItem type="custom">
        <n-space>
          <n-button type="info" :focusable="false" @click="searchTable">{{ t('common.search') }}</n-button>
          <n-button type="info" :focusable="false" @click="refreshTable">{{ t('common.refresh') }}</n-button>
        </n-space>
      </SearchItem>
    </SearchCard>

    <AppCard>
      <n-data-table remote :columns="tableColumns" :data="state.list" :bordered="false"
                    :loading="state.searchLoading" :scroll-x="state.minWidth"
                    :row-key="row => row.code">
        <template #empty>
          <n-empty :description="t('review.hitEmpty')"/>
        </template>
      </n-data-table>
    </AppCard>

    <AppCard :show-border="false">
      <div style="display: flex; justify-content: flex-end">
      <n-pagination :page-size="state.search.size" :page="state.search.page"
                    :item-count="state.total"
                    :on-update-page="(val) => {state.search.page = val;refreshTable()}"
                    :on-update-page-size="(val) => {state.search.size = val;refreshTable()}":show-size-picker="true" :page-sizes="[10, 20, 50, 100]">
        <template #prefix>共 {{ state.total }} 条</template>
      </n-pagination>
    </div>
    </AppCard>

    <Modal
        :show="state.unban.open"
        :title="t('review.unbanTitle')"
        width="400px"
        :confirm-text="t('review.unbanConfirm')"
        :cancel-text="t('common.cancel')"
        :confirm-loading="state.unban.loading"
        @on-confirm="unbanFunc"
        @on-cancel="closeUnban"
        mask-close
    >
      <n-space vertical>
        <span>{{ t('review.unbanTip') }}</span>
        <n-input :value="state.unban.row ? state.unban.row.tunnelCode : ''" disabled/>
        <n-input :value="state.unban.row ? state.unban.row.domain : ''" disabled/>
      </n-space>
    </Modal>
  </div>
</template>

<style scoped lang="scss">
</style>
