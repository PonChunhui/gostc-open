<script setup>
const props = defineProps({
  // [{label, value, span?}] span=2 时独占整行
  items: {
    type: Array,
    default: () => []
  },
  cols: {
    type: Number,
    default: 2
  }
})
</script>

<template>
  <div class="info-grid" :style="{gridTemplateColumns: `repeat(${props.cols}, minmax(0, 1fr))`}">
    <div class="info-item" v-for="item in props.items" :key="item.label"
         :style="{gridColumn: item.span ? `span ${item.span}` : 'auto'}">
      <div class="info-label">{{ item.label }}</div>
      <div class="info-value">{{ item.value ?? '—' }}</div>
    </div>
  </div>
</template>

<style scoped lang="scss">
.info-grid {
  display: grid;
  gap: 8px 12px;

  .info-item {
    min-width: 0;
  }

  .info-label {
    font-size: 12px;
    color: var(--text-color-3, #999);
    line-height: 1.5;
  }

  .info-value {
    font-size: 13px;
    line-height: 1.5;
    word-break: break-all;
  }
}
</style>
