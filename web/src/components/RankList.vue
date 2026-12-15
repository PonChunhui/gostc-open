<script setup>
import Online from "../icon/online.vue";
import {flowFormat} from "../utils/flow.js";

const props = defineProps({
  items: {
    type: Array,
    default: () => []
  },
  nameField: {
    type: String,
    default: 'name'
  },
  showOnline: {
    type: Boolean,
    default: false
  },
  height: {
    type: Number,
    default: 400
  },
  loading: {
    type: Boolean,
    default: false
  }
})
</script>

<template>
  <n-scrollbar :style="{height: props.height + 'px'}">
    <div v-if="props.loading" class="rank-skeleton">
      <n-skeleton text :repeat="6"></n-skeleton>
    </div>
    <n-list v-else-if="props.items?.length">
      <n-list-item v-for="(obs, index) in props.items" :key="index">
        <div class="rank-row">
          <div class="rank-index" :class="{top: index < 3}">{{ index + 1 }}</div>
          <div class="rank-name">
            <Online v-if="props.showOnline" :online="obs.online === 1" :size="10"></Online>
            <span class="name-text">{{ obs[props.nameField] }}</span>
          </div>
          <div class="rank-flow">
            <span>{{ flowFormat(obs.inputBytes) }}</span>
            <n-divider vertical></n-divider>
            <span>{{ flowFormat(obs.outputBytes) }}</span>
          </div>
        </div>
      </n-list-item>
    </n-list>
    <n-empty v-else description="暂无数据" style="padding: 40px 0"></n-empty>
  </n-scrollbar>
</template>

<style scoped lang="scss">
.rank-skeleton {
  padding: 14px 0;
}

:deep(.n-list-item__main) {
  min-width: 0;
}

.rank-row {
  display: flex;
  width: 100%;
  min-width: 0;
  justify-content: space-between;
  align-items: center;
  gap: 8px;

  .rank-index {
    width: 32px;
    flex-shrink: 0;
    color: var(--text-color-3, #999);
    font-size: 13px;

    &.top {
      color: var(--primary-color, #2299dd);
      font-weight: 700;
    }
  }

  .rank-name {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: 6px;

    .name-text {
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
    }
  }

  .rank-flow {
    flex-shrink: 0;
    font-size: 13px;
    color: var(--text-color-2, #666);
  }
}
</style>
