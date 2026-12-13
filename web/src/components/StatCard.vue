<script setup>
import {computed} from "vue";

// 运营看板 KPI 卡：左侧彩色图标块 + 右侧标签/数值 + 底部涨跌对比。
// 视觉对齐参考竞品工作台：白底圆角、柔和描边、图标浅色底、数值深色加粗。
const props = defineProps({
  label: {type: String, default: ''},
  value: {type: [String, Number], default: 0},
  sub: {type: String, default: ''},        // 数值后缀/补充，如 "/ 12"
  icon: {type: String, default: ''},       // 内联 SVG path
  color: {type: String, default: '#1677ff'}, // 主题色（图标色）
  trend: {type: [String, Number], default: ''}, // 涨跌文本，如 "+100%"
  trendUp: {type: Boolean, default: true},
  loading: {type: Boolean, default: false},
})

const bg = computed(() => hexToRgba(props.color, 0.1))

function hexToRgba(hex, alpha) {
  const h = hex.replace('#', '')
  const full = h.length === 3 ? h.split('').map(c => c + c).join('') : h
  const r = parseInt(full.slice(0, 2), 16)
  const g = parseInt(full.slice(2, 4), 16)
  const b = parseInt(full.slice(4, 6), 16)
  return `rgba(${r},${g},${b},${alpha})`
}
</script>

<template>
  <div class="stat-card">
    <div class="stat-icon" :style="{background: bg}">
      <svg viewBox="0 0 1024 1024" width="22" height="22" aria-hidden="true">
        <path :d="props.icon" :fill="props.color"/>
      </svg>
    </div>
    <div class="stat-body">
      <div class="stat-label">{{ props.label }}</div>
      <div class="stat-value">
        {{ props.value }}<span v-if="props.sub" class="stat-sub">{{ props.sub }}</span>
      </div>
      <div v-if="props.trend !== ''" class="stat-trend" :class="props.trendUp ? 'up' : 'down'">
        较前一天 {{ props.trend }}
      </div>
    </div>
  </div>
</template>

<style scoped lang="scss">
.stat-card {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  height: 100%;
  min-height: 96px;
  box-sizing: border-box;
  padding: 16px 18px;
  background: var(--card-color, #fff);
  border: 1px solid var(--border-color, #f0f0f0);
  border-radius: 10px;
  box-shadow: 0 1px 2px rgba(0, 0, 0, .04), 0 2px 6px rgba(0, 0, 0, .03);
}

.stat-icon {
  flex: 0 0 auto;
  width: 42px;
  height: 42px;
  display: flex;
  align-items: center;
  justify-content: center;
  border-radius: 10px;
}

.stat-body {
  min-width: 0;
  flex: 1;
}

.stat-label {
  font-size: 12px;
  color: var(--text-color-3, #999);
  line-height: 18px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.stat-value {
  margin-top: 2px;
  font-size: 24px;
  font-weight: 600;
  line-height: 30px;
  color: var(--text-color-1, #1f2225);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.stat-sub {
  margin-left: 4px;
  font-size: 13px;
  font-weight: 400;
  color: var(--text-color-3, #999);
}

.stat-trend {
  margin-top: 2px;
  font-size: 12px;
  line-height: 16px;

  &.up {
    color: #18a058;
  }

  &.down {
    color: #d03050;
  }
}
</style>
