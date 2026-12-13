// 统一 echarts 视觉主题（对齐竞品工作台：细浅网格、无边框、灰色小字坐标轴、居中图例）。
// 用法：option = barOption({dates, series}) / lineOption({dates, series})
import * as echarts from "echarts";

export const CHART_COLORS = ['#52c41a', '#1677ff', '#faad14', '#f5222d', '#722ed1', '#13c2c2']

const AXIS_LABEL = {color: '#bfbfbf', fontSize: 11}
const AXIS_LINE = {lineStyle: {color: '#f0f0f0'}}
const SPLIT_LINE = {lineStyle: {color: '#f5f5f5', type: 'dashed'}}

function baseOption({dates = [], series = [], legend = true, yFormatter} = {}) {
  return {
    color: CHART_COLORS,
    grid: {top: legend ? 44 : 20, right: 16, bottom: 8, left: 8, containLabel: true},
    tooltip: {
      trigger: 'axis',
      axisPointer: {type: 'line', lineStyle: {color: '#e8e8e8'}},
      backgroundColor: 'rgba(255,255,255,.96)',
      borderColor: '#f0f0f0',
      borderWidth: 1,
      padding: [8, 12],
      textStyle: {color: '#333', fontSize: 12},
      extraCssText: 'box-shadow:0 4px 12px rgba(0,0,0,.08);border-radius:6px;',
    },
    legend: legend ? {
      top: 6,
      icon: 'roundRect',
      itemWidth: 14,
      itemHeight: 8,
      itemGap: 18,
      textStyle: {color: '#8c8c8c', fontSize: 12},
    } : {show: false},
    xAxis: {
      type: 'category',
      data: dates,
      boundaryGap: true,
      axisTick: {show: false},
      axisLine: AXIS_LINE,
      axisLabel: {...AXIS_LABEL, interval: 'auto', hideOverlap: true},
    },
    yAxis: {
      type: 'value',
      splitLine: SPLIT_LINE,
      axisLine: {show: false},
      axisTick: {show: false},
      axisLabel: {...AXIS_LABEL, formatter: yFormatter || ((v) => v)},
    },
    series: series.map((s) => ({
      ...s,
      emphasis: {focus: 'series'},
      animationDuration: 500,
    })),
  }
}

// 柱状图：圆角细柱、无边框
export function barOption({dates, series, stacked = false, yFormatter, legend = true} = {}) {
  return baseOption({
    dates, legend, yFormatter,
    series: series.map((s) => ({
      name: s.name,
      type: 'bar',
      data: s.data,
      barMaxWidth: 22,
      barGap: '20%',
      stack: stacked ? 'total' : undefined,
      itemStyle: {borderRadius: [3, 3, 0, 0]},
    })),
  })
}

// 折线图：平滑曲线、无数据点、面积渐变可选
export function lineOption({dates, series, smooth = true, yFormatter, legend = true, area = false} = {}) {
  return baseOption({
    dates, legend, yFormatter,
    series: series.map((s, i) => ({
      name: s.name,
      type: 'line',
      data: s.data,
      smooth,
      showSymbol: false,
      symbolSize: 6,
      lineStyle: {width: 2},
      areaStyle: area ? {
        opacity: 0.12,
        color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
          {offset: 0, color: CHART_COLORS[i % CHART_COLORS.length]},
          {offset: 1, color: 'rgba(255,255,255,0)'},
        ]),
      } : undefined,
    })),
  })
}

// 金额格式化（图表 y 轴）
export const moneyFormatter = (v) => (v >= 1000 ? (v / 1000).toFixed(1) + 'k' : '¥' + v)

// 流量格式化（字节 → 人类可读）
export function bytesText(bytes) {
  const n = Number(bytes || 0)
  if (n < 1024) return n + ' B'
  const units = ['KB', 'MB', 'GB', 'TB', 'PB']
  let v = n / 1024
  let i = 0
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024
    i++
  }
  return v.toFixed(v >= 100 ? 0 : v >= 10 ? 1 : 2) + ' ' + units[i]
}
