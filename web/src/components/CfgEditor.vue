<script setup>
import {computed, ref, watch} from "vue";
import {useI18n} from "vue-i18n";
import Codemirror from "vue-codemirror";
import {basicSetup} from "codemirror";
import {StreamLanguage} from "@codemirror/language";
import {toml} from "@codemirror/legacy-modes/mode/toml";
import {properties} from "@codemirror/legacy-modes/mode/properties";
import {oneDark} from "@codemirror/theme-one-dark";
import {Decoration, EditorView} from "@codemirror/view";
import {StateEffect, StateField} from "@codemirror/state";
import {localStore} from "../store/local.js";
import {cfgSamples} from "../utils/cfgSamples.js";

// CfgEditor 配置隧道编辑器（增强期3）：CodeMirror 高亮（TOML/INI 自动识别）+
// 行号 + 暗色跟随 + 示例模板 + 校验错误行红色装饰 + 治理边界提示。
const props = defineProps({
  content: {type: String, default: ''},
  type: {type: String, default: 'frpc'},
  errorLine: {type: Number, default: 0},
});
const emit = defineEmits(['update:content']);
const {t} = useI18n();
const local = localStore();
const cmRef = ref();

// INI/TOML 模式识别：[common] 段为 INI 旧格式特征；仅在识别结果变化时切换，避免每次键入重配置。
const mode = ref('toml');
watch(() => props.content, (c) => {
  const m = /\[common\]/i.test(c || '') ? 'ini' : 'toml';
  if (m !== mode.value) mode.value = m;
}, {immediate: true});

// 错误行装饰：StateEffect 驱动，内容变化时装饰随 changes 映射。
const setErrorLine = StateEffect.define();
const errorLineField = StateField.define({
  create: () => Decoration.none,
  update(deco, tr) {
    deco = deco.map(tr.changes);
    for (const e of tr.effects) {
      if (e.is(setErrorLine)) {
        if (!e.value || e.value < 1) return Decoration.none;
        const n = Math.min(e.value, tr.state.doc.lines);
        const line = tr.state.doc.line(n);
        return Decoration.set([Decoration.line({class: 'cm-error-line'}).range(line.from)]);
      }
    }
    return deco;
  },
  provide: f => EditorView.decorations.from(f),
});

const extensions = computed(() => [
  basicSetup,
  StreamLanguage.define(mode.value === 'ini' ? properties : toml),
  EditorView.lineWrapping,
  errorLineField,
  EditorView.theme({
    '.cm-error-line': {backgroundColor: 'rgba(245, 108, 108, 0.18)'},
    '&': {fontSize: '13px', border: '1px solid var(--border-color)', borderRadius: '4px'},
    '.cm-scroller': {fontFamily: 'ui-monospace, SFMono-Regular, Menlo, monospace'},
  }),
  ...(local.darkTheme ? [oneDark] : []),
]);

watch(() => props.errorLine, (n) => {
  const view = cmRef.value?.view;
  if (!view) return;
  view.dispatch({effects: setErrorLine.of(n || 0)});
  if (n > 0 && n <= view.state.doc.lines) {
    const pos = view.state.doc.line(n).from;
    view.dispatch({effects: EditorView.scrollIntoView(pos, {y: 'center'})});
  }
});

const onInput = (val) => emit('update:content', val);

const sampleOptions = cfgSamples.map((s, i) => ({label: s.label, value: i}));
const fillSample = (i) => {
  if (i === null || i === undefined) return;
  const s = cfgSamples[i];
  emit('update:content', s.content);
  $message.create(t('cfgVerify.samplePlaceholder'), {type: 'info', closable: true, duration: 1500});
};
</script>

<template>
  <div style="width: 100%">
    <n-space vertical size="small" style="width: 100%">
      <n-select
          size="small"
          :value="null"
          :options="sampleOptions"
          :placeholder="t('cfgVerify.samples') + ' · ' + t('cfgVerify.samplePlaceholder')"
          @update:value="fillSample"
      />
      <Codemirror
          ref="cmRef"
          :model-value="props.content"
          :extensions="extensions"
          :style="{height: '320px', width: '100%'}"
          @update:model-value="onInput"
      />
      <n-alert type="info" :bordered="false" size="small">
        {{ t('cfgVerify.governance') }}
      </n-alert>
    </n-space>
  </div>
</template>

<style scoped lang="scss"></style>