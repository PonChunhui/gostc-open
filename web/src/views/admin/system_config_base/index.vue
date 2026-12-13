<script setup>
import {onBeforeMount, ref} from "vue";
import {apiAdminSystemConfigBase, apiAdminSystemConfigQuery} from "../../../api/admin/system_config.js";
import {apiAdminSystemUserGroupList} from "../../../api/admin/system_user_group.js";
import {randomString} from "../../../utils/random.js";

const state = ref({
  data: {
    title: '',
    favicon: '',
    baseUrl: '',
    checkIn:'2',
    checkInStart:0,
    checkInEnd:0,
    register:'2',
    registerGroupCode:'',
    registerEmailVerify:'2',
    registerSmsVerify:'2',
    loginSmsVerify:'2',
  },
  submitLoading: false,
})

const groupOptions = ref([{label: '无组（不限制）', value: ''}])
const loadGroups = async () => {
  const res = await apiAdminSystemUserGroupList({})
  groupOptions.value = [{label: '无组（不限制）', value: ''}].concat(
      (res.data || []).map(item => ({label: item.name, value: item.code}))
  )
}

const submit = async () => {
  try {
    state.value.submitLoading = true
    await apiAdminSystemConfigBase(state.value.data)
    $message.success('保存成功，刷新生效', {
      showIcon: true,
      closable: true,
      duration: 1500,
    })
    await querySystemConfigFunc()
  } finally {
    state.value.submitLoading = false
  }
}

const generateApiKeyFunc = ()=>{
  state.value.data.apiKey = randomString(32)
}

const querySystemConfigFunc = async ()=>{
  try {
    let res = await apiAdminSystemConfigQuery({kind: 'SystemConfigBase'})
    state.value.data = res.data
    if (state.value.data.registerGroupCode === undefined || state.value.data.registerGroupCode === null) {
      state.value.data.registerGroupCode = ''
    }
    if (state.value.data.registerEmailVerify === undefined || state.value.data.registerEmailVerify === null || state.value.data.registerEmailVerify === '') {
      state.value.data.registerEmailVerify = '2'
    }
    if (state.value.data.registerSmsVerify === undefined || state.value.data.registerSmsVerify === null || state.value.data.registerSmsVerify === '') {
      state.value.data.registerSmsVerify = '2'
    }
    if (state.value.data.loginSmsVerify === undefined || state.value.data.loginSmsVerify === null || state.value.data.loginSmsVerify === '') {
      state.value.data.loginSmsVerify = '2'
    }
  } finally {

  }
}

onBeforeMount(() => {
  querySystemConfigFunc()
  loadGroups()
})

</script>

<template>
  <div style="padding: 20px">
    <n-card title="基础配置">
      <n-form>
        <n-form-item label="标题">
          <n-input v-model:value="state.data.title"></n-input>
        </n-form-item>
        <n-form-item label="Favicon">
          <n-input v-model:value="state.data.favicon"></n-input>
        </n-form-item>
        <n-form-item label="基础URL(暂无实际作用，预留)">
          <n-input v-model:value="state.data.baseUrl"></n-input>
        </n-form-item>
        <n-form-item label="注册">
          <n-switch
              :round="false"
              v-model:value="state.data.register"
              checked-value="1"
              unchecked-value="2"
          >
            <template #checked>开启</template>
            <template #unchecked>关闭</template>
          </n-switch>
        </n-form-item>
        <n-form-item label="注册邮箱验证">
          <n-switch
              :round="false"
              v-model:value="state.data.registerEmailVerify"
              checked-value="1"
              unchecked-value="2"
          >
            <template #checked>开启</template>
            <template #unchecked>关闭</template>
          </n-switch>
          <template #feedback>
            开启后注册必须通过邮箱验证码，需先在邮件配置中启用邮件服务
          </template>
        </n-form-item>
        <n-form-item label="注册短信验证">
          <n-switch
              :round="false"
              v-model:value="state.data.registerSmsVerify"
              checked-value="1"
              unchecked-value="2"
          >
            <template #checked>开启</template>
            <template #unchecked>关闭</template>
          </n-switch>
          <template #feedback>
            开启后注册必须通过短信验证码，需先在短信配置中启用短信服务；与邮箱验证同时开启时任选其一通过即可
          </template>
        </n-form-item>
        <n-form-item label="短信登录">
          <n-switch
              :round="false"
              v-model:value="state.data.loginSmsVerify"
              checked-value="1"
              unchecked-value="2"
          >
            <template #checked>开启</template>
            <template #unchecked>关闭</template>
          </n-switch>
          <template #feedback>
            开启后登录页显示「短信登录」页签，已绑定手机号的用户可免密登录，需先在短信配置中启用短信服务
          </template>
        </n-form-item>
        <n-form-item label="注册默认会员套餐">
          <n-select
              v-model:value="state.data.registerGroupCode"
              :options="groupOptions"
              filterable
              placeholder="选择新用户注册后默认加入的会员套餐"
          ></n-select>
        </n-form-item>
        <n-form-item label="签到">
          <n-switch
              :round="false"
              v-model:value="state.data.checkIn"
              checked-value="1"
              unchecked-value="2"
          >
            <template #checked>开启</template>
            <template #unchecked>关闭</template>
          </n-switch>
        </n-form-item>
        <n-form-item label="签到积分范围">
          <n-input-group>
            <n-input-number :min="0" placeholder="最小" v-model:value="state.data.checkInStart"></n-input-number>
            <n-input-number :min="0" placeholder="最多" v-model:value="state.data.checkInEnd"></n-input-number>
          </n-input-group>
        </n-form-item>
        <n-button type="success" size="small" @click="submit" :loading="state.submitLoading">保存</n-button>
      </n-form>
    </n-card>
  </div>
</template>

<style scoped lang="scss">

</style>