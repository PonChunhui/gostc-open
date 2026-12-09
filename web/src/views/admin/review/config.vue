<script setup>
import {computed, h, onBeforeMount, ref} from "vue";
import {useI18n} from "vue-i18n";
import {NTag, NButton, NSpace} from "naive-ui";
import {
  apiAdminReviewConfigPage,
  apiAdminReviewConfigCreate,
  apiAdminReviewConfigUpdate,
  apiAdminReviewConfigDelete
} from "../../../api/admin/review.js";
import {apiAdminGostNodeList} from "../../../api/admin/gost_node.js";
import AppCard from "../../../layout/components/AppCard.vue";
import SearchCard from "../../../layout/components/SearchCard.vue";
import SearchItem from "../../../layout/components/SearchItem.vue";
import Modal from "../../../components/Modal.vue";
import {generateButtonGroup, generateUpdateButton, generateDeleteButton} from "../../../utils/tableHelper.js";
import {requiredRule} from "../../../utils/formDataRule.js";
import {copyToClipboard} from "../../../utils/copy.js";

const {t} = useI18n()

const enableOptions = computed(() => [{key: 1, value: t('common.enable')}, {key: 2, value: t('common.disable')}])
const actionText = (a) => a === 2 ? t('review.actionBan') : t('review.actionRecord')

// 与后端 GetKeywords 一致：按行拆分、去 \r、trim、去空去重。
const parseKeywords = (text) => {
  const seen = new Set()
  const list = []
  for (const line of String(text || '').split('\n')) {
    const kw = line.replace(/\r$/, '').trim()
    if (!kw || seen.has(kw)) continue
    seen.add(kw)
    list.push(kw)
  }
  return list
}

const keywordsRule = {
  trigger: ['blur', 'input'],
  validator: (rule, value) => {
    const list = parseKeywords(value)
    if (list.length === 0) return new Error(t('review.keywordsEmpty'))
    if (list.length > 1000) return new Error(t('review.keywordsTooMany'))
    if (list.some(k => k.length > 100)) return new Error(t('review.keywordsTooLong'))
    return true
  },
}

const emptyData = () => ({
  code: '',
  name: '',
  keywords: '',
  action: 1,
  scopeNodeCodes: [],
  isDefault: 0,
  enable: 1,
  description: '',
})

const state = ref({
  table: {
    searchLoading: false,
    search: {page: 1, size: 10, name: null, enable: null},
    list: [],
    total: 0,
    minWidth: 1350,
  },
  edit: {
    open: false,
    loading: false,
    data: emptyData(),
    dataRules: {
      name: requiredRule(t('review.nameRequired')),
      keywords: keywordsRule,
    },
  },
})

const nodeOptions = ref([])
const loadOptions = async () => {
  const nodeRes = await apiAdminGostNodeList({})
  nodeOptions.value = (nodeRes.data || []).map(n => ({label: n.name, value: n.code}))
}
const nodeName = (code) => {
  const hit = nodeOptions.value.find(n => n.value === code)
  return hit ? hit.label : code
}

const keywordCount = computed(() => parseKeywords(state.value.edit.data.keywords).length)

const refreshTable = () => pageFunc()
const searchTable = () => {
  state.value.table.search.page = 1
  pageFunc()
}
const pageFunc = async () => {
  try {
    state.value.table.searchLoading = true
    const res = await apiAdminReviewConfigPage(state.value.table.search)
    state.value.table.list = res.data.list || []
    state.value.table.total = res.data.total || 0
  } finally {
    state.value.table.searchLoading = false
  }
}

const copyCode = async (code) => {
  await copyToClipboard(code)
  $message.success(t('common.copied'))
}

const tableColumns = computed(() => [
  {title: t('common.name'), key: 'name', minWidth: 140, ellipsis: {tooltip: true}},
  {
    title: t('common.code'), key: 'code', width: 230, render(row) {
      return h(NSpace, {size: 'small', align: 'center', wrap: false}, {
        default: () => [
          h('span', {style: 'font-family:monospace'}, row.code),
          h(NButton, {
            size: 'tiny', type: 'info', quaternary: true, focusable: false,
            onClick: () => copyCode(row.code),
          }, {default: () => t('common.copy')}),
        ]
      })
    }
  },
  {
    title: t('review.keywords'), key: 'keywords', width: 200, ellipsis: {tooltip: true}, render(row) {
      const list = parseKeywords(row.keywords)
      return list.length ? t('review.keywordsCount', {n: list.length}) + ': ' + list.join(', ') : '-'
    }
  },
  {
    title: t('review.action'), key: 'action', width: 140, render(row) {
      return h(NTag, {size: 'small', type: row.action === 2 ? 'warning' : 'default'}, {default: () => actionText(row.action)})
    }
  },
  {
    title: t('review.scopeNodes'), key: 'scopeNodeCodes', width: 160, ellipsis: {tooltip: true}, render(row) {
      const codes = row.scopeNodeCodes || []
      return codes.length ? codes.map(nodeName).join(', ') : t('review.scopeAll')
    }
  },
  {
    title: t('review.isDefault'), key: 'isDefault', width: 90, render(row) {
      return h(NTag, {size: 'small', type: row.isDefault === 1 ? 'success' : 'default', bordered: false}, {default: () => row.isDefault === 1 ? t('common.yes') : t('common.no')})
    }
  },
  {
    title: t('common.status'), key: 'enable', width: 90, render(row) {
      return h(NTag, {size: 'small', type: row.enable === 1 ? 'success' : 'default'}, {default: () => row.enable === 1 ? t('common.enabled') : t('common.disabled')})
    }
  },
  {title: t('common.createdAt'), key: 'createdAt', width: 170, ellipsis: {tooltip: true}},
  {
    title: t('common.operate'), key: 'operator', width: 120, fixed: 'right', render(row) {
      return generateButtonGroup(generateUpdateButton(row, openUpdate, t), generateDeleteButton(row, deleteFunc, t))
    }
  },
])

const openCreate = () => {
  state.value.edit.data = emptyData()
  state.value.edit.open = true
}
const openUpdate = (row) => {
  state.value.edit.data = {
    code: row.code,
    name: row.name,
    keywords: row.keywords || '',
    action: row.action === 2 ? 2 : 1,
    scopeNodeCodes: [...(row.scopeNodeCodes || [])],
    isDefault: row.isDefault === 1 ? 1 : 0,
    enable: row.enable === 2 ? 2 : 1,
    description: row.description || '',
  }
  state.value.edit.open = true
}
const closeEdit = () => {
  state.value.edit.open = false
}

const doSave = async () => {
  const data = state.value.edit.data
  const payload = {
    name: data.name,
    keywords: parseKeywords(data.keywords).join('\n'),
    action: data.action,
    scopeNodeCodes: data.scopeNodeCodes || [],
    isDefault: data.isDefault,
    enable: data.enable,
    description: data.description,
  }
  try {
    state.value.edit.loading = true
    if (data.code) {
      await apiAdminReviewConfigUpdate({code: data.code, ...payload})
      $message.success(t('review.saveSuccess'))
      closeEdit()
      searchTable()
    } else {
      const res = await apiAdminReviewConfigCreate(payload)
      closeEdit()
      searchTable()
      const newCode = res.data && res.data.code
      if (newCode) {
        $dialog.success({
          title: t('review.createSuccess'),
          content: () => h('div', {}, [
            h('p', {style: 'margin:0 0 8px'}, t('review.createSuccessTip')),
            h('code', {style: 'word-break:break-all;font-size:14px'}, newCode),
          ]),
          positiveText: t('review.copyCode'),
          negativeText: t('common.close'),
          negativeButtonProps: {focusable: false},
          onPositiveClick: () => copyCode(newCode),
        })
      }
    }
  } finally {
    state.value.edit.loading = false
  }
}

const editRef = ref()
const saveFunc = () => {
  editRef.value.validate(async valid => {
    if (!valid) {
      if (state.value.edit.data.action === 2) {
        // 自动封禁属高危动作，保存前二次确认风险提示。
        $dialog.warning({
          maskClosable: true,
          closable: false,
          showIcon: true,
          title: t('review.actionBan'),
          content: t('review.actionBanConfirm'),
          negativeText: t('common.cancel'),
          positiveText: t('common.confirm'),
          negativeButtonProps: {focusable: false},
          positiveButtonProps: {type: 'warning', focusable: false},
          async onPositiveClick() {
            await doSave()
          },
        })
      } else {
        await doSave()
      }
    }
  })
}

const deleteFunc = async (row) => {
  await apiAdminReviewConfigDelete({code: row.code})
  searchTable()
}

onBeforeMount(() => {
  pageFunc()
  loadOptions()
})
</script>

<template>
  <div>
    <SearchCard :show-border="false" space>
      <SearchItem type="input" :label-width="80" :label="t('common.name')" clearable
                  @onChange="value => state.table.search.name = value"/>
      <SearchItem type="select" :label-width="80" :label="t('common.status')" :options="enableOptions"
                  :options-key-value="{key:'key',value:'value'}" clearable
                  @onChange="value => state.table.search.enable = value"/>
      <SearchItem type="custom">
        <n-space>
          <n-button type="info" :focusable="false" @click="searchTable">{{ t('common.search') }}</n-button>
          <n-button type="info" :focusable="false" @click="refreshTable">{{ t('common.refresh') }}</n-button>
          <n-button type="primary" :focusable="false" @click="openCreate">{{ t('common.create') }}</n-button>
        </n-space>
      </SearchItem>
    </SearchCard>

    <AppCard>
      <n-data-table remote :columns="tableColumns" :data="state.table.list" :bordered="false"
                    :loading="state.table.searchLoading" :scroll-x="state.table.minWidth"
                    :row-key="row => row.code">
        <template #empty>
          <n-empty :description="t('common.noData')"/>
        </template>
      </n-data-table>
    </AppCard>

    <AppCard :show-border="false">
      <div style="display: flex; justify-content: flex-end">
      <n-pagination :page-size="state.table.search.size" :page="state.table.search.page"
                    :item-count="state.table.total"
                    :on-update-page="(val) => {state.table.search.page = val;refreshTable()}"
                    :on-update-page-size="(val) => {state.table.search.size = val;refreshTable()}":show-size-picker="true" :page-sizes="[10, 20, 50, 100]">
        <template #prefix>共 {{ state.table.total }} 条</template>
      </n-pagination>
    </div>
    </AppCard>

    <Modal
        :show="state.edit.open"
        :title="state.edit.data.code ? t('review.editConfig') : t('review.createConfig')"
        width="560px"
        :confirm-text="t('common.save')"
        :cancel-text="t('common.cancel')"
        :confirm-loading="state.edit.loading"
        @on-confirm="saveFunc"
        @on-cancel="closeEdit"
        mask-close
    >
      <n-form ref="editRef" :rules="state.edit.dataRules" :model="state.edit.data">
        <n-form-item path="name" :label="t('common.name')">
          <n-input v-model:value.trim="state.edit.data.name" maxlength="100"/>
        </n-form-item>
        <n-form-item path="keywords" :label="t('review.keywords')">
          <div style="width:100%">
            <n-input v-model:value="state.edit.data.keywords" type="textarea"
                     :placeholder="t('review.keywordsPlaceholder')"
                     :autosize="{minRows: 4, maxRows: 10}"/>
            <div style="margin-top:4px;font-size:12px;color:var(--text-color-3)">
              {{ t('review.keywordsHint') }} · {{ t('review.keywordsCount', {n: keywordCount}) }}
            </div>
          </div>
        </n-form-item>
        <n-form-item path="action" :label="t('review.action')">
          <div style="width:100%">
            <n-radio-group v-model:value="state.edit.data.action">
              <n-radio :value="1">{{ t('review.actionRecord') }}</n-radio>
              <n-radio :value="2">{{ t('review.actionBan') }}</n-radio>
            </n-radio-group>
            <div v-if="state.edit.data.action === 2" style="margin-top:4px;font-size:12px;color:var(--warning-color)">
              {{ t('review.actionBanRisk') }}
            </div>
          </div>
        </n-form-item>
        <n-form-item path="scopeNodeCodes" :label="t('review.scopeNodes')">
          <n-select v-model:value="state.edit.data.scopeNodeCodes" multiple filterable clearable
                    :options="nodeOptions" :placeholder="t('review.scopeNodesHint')"/>
        </n-form-item>
        <n-form-item path="isDefault" :label="t('review.isDefault')">
          <n-switch v-model:value="state.edit.data.isDefault" :checked-value="1" :unchecked-value="0"/>
        </n-form-item>
        <n-form-item path="enable" :label="t('common.status')">
          <n-switch v-model:value="state.edit.data.enable" :checked-value="1" :unchecked-value="2"/>
        </n-form-item>
        <n-form-item path="description" :label="t('review.description')">
          <n-input v-model:value="state.edit.data.description" type="textarea"
                   :placeholder="t('review.descriptionHint')" maxlength="500"
                   :autosize="{minRows: 2, maxRows: 4}"/>
        </n-form-item>
      </n-form>
    </Modal>
  </div>
</template>

<style scoped lang="scss">
</style>
