<script setup>
import {onBeforeMount, ref} from "vue";
import {useRoute} from "vue-router";
import {useThemeVars} from "naive-ui";
import {apiAuthCaptcha, apiAuthLogin, apiAuthLoginOtp, apiAuthRegister} from "../../api/auth/index.js";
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
    data: {
      account: '',
      password: '',
      captchaKey: '',
      captchaValue: '',
    },
    dataRules: {
      account: requiredRule('请输入账号'),
      password: requiredRule('请输入密码'),
      captchaValue: requiredRule('请输入验证码'),
    }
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

const refreshCaptchaFunc = async () => {
  try {
    state.value.captcha.loading = true
    let res = await apiAuthCaptcha()
    state.value.login.data.captchaKey = res.data.key
    state.value.register.data.captchaKey = res.data.key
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
const registerFunc = () => {
  registerRef.value.validate(async (valid) => {
    if (!valid) {
      try {
        state.value.register.loading = true
        await apiAuthRegister(state.value.register.data)
        $message.create('注册成功', {
          type: "success",
          showIcon: false,
          duration: 3000
        })
        state.value.login.data.account = state.value.register.data.account
        state.value.login.data.password = state.value.register.data.password
        state.value.tabsValue = 'login'
        state.value.register.data.account = ''
        state.value.register.data.password = ''
        await refreshCaptchaFunc()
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

          <n-tab-pane name="register" tab="注册" v-if="appStore().siteConfig.register === '1'">
            <n-form
                ref="registerRef"
                :model="state.register.data"
                :rules="state.register.dataRules"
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
              <n-button style="width: 100%" type="primary" @click="registerFunc" :loading="state.register.loading">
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
      padding: 28px;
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
      padding: 20px;
    }
  }
}

@media (prefers-reduced-motion: reduce) {
  .login .shell {
    animation: none;
  }
}
</style>
