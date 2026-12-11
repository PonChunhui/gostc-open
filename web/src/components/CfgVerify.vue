<script setup>
import {ref, watch} from "vue";
import {useI18n} from "vue-i18n";
import {apiNormalFrpClientCfgVerify} from "../api/normal/frp_client_cfg.js";

// CfgVerify 配置隧道下发前静态校验（R7）：按钮 + 错误/警告面板。
// 纯静态校验，不保存不下发；内容或类型变化时清空上次结果。
const props = defineProps({
  type: {type: String, default: 'frpc'},
  content: {type: String, default: ''},
});
const emit = defineEmits(['verified']);
const {t} = useI18n();
const state = ref({loading: false, result: null});

watch(() => [props.content, props.type], () => {
  state.value.result = null;
});

const verifyFunc = async () => {
  if (!props.content || !props.content.trim()) {
    $message.create(t('cfgVerify.empty'), {type: 'warning', closable: true, duration: 1500});
    return;
  }
  try {
    state.value.loading = true;
    const res = await apiNormalFrpClientCfgVerify({type: props.type, content: props.content});
    state.value.result = res.data;
    emit('verified', res.data);
  } finally {
    state.value.loading = false;
  }
};
</script>

<template>
  <n-space vertical size="small" style="width: 100%">
    <n-button size="small" tertiary type="info" :loading="state.loading" :focusable="false" @click="verifyFunc">
      {{ t('cfgVerify.button') }}
    </n-button>
    <template v-if="state.result">
      <n-alert v-if="state.result.ok" type="success" :bordered="false" size="small">
        {{ t('cfgVerify.pass') }}<span v-if="state.result.format" style="opacity:0.7">（{{ t('cfgVerify.format') }}: {{ state.result.format.toUpperCase() }}）</span>
      </n-alert>
      <n-alert v-else type="error" :bordered="false" :title="t('cfgVerify.fail')">
        <div v-for="(e, i) in state.result.errors" :key="i" style="margin: 2px 0; word-break: break-all">
          <n-tag v-if="e.line > 0" size="small" type="error" bordered style="margin-right: 6px">
            {{ t('cfgVerify.lineCol', {line: e.line, col: e.column}) }}
          </n-tag>
          <span style="font-family: monospace; font-size: 0.9em">{{ e.field ? e.field + ': ' : '' }}{{ e.message }}</span>
        </div>
      </n-alert>
      <n-alert v-for="(w, i) in state.result.warnings" :key="'w' + i" type="warning" :bordered="false" size="small">
        {{ w }}
      </n-alert>
    </template>
  </n-space>
</template>

<style scoped lang="scss"></style>