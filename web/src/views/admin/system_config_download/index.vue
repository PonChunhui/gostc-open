<script setup>
import {onBeforeMount, ref} from "vue";
import {apiAdminSystemConfigDownload, apiAdminSystemConfigQuery} from "../../../api/admin/system_config.js";

const state = ref({
  list: [],
  submitLoading: false,
})

const loadFunc = async () => {
  const res = await apiAdminSystemConfigQuery({kind: 'SystemConfigDownload'})
  const list = (res.data && res.data.list) || []
  state.value.list = list.map(item => ({
    name: item.name || '',
    url: item.url || '',
    desc: item.desc || '',
    sizeMB: item.size > 0 ? Math.round(item.size / 1024 / 1024 * 100) / 100 : null,
  }))
}

const addRow = () => {
  state.value.list.push({name: '', url: '', desc: '', sizeMB: null})
}

const removeRow = (index) => {
  state.value.list.splice(index, 1)
}

const submit = async () => {
  for (const item of state.value.list) {
    if (!item.name || !item.name.trim()) {
      $message.error('文件名不能为空', {showIcon: true, closable: true})
      return
    }
    if (item.url && !/^https?:\/\//.test(item.url)) {
      $message.error('外链需以 http:// 或 https:// 开头', {showIcon: true, closable: true})
      return
    }
    if (item.sizeMB != null && item.sizeMB < 0) {
      $message.error('文件大小不能为负数', {showIcon: true, closable: true})
      return
    }
  }
  try {
    state.value.submitLoading = true
    const list = state.value.list.map(item => ({
      name: item.name,
      url: item.url,
      desc: item.desc,
      size: item.sizeMB > 0 ? Math.round(item.sizeMB * 1024 * 1024) : 0,
    }))
    await apiAdminSystemConfigDownload({list})
    $message.success('保存成功，刷新生效', {showIcon: true, closable: true, duration: 1500})
    await loadFunc()
  } finally {
    state.value.submitLoading = false
  }
}

onBeforeMount(() => {
  loadFunc()
})
</script>

<template>
  <div style="padding: 20px">
    <n-card title="客户端下载配置">
      <n-alert type="info" :show-icon="true" style="margin-bottom: 16px">
        配置外链后，下载页将直接跳转外部存储（如 OSS 对象存储）下载；未配置外链的安装包仍走服务器本地下载兜底。文件名建议与安装包一致，用于自动识别平台与类型描述；填写「说明」后下载页将优先显示自定义说明。大小按 MB 填写（保存时自动换算为字节）。
      </n-alert>

      <div class="row header">
        <span class="col-name">文件名</span>
        <span class="col-url">外链 URL（http/https，留空走本地）</span>
        <span class="col-desc">安装包说明（可选）</span>
        <span class="col-size">大小（MB，可选）</span>
        <span class="col-op">操作</span>
      </div>
      <div class="row" v-for="(item, index) in state.list" :key="index">
        <n-input class="col-name" v-model:value="item.name" placeholder="如 gostc-gui.exe"/>
        <n-input class="col-url" v-model:value="item.url" placeholder="https://your-bucket.oss-cn-xxx.aliyuncs.com/gostc-gui.exe"/>
        <n-input class="col-desc" v-model:value="item.desc" placeholder="如 Windows 图形版，推荐新手使用"/>
        <n-input-number class="col-size" v-model:value="item.sizeMB" :min="0" :precision="2" :show-button="false" placeholder="0"/>
        <n-button class="col-op" size="small" type="error" quaternary @click="removeRow(index)">删除</n-button>
      </div>
      <n-empty v-if="state.list.length === 0" description="暂无配置，点击下方「添加一行」" style="margin: 20px 0"/>

      <n-space style="margin-top: 16px">
        <n-button size="small" @click="addRow">添加一行</n-button>
        <n-button size="small" type="success" :loading="state.submitLoading" @click="submit">保存</n-button>
      </n-space>
    </n-card>
  </div>
</template>

<style scoped lang="scss">
.row {
  display: grid;
  grid-template-columns: 200px 1fr 220px 120px 70px;
  gap: 12px;
  align-items: center;
  margin-bottom: 10px;

  &.header {
    font-size: .85em;
    opacity: .7;
    margin-bottom: 6px;
  }
}

@media (max-width: 768px) {
  .row {
    grid-template-columns: 1fr;

    &.header {
      display: none;
    }
  }
}
</style>
