<script setup>
import {onBeforeMount, ref} from "vue";
import {
  apiAdminSystemConfigSms,
  apiAdminSystemConfigSmsVerify,
  apiAdminSystemConfigQuery
} from "../../../api/admin/system_config.js";
import Modal from "../../../components/Modal.vue";
import {requiredRule} from "../../../utils/formDataRule.js";

const state = ref({
  data: {
    enable: '2',
    token: '',
  },
  submitLoading: false,
  verify: {
    data: {
      phone: '',
    },
    dataRules: {
      phone: requiredRule('手机号不能为空'),
    },
    loading: false,
    open: false,
  },
})

const openVerify = () => {
  state.value.verify.data = {
    phone: '',
  }
  state.value.verify.open = true
}

const closeVerify = () => {
  state.value.verify.open = false
}

const verifyRef = ref()
const verifyFunc = () => {
  verifyRef.value.validate(async valid => {
    if (!valid) {
      try {
        state.value.verify.loading = true
        await apiAdminSystemConfigSmsVerify(state.value.verify.data)
        $message.create('发送成功', {
          type: "success",
          duration: 1500,
          closable: true
        })
      } finally {
        state.value.verify.loading = false
      }
    }
  })
}

const submit = async () => {
  try {
    state.value.submitLoading = true
    await apiAdminSystemConfigSms(state.value.data)
    $message.success('保存成功', {
      showIcon: true,
      closable: true,
      duration: 1500,
    })
    await querySystemConfigFunc()
  } finally {
    state.value.submitLoading = false
  }
}

const querySystemConfigFunc = async () => {
  try {
    let res = await apiAdminSystemConfigQuery({kind: 'SystemConfigSms'})
    state.value.data = res.data
    if (state.value.data.enable === undefined || state.value.data.enable === null || state.value.data.enable === '') {
      state.value.data.enable = '2'
    }
    if (state.value.data.token === undefined || state.value.data.token === null) {
      state.value.data.token = ''
    }
  } finally {

  }
}

onBeforeMount(() => {
  querySystemConfigFunc()
})

</script>

<template>
  <div style="padding: 20px">
    <n-card title="短信配置">
      <n-form>
        <n-form-item label="启用/禁用">
          <n-switch
              :round="false"
              v-model:value="state.data.enable"
              checked-value="1"
              unchecked-value="2"
          >
            <template #checked>启用</template>
            <template #unchecked>禁用</template>
          </n-switch>
          <template #feedback>
            使用 spug 推送平台发送短信，启用前需填写推送Token；注册短信验证、短信登录依赖此服务
          </template>
        </n-form-item>
        <n-form-item label="推送Token">
          <n-input v-model:value="state.data.token" placeholder="spug 短信推送链接中的 Token，如 ZGQhcKmsTFadfMDW1Y3sYg"></n-input>
          <template #feedback>
            短信内容：您的验证码是${code}，${number}分钟内有效，如非本人操作请忽略。
          </template>
        </n-form-item>
        <n-space>
          <n-button type="success" size="small" @click="submit" :loading="state.submitLoading">保存</n-button>
          <n-button type="info" size="small" @click="openVerify">测试(保存后再点击测试)</n-button>
        </n-space>
      </n-form>
    </n-card>

    <Modal title="测试短信" :show="state.verify.open"
           @on-confirm="verifyFunc"
           :confirm-loading="state.verify.loading"
           @on-cancel="closeVerify"
           width="400px"
    >
      <n-form
          ref="verifyRef"
          :model="state.verify.data"
          :rules="state.verify.dataRules"
          :show-label="true"
          size="medium"
      >
        <n-form-item path="phone" label="手机号">
          <n-input
              v-model:value="state.verify.data.phone"
              placeholder="13800000000"
          />
        </n-form-item>
      </n-form>
    </Modal>
  </div>
</template>

<style scoped lang="scss">

</style>
