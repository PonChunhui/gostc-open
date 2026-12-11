<script setup>
import {computed, ref} from "vue";
import {NIcon} from "naive-ui";
import router from "../../router/index.js";
import {appStore} from "../../store/app.js";
import {localStore} from "../../store/local.js";
import Modal from "../../components/Modal.vue";
import {requiredRule} from "../../utils/formDataRule.js";
import {apiAuthCloseOtp, apiAuthGenOtp, apiAuthOpenOtp, apiAuthPassword} from "../../api/auth/index.js";

const avatarInitial = computed(() => (appStore().userInfo.account || 'U').trim().charAt(0).toUpperCase())
const isAdmin = computed(() => appStore().userInfo.admin === 1)
const otpEnabled = computed(() => appStore().userInfo.otp !== 2)

const state = ref({
  password: {
    data: {oldPwd: '', newPwd: ''},
    dataRules: {
      oldPwd: requiredRule('请输入原密码'),
      newPwd: requiredRule('请输入新密码'),
    },
    open: false,
    loading: false,
  },
  openOtp: {
    data: {key: '', value: ''},
    img: '',
    open: false,
    loading: false,
    genOtpLoading: false,
  },
})

const userOptions = computed(() => [
  {label: '个人仪表盘', key: 'dashboard'},
  {label: '修改密码', key: 'password'},
  {label: otpEnabled.value ? '二步验证(已开启)' : '二步验证(未开启)', key: 'otp'},
  {type: 'divider', key: 'd1'},
  {label: '退出登录', key: 'logout'},
])

const onUserSelect = (key) => {
  if (key === 'dashboard') {
    router.push({name: 'Dashboard'})
  } else if (key === 'password') {
    openPwdModal()
  } else if (key === 'otp') {
    if (otpEnabled.value) {
      confirmCloseOtp()
    } else {
      openOtpModal()
    }
  } else if (key === 'logout') {
    logoutFunc()
  }
}

const logoutFunc = () => {
  localStore().auth.token = ''
  localStore().auth.expAt = ''
  window.location.reload()
}

// ---------- 修改密码 ----------
const passwordRef = ref()
const openPwdModal = () => {
  state.value.password.data = {oldPwd: '', newPwd: ''}
  state.value.password.open = true
}
const passwordFunc = () => {
  passwordRef.value.validate(async valid => {
    if (!valid) {
      try {
        state.value.password.loading = true
        await apiAuthPassword(state.value.password.data)
        state.value.password.open = false
        localStore().auth.expAt = ''
        localStore().auth.token = ''
        window.location.reload()
      } finally {
        state.value.password.loading = false
      }
    }
  })
}

// ---------- 二步验证 ----------
const genOtpFunc = async () => {
  try {
    state.value.openOtp.genOtpLoading = true
    let res = await apiAuthGenOtp()
    state.value.openOtp.data.key = res.data.key
    state.value.openOtp.img = res.data.img
  } finally {
    state.value.openOtp.genOtpLoading = false
  }
}
const otpImageComputed = computed(() => 'data:image/png;base64,' + state.value.openOtp.img)
const openOtpModal = () => {
  genOtpFunc()
  state.value.openOtp.data.value = ''
  state.value.openOtp.open = true
}
const openOtpFunc = async () => {
  if (!state.value.openOtp.data.value) {
    $message.create('请输入TOTP工具生成的数字', {
      type: 'warning',
      closable: true,
      duration: 1500,
    })
    return
  }
  try {
    state.value.openOtp.loading = true
    await apiAuthOpenOtp(state.value.openOtp.data)
    appStore().userInfo.otp = 1
    state.value.openOtp.open = false
  } catch (err) {
    await genOtpFunc()
  } finally {
    state.value.openOtp.loading = false
  }
}
const confirmCloseOtp = () => {
  $dialog.warning({
    title: '关闭二步验证',
    content: '确认关闭吗？',
    positiveText: '关闭',
    negativeText: '取消',
    onPositiveClick: async () => {
      await apiAuthCloseOtp()
      appStore().userInfo.otp = 2
    },
  })
}
</script>

<template>
  <n-dropdown trigger="click" :options="userOptions" @select="onUserSelect">
    <div class="header-user">
      <n-avatar round :size="30" class="user-avatar">{{ avatarInitial }}</n-avatar>
      <span v-if="appStore().width >= 500" class="user-account">{{ appStore().userInfo.account }}</span>
      <n-tag v-if="appStore().width >= 500" size="small" :bordered="false"
             :type="isAdmin ? 'info' : 'default'">
        {{ isAdmin ? '管理员' : '用户' }}
      </n-tag>
      <n-icon :size="14">
        <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor"
             stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <path d="M6 9l6 6 6-6"></path>
        </svg>
      </n-icon>
    </div>
  </n-dropdown>

  <Modal
      :show="state.password.open"
      title="修改密码"
      width="400px"
      confirm-text="保存"
      cancel-text="取消"
      :confirm-loading="state.password.loading"
      @on-confirm="passwordFunc"
      @on-cancel="state.password.open = false"
      mask-close
  >
    <n-form ref="passwordRef" :rules="state.password.dataRules" :model="state.password.data">
      <n-form-item path="oldPwd" label="原密码">
        <n-input v-model:value.trim="state.password.data.oldPwd" type="password" show-password-on="click"></n-input>
      </n-form-item>
      <n-form-item path="newPwd" label="新密码">
        <n-input v-model:value.trim="state.password.data.newPwd" type="password" show-password-on="click"></n-input>
      </n-form-item>
    </n-form>
  </Modal>

  <Modal
      title="二步验证"
      :show="state.openOtp.open"
      confirm-text="绑定"
      width="500px"
      @on-cancel="state.openOtp.open = false"
      @on-confirm="openOtpFunc"
      :confirm-loading="state.openOtp.loading"
  >
    <n-grid :x-gap="12" :y-gap="12" :cols="2">
      <n-grid-item :span="6">
        <div style="display: flex;align-items: center;justify-content: center">
          <img alt="" style="width: 100%;max-width:200px;object-fit: fill" :src="otpImageComputed">
        </div>
      </n-grid-item>
      <n-grid-item :span="18">
        <span>请使用任意二步验证APP或者支持二步验证的密码管理软件扫描左侧二维码添加本站。扫描完成后请填写二步验证APP给出的6位验证码以开启二步验证。</span>
        <br>
        <br>
        <n-input placeholder="TOTP验证码" v-model:value="state.openOtp.data.value"></n-input>
      </n-grid-item>
    </n-grid>
  </Modal>
</template>

<style lang="scss" scoped>
.header-user {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 4px 8px;
  border-radius: var(--border-radius, 8px);
  cursor: pointer;
  user-select: none;
  transition: background-color .2s ease;

  &:hover {
    background-color: rgba(128, 128, 128, .12);
  }

  .user-avatar {
    background-color: var(--primary-color, #2299dd);
    color: #fff;
    font-weight: 600;
    flex-shrink: 0;
  }

  .user-account {
    max-width: 120px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: 13px;
  }
}
</style>
