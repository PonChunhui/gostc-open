<script setup>
import {computed, nextTick, ref, watch} from "vue";
import {flattenMenu, useMenu} from "./useMenu.js";

const props = defineProps({
  show: {type: Boolean, default: false}
})
const emit = defineEmits(['update:show'])

const {menuTreeDataComputed, menuSelectChange} = useMenu()

const query = ref('')
const activeIndex = ref(0)
const inputRef = ref()
const itemRefs = ref([])

const flatItems = computed(() => flattenMenu(menuTreeDataComputed.value))
const results = computed(() => {
  const q = query.value.trim().toLowerCase()
  if (!q) return flatItems.value
  return flatItems.value.filter(item =>
      (item.label || '').toLowerCase().includes(q) || (item.groupLabel || '').toLowerCase().includes(q))
})

watch(() => props.show, (show) => {
  if (show) {
    query.value = ''
    activeIndex.value = 0
    nextTick(() => inputRef.value?.focus())
  }
})
watch(query, () => {
  activeIndex.value = 0
})
watch(activeIndex, (i) => {
  nextTick(() => itemRefs.value[i]?.scrollIntoView({block: 'nearest'}))
})

const close = () => emit('update:show', false)

const go = (item) => {
  close()
  menuSelectChange(item.key, item)
}

const onKeydown = (e) => {
  if (e.key === 'ArrowDown') {
    e.preventDefault()
    if (results.value.length) activeIndex.value = (activeIndex.value + 1) % results.value.length
  } else if (e.key === 'ArrowUp') {
    e.preventDefault()
    if (results.value.length) activeIndex.value = (activeIndex.value - 1 + results.value.length) % results.value.length
  } else if (e.key === 'Enter') {
    e.preventDefault()
    const item = results.value[activeIndex.value]
    if (item) go(item)
  }
}
</script>

<template>
  <n-modal :show="props.show" @update:show="v => emit('update:show', v)">
    <n-card style="width: 520px; max-width: calc(100vw - 32px)" :bordered="false" size="small"
            role="dialog" aria-modal="true" :content-style="{padding: 0}">
      <div class="search-box">
        <n-input ref="inputRef" v-model:value="query" placeholder="搜索菜单，回车跳转" clearable
                 @keydown="onKeydown">
          <template #prefix>
            <n-icon>
              <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor"
                   stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <circle cx="11" cy="11" r="7"></circle>
                <path d="M21 21l-4.35-4.35"></path>
              </svg>
            </n-icon>
          </template>
        </n-input>
      </div>
      <n-scrollbar style="max-height: 320px">
        <div v-if="results.length" class="result-list">
          <div v-for="(item, i) in results" :key="item.key"
               :ref="el => itemRefs[i] = el"
               class="result-item" :class="{active: i === activeIndex}"
               @click="go(item)" @mouseenter="activeIndex = i">
            <span class="group" v-if="item.groupLabel">{{ item.groupLabel }}&nbsp;/&nbsp;</span>
            <span class="label">{{ item.label }}</span>
            <span class="enter-hint" v-if="i === activeIndex">↵</span>
          </div>
        </div>
        <n-empty v-else description="无匹配菜单" style="padding: 24px 0"></n-empty>
      </n-scrollbar>
      <div class="search-footer">↑↓ 选择 · Enter 跳转 · Esc 关闭</div>
    </n-card>
  </n-modal>
</template>

<style scoped lang="scss">
.search-box {
  padding: 12px 12px 8px;
}

.result-list {
  padding: 4px 8px;
}

.result-item {
  display: flex;
  align-items: center;
  padding: 8px 10px;
  border-radius: var(--border-radius, 8px);
  cursor: pointer;
  font-size: 14px;

  .group {
    color: var(--text-color-3, #999);
    font-size: 12px;
  }

  .label {
    flex: 1;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .enter-hint {
    color: var(--text-color-3, #999);
    font-size: 12px;
  }

  &.active {
    background-color: rgba(34, 153, 221, .12);

    .label {
      color: var(--primary-color, #2299dd);
      font-weight: 600;
    }
  }
}

.search-footer {
  padding: 8px 16px;
  border-top: 1px solid var(--border-color);
  font-size: 12px;
  color: var(--text-color-3, #999);
}
</style>
