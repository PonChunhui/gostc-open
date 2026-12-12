<script setup>
import {computed, onBeforeMount, onBeforeUnmount, ref} from "vue";
import {useRoute} from "vue-router";
import {useThemeVars} from "naive-ui";
import {apiAuthCaptcha, apiAuthGenLoginSmsCode, apiAuthGenRegisterEmailCode, apiAuthGenRegisterSmsCode, apiAuthLogin, apiAuthLoginOtp, apiAuthLoginSms, apiAuthRegister} from "../../api/auth/index.js";
import {localStore} from "../../store/local.js";
import {appStore} from "../../store/app.js";
import {requiredRule} from "../../utils/formDataRule.js";
import router from "../../router/index.js";
import HomeIcon from "../../components/HomeIcon.vue";

const route = useRoute()
const themeVars = useThemeVars()

const state = ref({
  tabsValue: 'login',
  captcha: {
    src: '',
    loading: false,
    security: true,
  },
  login: {
    loading: false,
    data: {
      account: '',
      password: '',
      captchaKey: '',
      captchaValue: ''
    },
    dataRules: {
      account: requiredRule('请输入账号'),
      password: requiredRule('请输入密码'),
      captchaValue: requiredRule('请输入验证码'),
    }
  },
  register: {
    loading: false,
    genLoading: false,
    data: {
      account: '',
      password: '',
      captchaKey: '',
      captchaValue: '',
      email: '',
      emailKey: '',
      emailCode: '',
      phone: '',
      phoneKey: '',
      phoneCode: '',
    },
  },
  smsLogin: {
    loading: false,
    genLoading: false,
    data: {
      phone: '',
      captchaKey: '',
      captchaValue: '',
      key: '',
      code: '',
    },
  },
  loginOtp: {
    data: {
      key: '',
      value: '',
    },
    loading: false,
    dataRules: {
      value: requiredRule('请输入验证码'),
    }
  }
})

const emailVerify = computed(() => appStore().siteConfig.registerEmailVerify === '1')
const smsVerify = computed(() => appStore().siteConfig.registerSmsVerify === '1')
const loginSmsVerify = computed(() => appStore().siteConfig.loginSmsVerify === '1')

// 邮箱+短信验证都开启时由用户选择验证通道；只开启其一时固定为该通道
const registerChannel = ref('email')
const activeChannel = computed(() => {
  if (emailVerify.value && smsVerify.value) return registerChannel.value
  if (emailVerify.value) return 'email'
  if (smsVerify.value) return 'sms'
  return ''
})

const phoneRule = {
  key: 'phone',
  trigger: ['blur', 'input'],
  validator: (rule, value) => {
    if (value && !/^1\d{10}$/.test(value)) {
      return new Error('手机号格式错误')
    }
    return true
  }
}

const registerRules = computed(() => {
  const rules = {
    account: {...requiredRule('请输入账号'), key: 'account'},
    password: {...requiredRule('请输入密码'), key: 'password'},
  }
  const ch = activeChannel.value
  if (ch === 'email') {
    rules.email = [
      {...requiredRule('请输入邮箱'), key: 'email'},
      {
        key: 'email',
        trigger: ['blur', 'input'],
        validator: (rule, value) => {
          if (value && !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(value)) {
            return new Error('邮箱格式错误')
          }
          return true
        }
      }
    ]
    // 发送邮箱验证码后图形验证码已被消费，最终注册不再必填；重新发送时由按钮禁用条件保证填写
    if (state.value.register.data.emailKey === '') {
      rules.captchaValue = {...requiredRule('请输入图形验证码'), key: 'captchaValue'}
    }
    rules.emailCode = {...requiredRule('请输入邮箱验证码'), key: 'emailCode'}
  } else if (ch === 'sms') {
    rules.phone = [
      {...requiredRule('请输入手机号'), key: 'phone'},
      phoneRule
    ]
    if (state.value.register.data.phoneKey === '') {
      rules.captchaValue = {...requiredRule('请输入图形验证码'), key: 'captchaValue'}
    }
    rules.phoneCode = {...requiredRule('请输入短信验证码'), key: 'phoneCode'}
  } else {
    rules.captchaValue = {...requiredRule('请输入验证码'), key: 'captchaValue'}
    // 图形验证码注册模式：邮箱选填，仅校验格式
    rules.email = [{
      key: 'email',
      trigger: ['blur', 'input'],
      validator: (rule, value) => {
        if (value && !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(value)) {
          return new Error('邮箱格式错误')
        }
        return true
      }
    }]
  }
  return rules
})

const smsLoginRules = computed(() => {
  const rules = {
    phone: [
      {...requiredRule('请输入手机号'), key: 'phone'},
      phoneRule
    ],
    code: {...requiredRule('请输入短信验证码'), key: 'code'},
  }
  if (state.value.smsLogin.data.key === '') {
    rules.captchaValue = {...requiredRule('请输入图形验证码'), key: 'captchaValue'}
  }
  return rules
})

// 60秒重发倒计时工厂（注册邮箱/注册短信/短信登录各一份）
const makeCountdown = () => {
  const value = ref(0)
  let timer = null
  const stop = () => {
    if (timer) {
      clearInterval(timer)
      timer = null
    }
    value.value = 0
  }
  const start = () => {
    stop()
    value.value = 60
    timer = setInterval(() => {
      value.value -= 1
      if (value.value <= 0) {
        stop()
      }
    }, 1000)
  }
  return {value, start, stop}
}
const emailCd = makeCountdown()
const emailCountdown = emailCd.value
const startEmailCountdown = emailCd.start
const stopEmailCountdown = emailCd.stop
const registerSmsCd = makeCountdown()
const registerSmsCountdown = registerSmsCd.value
const startRegisterSmsCountdown = registerSmsCd.start
const stopRegisterSmsCountdown = registerSmsCd.stop
const loginSmsCd = makeCountdown()
const loginSmsCountdown = loginSmsCd.value
const startLoginSmsCountdown = loginSmsCd.start
const stopLoginSmsCountdown = loginSmsCd.stop
onBeforeUnmount(() => {
  stopEmailCountdown()
  stopRegisterSmsCountdown()
  stopLoginSmsCountdown()
})

const refreshCaptchaFunc = async () => {
  try {
    state.value.captcha.loading = true
    let res = await apiAuthCaptcha()
    state.value.login.data.captchaKey = res.data.key
    state.value.register.data.captchaKey = res.data.key
    state.value.smsLogin.data.captchaKey = res.data.key
    state.value.captcha.src = res.data?.bs64
    state.value.captcha.security = res.data?.security
  } finally {
    state.value.captcha.loading = false
  }
}

const otpRef = ref()
const loginOtpFunc = () => {
  otpRef.value.validate(async (valid) => {
    if (!valid) {
      try {
        state.value.loginOtp.loading = true
        let res = await apiAuthLoginOtp(state.value.loginOtp.data)
        localStore().auth.token = res.data.token
        localStore().auth.tokenExpAt = res.data.tokenExpAt
        window.location.reload()
      } finally {
        state.value.loginOtp.loading = false
      }
    }
  });
}

const loginRef = ref()
const loginFunc = () => {
  loginRef.value.validate(async (errors) => {
    if (!errors) {
      try {
        state.value.login.loading = true
        let res = await apiAuthLogin(state.value.login.data)
        if (res.data.otp === 1) {
          state.value.loginOtp.data.key = res.data.token
        } else {
          localStore().auth.token = res.data.token
          localStore().auth.expAt = res.data.expAt
          window.location.reload()
        }
      } catch (err) {
        await refreshCaptchaFunc()
      } finally {
        state.value.login.loading = false
      }
    }
  });
}

const registerRef = ref()
const genRegisterEmailCodeFunc = () => {
  registerRef.value.validate(async (errors) => {
    if (!errors) {
      try {
        state.value.register.genLoading = true
        let res = await apiAuthGenRegisterEmailCode({
          target: state.value.register.data.email,
          captchaKey: state.value.register.data.captchaKey,
          captchaValue: state.value.register.data.captchaValue,
        })
        state.value.register.data.emailKey = res.data
        state.value.register.data.captchaValue = ''
        await refreshCaptchaFunc()
        startEmailCountdown()
        $message.create('验证码已发送，请查收邮件', {
          type: "success",
          duration: 3000
        })
      } catch (err) {
        await refreshCaptchaFunc()
      } finally {
        state.value.register.genLoading = false
      }
    }
  }, (rule) => rule.key === 'email' || rule.key === 'captchaValue')
}

const genRegisterSmsCodeFunc = () => {
  registerRef.value.validate(async (errors) => {
    if (!errors) {
      try {
        state.value.register.genLoading = true
        let res = await apiAuthGenRegisterSmsCode({
          target: state.value.register.data.phone,
          captchaKey: state.value.register.data.captchaKey,
          captchaValue: state.value.register.data.captchaValue,
        })
        state.value.register.data.phoneKey = res.data
        state.value.register.data.captchaValue = ''
        await refreshCaptchaFunc()
        startRegisterSmsCountdown()
        $message.create('验证码已发送，请查收短信', {
          type: "success",
          duration: 3000
        })
      } catch (err) {
        await refreshCaptchaFunc()
      } finally {
        state.value.register.genLoading = false
      }
    }
  }, (rule) => rule.key === 'phone' || rule.key === 'captchaValue')
}

const loginSmsRef = ref()
const genLoginSmsCodeFunc = () => {
  loginSmsRef.value.validate(async (errors) => {
    if (!errors) {
      try {
        state.value.smsLogin.genLoading = true
        let res = await apiAuthGenLoginSmsCode({
          target: state.value.smsLogin.data.phone,
          captchaKey: state.value.smsLogin.data.captchaKey,
          captchaValue: state.value.smsLogin.data.captchaValue,
        })
        state.value.smsLogin.data.key = res.data
        state.value.smsLogin.data.captchaValue = ''
        await refreshCaptchaFunc()
        startLoginSmsCountdown()
        $message.create('验证码已发送，请查收短信', {
          type: "success",
          duration: 3000
        })
      } catch (err) {
        await refreshCaptchaFunc()
      } finally {
        state.value.smsLogin.genLoading = false
      }
    }
  }, (rule) => rule.key === 'phone' || rule.key === 'captchaValue')
}

const loginSmsFunc = () => {
  if (state.value.smsLogin.data.key === '') {
    $message.create('请先发送短信验证码', {
      type: "warning",
      duration: 3000
    })
    return
  }
  loginSmsRef.value.validate(async (errors) => {
    if (!errors) {
      try {
        state.value.smsLogin.loading = true
        let res = await apiAuthLoginSms({
          phone: state.value.smsLogin.data.phone,
          key: state.value.smsLogin.data.key,
          code: state.value.smsLogin.data.code,
        })
        if (res.data.otp === 1) {
          // 开启TOTP的账号：切到登录页签复用两步验证表单
          state.value.loginOtp.data.key = res.data.token
          state.value.tabsValue = 'login'
        } else {
          localStore().auth.token = res.data.token
          localStore().auth.expAt = res.data.expAt
          window.location.reload()
        }
      } catch (err) {
        // 验证码错误等失败保留key，用户可重输验证码
      } finally {
        state.value.smsLogin.loading = false
      }
    }
  })
}

const registerFunc = () => {
  const ch = activeChannel.value
  if (ch === 'email' && state.value.register.data.emailKey === '') {
    $message.create('请先发送邮箱验证码', {
      type: "warning",
      duration: 3000
    })
    return
  }
  if (ch === 'sms' && state.value.register.data.phoneKey === '') {
    $message.create('请先发送短信验证码', {
      type: "warning",
      duration: 3000
    })
    return
  }
  registerRef.value.validate(async (errors) => {
    if (!errors) {
      try {
        state.value.register.loading = true
        const d = state.value.register.data
        // 只提交活动验证通道的字段
        const payload = {account: d.account, password: d.password}
        if (ch === 'email') {
          payload.email = d.email
          payload.emailKey = d.emailKey
          payload.emailCode = d.emailCode
        } else if (ch === 'sms') {
          payload.phone = d.phone
          payload.phoneKey = d.phoneKey
          payload.phoneCode = d.phoneCode
        } else {
          payload.captchaKey = d.captchaKey
          payload.captchaValue = d.captchaValue
          // 图形验证码注册模式：邮箱选填，随注册提交绑定
          if (d.email) payload.email = d.email
        }
        await apiAuthRegister(payload)
        $message.create('注册成功', {
          type: "success",
          showIcon: false,
          duration: 3000
        })
        state.value.login.data.account = d.account
        state.value.login.data.password = d.password
        state.value.tabsValue = 'login'
        d.account = ''
        d.password = ''
        d.email = ''
        d.emailKey = ''
        d.emailCode = ''
        d.phone = ''
        d.phoneKey = ''
        d.phoneCode = ''
        d.captchaValue = ''
        stopEmailCountdown()
        stopRegisterSmsCountdown()
        await refreshCaptchaFunc()
      } catch (err) {
        if (ch === '') {
          await refreshCaptchaFunc()
        }
      } finally {
        state.value.register.loading = false
      }
    }
  });
}

onBeforeMount(() => {
  if (route.query.tab === 'register' && appStore().siteConfig.register === '1') {
    state.value.tabsValue = 'register'
  }
  refreshCaptchaFunc()
})

</script>

<template>
  <div class="login">
    <div class="glow" aria-hidden="true"></div>
    <div class="shell">
      <!-- 桌面品牌区 -->
      <aside class="brand-panel">
        <div class="brand" @click="router.push({name: 'Home'})">
          <img v-if="appStore().siteConfig.favicon" :src="appStore().siteConfig.favicon" class="logo" alt="">
          <span class="brand-name">{{ appStore().siteConfig.title }}</span>
        </div>
        <h1 class="brand-slogan">基于 FRP 的<br>内网穿透管理平台</h1>
        <p class="brand-sub">端口转发 · 私有隧道 · P2P 穿透，一个面板统一管理。</p>
        <ul class="brand-points">
          <li>
            <span class="point-icon"><HomeIcon name="repeat" :size="18"/></span>
            多协议转发，TCP / UDP / HTTP / HTTPS
          </li>
          <li>
            <span class="point-icon"><HomeIcon name="shield" :size="18"/></span>
            TLS 加密隧道，安全可控
          </li>
          <li>
            <span class="point-icon"><HomeIcon name="server" :size="18"/></span>
            多节点集群，运行状态一目了然
          </li>
        </ul>
      </aside>

      <!-- 登录卡片 -->
      <n-card class="auth-card">
        <div class="card-head" @click="router.push({name: 'Home'})">
          <img v-if="appStore().siteConfig.favicon" :src="appStore().siteConfig.favicon" class="mini-logo" alt="">
          <span class="card-title">{{ appStore().siteConfig.title }}</span>
        </div>
        <n-tabs type="segment" animated v-model:value="state.tabsValue">
          <n-tab-pane name="login" tab="登录">
            <n-form
                v-if="state.loginOtp.data.key===''"
                ref="loginRef"
                :model="state.login.data"
                :rules="state.login.dataRules"
                :show-label="false"
                size="large"
            >
              <n-form-item path="account" label="账号">
                <n-input
                    v-model:value="state.login.data.account"
                    placeholder="账号"
                >
                  <template #prefix><HomeIcon name="user" :size="16" class="input-icon"/></template>
                </n-input>
              </n-form-item>
              <n-form-item path="password" label="密码">
                <n-input
                    v-model:value="state.login.data.password"
                    type="password"
                    placeholder="密码"
                    show-password-on="click"
                >
                  <template #prefix><HomeIcon name="lock" :size="16" class="input-icon"/></template>
                </n-input>
              </n-form-item>
              <n-form-item path="captchaValue" label="验证码" v-if="!state.captcha.security">
                <n-input
                    v-model:value="state.login.data.captchaValue"
                    placeholder="验证码"
                />
                <n-tooltip trigger="hover">
                  <template #trigger>
                    <n-spin :show="state.captcha.loading" size="small" :delay="200" style="height: 40px">
                      <n-image
                          height="40"
                          @click="refreshCaptchaFunc"
                          class="captcha-img"
                          :src="'data:image/jpeg;base64,' + state.captcha.src"
                          preview-disabled
                      />
                    </n-spin>
                  </template>
                  点击刷新
                </n-tooltip>
              </n-form-item>
              <n-button style="width: 100%" type="primary" @click="loginFunc" :loading="state.login.loading">
                登录
              </n-button>
            </n-form>
            <n-form
                v-else
                ref="otpRef"
                :model="state.loginOtp.data"
                :rules="state.loginOtp.dataRules"
                :show-label="false"
                size="large"
            >
              <n-form-item path="value" label="验证码">
                <n-input
                    v-model:value="state.loginOtp.data.value"
                    placeholder="请输入TOTP验证码"
                >
                  <template #prefix><HomeIcon name="shield" :size="16" class="input-icon"/></template>
                </n-input>
              </n-form-item>
              <n-button style="width: 100%" type="primary" @click="loginOtpFunc" :loading="state.loginOtp.loading">
                验证登录
              </n-button>
            </n-form>
            <div class="links-row">
              <div class="links-left">
                <n-button text size="small" @click="router.push({name: 'Home'})">返回首页</n-button>
                <n-button text size="small" tag="a" href="/docs/" target="_blank">帮助文档</n-button>
              </div>
              <n-button text type="primary" size="small" @click="router.push({name:'ResetPassword'})">忘记密码？</n-button>
            </div>
          </n-tab-pane>

          <n-tab-pane name="smsLogin" tab="短信登录" v-if="loginSmsVerify">
            <n-form
                ref="loginSmsRef"
                :model="state.smsLogin.data"
                :rules="smsLoginRules"
            >
              <n-form-item path="phone" label="手机号">
                <n-input
                    v-model:value="state.smsLogin.data.phone"
                    placeholder="已绑定的手机号"
                >
                  <template #prefix><HomeIcon name="phone" :size="16" class="input-icon"/></template>
                </n-input>
              </n-form-item>
              <n-form-item path="captchaValue" label="验证码">
                <n-input
                    v-model:value="state.smsLogin.data.captchaValue"
                    placeholder="验证码"
                />
                <n-tooltip trigger="hover">
                  <template #trigger>
                    <n-spin :show="state.captcha.loading" size="small" :delay="200" style="height: 40px">
                      <n-image
                          height="40"
                          @click="refreshCaptchaFunc"
                          class="captcha-img"
                          :src="'data:image/jpeg;base64,' + state.captcha.src"
                          preview-disabled
                      />
                    </n-spin>
                  </template>
                  点击刷新
                </n-tooltip>
              </n-form-item>
              <n-button
                  style="width: 100%"
                  type="primary"
                  @click="genLoginSmsCodeFunc"
                  :loading="state.smsLogin.genLoading"
                  :disabled="state.smsLogin.data.phone === '' || state.smsLogin.data.captchaValue === '' || loginSmsCountdown > 0"
              >
                {{ loginSmsCountdown > 0 ? `重新发送(${loginSmsCountdown}s)` : (state.smsLogin.data.key ? '重新发送' : '发送短信验证码') }}
              </n-button>
              <div v-if="state.smsLogin.data.key !== ''" style="margin-top: 16px">
                <n-form-item path="code" label="短信验证码">
                  <n-input v-model:value="state.smsLogin.data.code" placeholder="短信验证码">
                    <template #prefix><HomeIcon name="shield" :size="16" class="input-icon"/></template>
                  </n-input>
                </n-form-item>
              </div>
              <n-button :style="{width: '100%', marginTop: state.smsLogin.data.key !== '' ? '16px' : ''}" type="primary" @click="loginSmsFunc" :loading="state.smsLogin.loading">
                登录
              </n-button>
            </n-form>
            <div class="links-row">
              <div class="links-left">
                <n-button text size="small" @click="router.push({name: 'Home'})">返回首页</n-button>
                <n-button text size="small" tag="a" href="/docs/" target="_blank">帮助文档</n-button>
              </div>
            </div>
          </n-tab-pane>

          <n-tab-pane name="register" tab="注册" v-if="appStore().siteConfig.register === '1'">
            <n-form
                ref="registerRef"
                :model="state.register.data"
                :rules="registerRules"
                :show-label="false"
                size="large"
            >
              <n-form-item path="account" label="账号">
                <n-input
                    v-model:value="state.register.data.account"
                    placeholder="账号"
                >
                  <template #prefix><HomeIcon name="user" :size="16" class="input-icon"/></template>
                </n-input>
              </n-form-item>
              <n-form-item path="password" label="密码">
                <n-input
                    v-model:value="state.register.data.password"
                    type="password"
                    placeholder="密码"
                    show-password-on="click"
                >
                  <template #prefix><HomeIcon name="lock" :size="16" class="input-icon"/></template>
                </n-input>
              </n-form-item>
              <n-form-item v-if="emailVerify && smsVerify" label="验证方式">
                <n-radio-group v-model:value="registerChannel">
                  <n-radio-button value="email">邮箱验证</n-radio-button>
                  <n-radio-button value="sms">短信验证</n-radio-button>
                </n-radio-group>
              </n-form-item>
              <n-form-item v-if="activeChannel === 'email'" path="email" label="邮箱">
                <n-input
                    v-model:value="state.register.data.email"
                    placeholder="邮箱"
                >
                  <template #prefix><HomeIcon name="mail" :size="16" class="input-icon"/></template>
                </n-input>
              </n-form-item>
              <n-form-item v-if="activeChannel === 'sms'" path="phone" label="手机号">
                <n-input
                    v-model:value="state.register.data.phone"
                    placeholder="手机号"
                >
                  <template #prefix><HomeIcon name="phone" :size="16" class="input-icon"/></template>
                </n-input>
              </n-form-item>
              <n-form-item v-if="activeChannel === ''" path="email" label="邮箱（选填）">
                <n-input
                    v-model:value="state.register.data.email"
                    placeholder="选填，用于接收通知与找回密码"
                >
                  <template #prefix><HomeIcon name="mail" :size="16" class="input-icon"/></template>
                </n-input>
              </n-form-item>
              <n-form-item path="captchaValue" label="验证码">
                <n-input
                    v-model:value="state.register.data.captchaValue"
                    placeholder="验证码"
                />
                <n-tooltip trigger="hover">
                  <template #trigger>
                    <n-spin :show="state.captcha.loading" size="small" :delay="200" style="height: 40px">
                      <n-image
                          height="40"
                          @click="refreshCaptchaFunc"
                          class="captcha-img"
                          :src="'data:image/jpeg;base64,' + state.captcha.src"
                          preview-disabled
                      />
                    </n-spin>
                  </template>
                  点击刷新
                </n-tooltip>
              </n-form-item>
              <n-button
                  v-if="activeChannel === 'email'"
                  style="width: 100%"
                  type="primary"
                  @click="genRegisterEmailCodeFunc"
                  :loading="state.register.genLoading"
                  :disabled="state.register.data.email === '' || state.register.data.captchaValue === '' || emailCountdown > 0"
              >
                {{ emailCountdown > 0 ? `重新发送(${emailCountdown}s)` : (state.register.data.emailKey ? '重新发送' : '发送邮箱验证码') }}
              </n-button>
              <n-button
                  v-if="activeChannel === 'sms'"
                  style="width: 100%"
                  type="primary"
                  @click="genRegisterSmsCodeFunc"
                  :loading="state.register.genLoading"
                  :disabled="state.register.data.phone === '' || state.register.data.captchaValue === '' || registerSmsCountdown > 0"
              >
                {{ registerSmsCountdown > 0 ? `重新发送(${registerSmsCountdown}s)` : (state.register.data.phoneKey ? '重新发送' : '发送短信验证码') }}
              </n-button>
              <div v-if="activeChannel === 'email' && state.register.data.emailKey !== ''" style="margin-top: 16px">
                <n-form-item path="emailCode" label="邮箱验证码">
                  <n-input v-model:value="state.register.data.emailCode" placeholder="邮箱验证码">
                    <template #prefix><HomeIcon name="shield" :size="16" class="input-icon"/></template>
                  </n-input>
                </n-form-item>
              </div>
              <div v-if="activeChannel === 'sms' && state.register.data.phoneKey !== ''" style="margin-top: 16px">
                <n-form-item path="phoneCode" label="短信验证码">
                  <n-input v-model:value="state.register.data.phoneCode" placeholder="短信验证码">
                    <template #prefix><HomeIcon name="shield" :size="16" class="input-icon"/></template>
                  </n-input>
                </n-form-item>
              </div>
              <n-button :style="{width: '100%', marginTop: activeChannel !== '' ? '16px' : ''}" type="primary" @click="registerFunc" :loading="state.register.loading">
                注册
              </n-button>
            </n-form>
          </n-tab-pane>
        </n-tabs>
      </n-card>
    </div>
  </div>
</template>

<style lang="scss" scoped>
.login {
  --primary: v-bind('themeVars.primaryColor');
  --border: v-bind('themeVars.borderColor');
  --text-1: v-bind('themeVars.textColor1');
  --text-2: v-bind('themeVars.textColor2');
  --text-3: v-bind('themeVars.textColor3');
  position: relative;
  min-height: 100vh;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
  box-sizing: border-box;
  background-color: v-bind('themeVars.bodyColor');
  overflow: hidden;

  .glow {
    position: absolute;
    inset: 0;
    pointer-events: none;
    background:
        radial-gradient(600px 420px at 15% 18%, color-mix(in srgb, var(--primary) 12%, transparent), transparent 70%),
        radial-gradient(720px 520px at 88% 85%, color-mix(in srgb, var(--primary) 8%, transparent), transparent 70%);
  }

  .shell {
    position: relative;
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 64px;
    width: 100%;
    max-width: 980px;
    animation: auth-rise .45s ease both;
  }

  .brand-panel {
    flex: 1;
    max-width: 430px;
    color: var(--text-1);

    .brand {
      display: flex;
      align-items: center;
      gap: 10px;
      margin-bottom: 30px;
      cursor: pointer;
      user-select: none;

      .logo {
        width: 34px;
        height: 34px;
        border-radius: 8px;
      }

      .brand-name {
        font-size: 1.5em;
        font-weight: 700;
      }
    }

    .brand-slogan {
      font-size: clamp(1.6rem, 2.6vw, 2.2rem);
      line-height: 1.35;
      font-weight: 700;
      margin: 0 0 12px;
    }

    .brand-sub {
      color: var(--text-3);
      font-size: .95em;
      line-height: 1.7;
      margin: 0 0 30px;
    }

    .brand-points {
      list-style: none;
      margin: 0;
      padding: 0;
      display: flex;
      flex-direction: column;
      gap: 14px;

      li {
        display: flex;
        align-items: center;
        gap: 12px;
        color: var(--text-2);
        font-size: .95em;
      }

      .point-icon {
        width: 34px;
        height: 34px;
        border-radius: 8px;
        display: flex;
        align-items: center;
        justify-content: center;
        flex-shrink: 0;
        color: var(--primary);
        background: color-mix(in srgb, var(--primary) 12%, transparent);
        border: 1px solid color-mix(in srgb, var(--primary) 25%, transparent);
      }
    }
  }

  .auth-card {
    width: 400px;
    max-width: 100%;
    flex-shrink: 0;

    :deep(.n-card__content) {
      // empty 布局对后代 .n-card__content 强制 padding:0 !important，
      // 此处需同为 !important 且选择器特异性更高，方能保留卡片内边距
      padding: 28px !important;
    }

    .card-head {
      display: flex;
      align-items: center;
      gap: 10px;
      margin-bottom: 20px;
      user-select: none;
      cursor: pointer;

      .mini-logo {
        width: 28px;
        height: 28px;
        border-radius: 6px;
      }

      .card-title {
        font-size: 1.25em;
        font-weight: 600;
        color: var(--text-1);
      }
    }

    .input-icon {
      color: var(--text-3);
    }

    .captcha-img {
      border-radius: 6px;
      margin-left: 8px;
      cursor: pointer;
    }

    .links-row {
      display: flex;
      align-items: center;
      justify-content: space-between;
      flex-wrap: wrap;
      gap: 8px;
      margin-top: 16px;

      .links-left {
        display: flex;
        align-items: center;
        gap: 14px;
      }
    }
  }
}

@keyframes auth-rise {
  from {
    opacity: 0;
    transform: translateY(12px);
  }
  to {
    opacity: 1;
    transform: none;
  }
}

@media screen and (max-width: 959px) {
  .login {
    .brand-panel {
      display: none;
    }

    .shell {
      max-width: 440px;
    }

    .auth-card {
      width: 100%;
    }
  }
}

@media screen and (max-width: 500px) {
  .login {
    padding: 16px;

    .auth-card :deep(.n-card__content) {
      padding: 20px !important;
    }
  }
}

@media (prefers-reduced-motion: reduce) {
  .login .shell {
    animation: none;
  }
}
</style>
