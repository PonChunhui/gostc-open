<script setup>
import {computed} from "vue";

const props = defineProps({
  name: {type: String, required: true},
  size: {type: [Number, String], default: 22},
})

// feather 风格线性图标（stroke=currentColor），每个图标由若干基础 SVG 元素组成
const icons = {
  login: [
    {tag: 'path', attrs: {d: 'M15 3h4a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2h-4'}},
    {tag: 'polyline', attrs: {points: '10 17 15 12 10 7'}},
    {tag: 'line', attrs: {x1: 15, y1: 12, x2: 3, y2: 12}},
  ],
  'user-plus': [
    {tag: 'path', attrs: {d: 'M16 21v-2a4 4 0 0 0-4-4H5a4 4 0 0 0-4 4v2'}},
    {tag: 'circle', attrs: {cx: 8.5, cy: 7, r: 4}},
    {tag: 'line', attrs: {x1: 20, y1: 8, x2: 20, y2: 14}},
    {tag: 'line', attrs: {x1: 23, y1: 11, x2: 17, y2: 11}},
  ],
  user: [
    {tag: 'path', attrs: {d: 'M20 21v-2a4 4 0 0 0-4-4H8a4 4 0 0 0-4 4v2'}},
    {tag: 'circle', attrs: {cx: 12, cy: 7, r: 4}},
  ],
  lock: [
    {tag: 'rect', attrs: {x: 3, y: 11, width: 18, height: 11, rx: 2, ry: 2}},
    {tag: 'path', attrs: {d: 'M7 11V7a5 5 0 0 1 10 0v4'}},
  ],
  mail: [
    {tag: 'path', attrs: {d: 'M4 4h16c1.1 0 2 .9 2 2v12c0 1.1-.9 2-2 2H4c-1.1 0-2-.9-2-2V6c0-1.1.9-2 2-2z'}},
    {tag: 'polyline', attrs: {points: '22,6 12,13 2,6'}},
  ],
  phone: [
    {tag: 'rect', attrs: {x: 5, y: 2, width: 14, height: 20, rx: 2, ry: 2}},
    {tag: 'line', attrs: {x1: 12, y1: 18, x2: 12.01, y2: 18}},
  ],
  book: [
    {tag: 'path', attrs: {d: 'M2 3h6a4 4 0 0 1 4 4v14a3 3 0 0 0-3-3H2z'}},
    {tag: 'path', attrs: {d: 'M22 3h-6a4 4 0 0 0-4 4v14a3 3 0 0 1 3-3h7z'}},
  ],
  download: [
    {tag: 'path', attrs: {d: 'M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4'}},
    {tag: 'polyline', attrs: {points: '7 10 12 15 17 10'}},
    {tag: 'line', attrs: {x1: 12, y1: 15, x2: 12, y2: 3}},
  ],
  repeat: [
    {tag: 'polyline', attrs: {points: '17 1 21 5 17 9'}},
    {tag: 'path', attrs: {d: 'M3 11V9a4 4 0 0 1 4-4h14'}},
    {tag: 'polyline', attrs: {points: '7 23 3 19 7 15'}},
    {tag: 'path', attrs: {d: 'M21 13v2a4 4 0 0 1-4 4H3'}},
  ],
  shield: [
    {tag: 'path', attrs: {d: 'M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z'}},
  ],
  link: [
    {tag: 'path', attrs: {d: 'M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71'}},
    {tag: 'path', attrs: {d: 'M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71'}},
  ],
  globe: [
    {tag: 'circle', attrs: {cx: 12, cy: 12, r: 10}},
    {tag: 'line', attrs: {x1: 2, y1: 12, x2: 22, y2: 12}},
    {tag: 'path', attrs: {d: 'M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z'}},
  ],
  server: [
    {tag: 'rect', attrs: {x: 2, y: 2, width: 20, height: 8, rx: 2, ry: 2}},
    {tag: 'rect', attrs: {x: 2, y: 14, width: 20, height: 8, rx: 2, ry: 2}},
    {tag: 'line', attrs: {x1: 6, y1: 6, x2: 6.01, y2: 6}},
    {tag: 'line', attrs: {x1: 6, y1: 18, x2: 6.01, y2: 18}},
  ],
  terminal: [
    {tag: 'polyline', attrs: {points: '4 17 10 11 4 5'}},
    {tag: 'line', attrs: {x1: 12, y1: 19, x2: 20, y2: 19}},
  ],
  monitor: [
    {tag: 'rect', attrs: {x: 2, y: 3, width: 20, height: 14, rx: 2, ry: 2}},
    {tag: 'line', attrs: {x1: 8, y1: 21, x2: 16, y2: 21}},
    {tag: 'line', attrs: {x1: 12, y1: 17, x2: 12, y2: 21}},
  ],
  'hard-drive': [
    {tag: 'line', attrs: {x1: 22, y1: 12, x2: 2, y2: 12}},
    {tag: 'path', attrs: {d: 'M5.45 5.11 2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.45-6.89A2 2 0 0 0 16.76 4H7.24a2 2 0 0 0-1.79 1.11z'}},
    {tag: 'line', attrs: {x1: 6, y1: 16, x2: 6.01, y2: 16}},
    {tag: 'line', attrs: {x1: 10, y1: 16, x2: 10.01, y2: 16}},
  ],
  zap: [
    {tag: 'polygon', attrs: {points: '13 2 3 14 12 14 11 22 21 10 12 10 13 2'}},
  ],
  shuffle: [
    {tag: 'polyline', attrs: {points: '16 3 21 3 21 8'}},
    {tag: 'line', attrs: {x1: 4, y1: 20, x2: 21, y2: 3}},
    {tag: 'polyline', attrs: {points: '21 16 21 21 16 21'}},
    {tag: 'line', attrs: {x1: 15, y1: 15, x2: 21, y2: 21}},
    {tag: 'line', attrs: {x1: 4, y1: 4, x2: 9, y2: 9}},
  ],
  check: [
    {tag: 'polyline', attrs: {points: '20 6 9 17 4 12'}},
  ],
  activity: [
    {tag: 'polyline', attrs: {points: '22 12 18 12 15 21 9 3 6 12 2 12'}},
  ],
  'credit-card': [
    {tag: 'rect', attrs: {x: 1, y: 4, width: 22, height: 16, rx: 2, ry: 2}},
    {tag: 'line', attrs: {x1: 1, y1: 10, x2: 23, y2: 10}},
  ],
  layers: [
    {tag: 'polygon', attrs: {points: '12 2 2 7 12 12 22 7 12 2'}},
    {tag: 'polyline', attrs: {points: '2 17 12 22 22 17'}},
    {tag: 'polyline', attrs: {points: '2 12 12 17 22 12'}},
  ],
  'help-circle': [
    {tag: 'circle', attrs: {cx: 12, cy: 12, r: 10}},
    {tag: 'path', attrs: {d: 'M9.09 9a3 3 0 0 1 5.83 1c0 2-3 3-3 3'}},
    {tag: 'line', attrs: {x1: 12, y1: 17, x2: 12.01, y2: 17}},
  ],
  'arrow-right': [
    {tag: 'line', attrs: {x1: 5, y1: 12, x2: 19, y2: 12}},
    {tag: 'polyline', attrs: {points: '12 5 19 12 12 19'}},
  ],
  package: [
    {tag: 'line', attrs: {x1: 16.5, y1: 9.4, x2: 7.5, y2: 4.21}},
    {tag: 'path', attrs: {d: 'M21 16V8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73l7 4a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16z'}},
    {tag: 'polyline', attrs: {points: '3.27 6.96 12 12.01 20.73 6.96'}},
    {tag: 'line', attrs: {x1: 12, y1: 22.08, x2: 12, y2: 12}},
  ],
  'refresh-ccw': [
    {tag: 'polyline', attrs: {points: '1 4 1 10 7 10'}},
    {tag: 'polyline', attrs: {points: '23 20 23 14 17 14'}},
    {tag: 'path', attrs: {d: 'M20.49 9A9 9 0 0 0 5.64 5.64L1 10m22 4-4.64 4.36A9 9 0 0 1 3.51 15'}},
  ],
  github: [
    {tag: 'path', attrs: {d: 'M9 19c-5 1.5-5-2.5-7-3m14 6v-3.87a3.37 3.37 0 0 0-.94-2.61c3.14-.35 6.44-1.54 6.44-7A5.44 5.44 0 0 0 20 4.77 5.07 5.07 0 0 0 19.91 1S18.73.65 16 2.48a13.38 13.38 0 0 0-7 0C6.27.65 5.09 1 5.09 1A5.07 5.07 0 0 0 5 4.77a5.44 5.44 0 0 0-1.5 3.78c0 5.42 3.3 6.61 6.44 7A3.37 3.37 0 0 0 9 18.13V22'}},
  ],
}

const els = computed(() => icons[props.name] || [])
</script>

<template>
  <svg
      :width="size"
      :height="size"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="2"
      stroke-linecap="round"
      stroke-linejoin="round"
      aria-hidden="true"
      style="display:block"
  >
    <component v-for="(el, i) in els" :key="i" :is="el.tag" v-bind="el.attrs"/>
  </svg>
</template>
