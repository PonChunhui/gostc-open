<script setup>
import {onBeforeMount, ref} from "vue";
import {useThemeVars} from "naive-ui";
import {apiAuthCaptcha, apiAuthGenResetPwdEmailCode, apiAuthResetPwd} from "../../api/auth/index.js";
import {appStore} from "../../store/app.js";
import {requiredRule} from "../../utils/formDataRule.js";
import router from "../../router/index.js";
import HomeIcon from "../../components/HomeIcon.vue";

const themeVars = useThemeVars()

const state = ref({
  captcha: {
    src: '',
    loading: false,
    security: true,
  },
  resetPwd: {
    loading: false,
    genLoading: false,
    data: {
      account: '',
      captchaKey: '',
      captchaValue: '',
      key: '',
      code: ''
    },
    dataRules: {
      account: requiredRule('请输入账号'),
      captchaValue: requiredRule('请输入图形验证码'),
      code: requiredRule('请输入邮件验证码'),
    }
  }
})

const refreshCaptchaFunc = async () => {
  try {
    state.value.captcha.loading = true
    let res = await apiAuthCaptcha()
    state.value.resetPwd.data.captchaKey = res.data.key
    state.value.captcha.src = res.data?.bs64
    state.value.captcha.security = res.data?.security
  } finally {
    state.value.captcha.loading = false
  }
}

const resetPwdRef = ref()
const genResetPwdEmailCodeFunc = () => {
  resetPwdRef.value.validate(async (errors) => {
    if (!errors) {
      try {
        state.value.resetPwd.genLoading = true
        let res = await apiAuthGenResetPwdEmailCode(state.value.resetPwd.data)
        state.value.resetPwd.data.key = res.data
      } catch (err) {
        await refreshCaptchaFunc()
      } finally {
        state.value.resetPwd.genLoading = false
      }
    }
  });
}

const resetPwdFunc = () => {
  resetPwdRef.value.validate(async (errors) => {
    if (!errors) {
      try {
        state.value.resetPwd.loading = true
        await apiAuthResetPwd(state.value.resetPwd.data)
        $message.create('重置成功，新密码已发送至您的邮箱，请使用新密码登录', {
          type: "success",
          closable: true,
          duration: 1500,
        })
      } catch (err) {

      } finally {
        state.value.resetPwd.loading = false
      }
    }
  });
}

onBeforeMount(() => {
  refreshCaptchaFunc()
})

</script>

<template>
  <div class="resetPwd">
    <div class="glow" aria-hidden="true"></div>
    <n-card class="auth-card">
      <div class="card-head" @click="router.push({name: 'Home'})">
        <img v-if="appStore().siteConfig.favicon" :src="appStore().siteConfig.favicon" class="mini-logo" alt="">
        <span class="card-title">{{ appStore().siteConfig.title }}</span>
      </div>
      <n-tabs type="segment" animated>
        <n-tab-pane tab="重置密码" name="resetPwd">
          <n-form
              ref="resetPwdRef"
              :model="state.resetPwd.data"
              :rules="state.resetPwd.dataRules"
              :show-label="false"
              size="large"
          >
            <n-form-item path="account" label="账号">
              <n-input
                  v-model:value="state.resetPwd.data.account"
                  placeholder="账号"
              >
                <template #prefix><HomeIcon name="user" :size="16" class="input-icon"/></template>
              </n-input>
            </n-form-item>
            <n-form-item path="captchaValue" label="验证码">
              <n-input
                  v-model:value="state.resetPwd.data.captchaValue"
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
            <n-button style="width: 100%" type="primary" @click="genResetPwdEmailCodeFunc"
                      :loading="state.resetPwd.genLoading"
                      :disabled="state.resetPwd.data.captchaValue===''">
              {{ state.resetPwd.data.key ? '重新发送' : '发送邮箱验证码' }}
            </n-button>

            <div v-if="state.resetPwd.data.key!==''" style="margin-top: 16px">
              <n-form-item path="code" label="邮箱验证码">
                <n-input v-model:value="state.resetPwd.data.code" placeholder="邮箱验证码">
                  <template #prefix><HomeIcon name="shield" :size="16" class="input-icon"/></template>
                </n-input>
              </n-form-item>
              <n-button style="width: 100%" type="primary" @click="resetPwdFunc" :loading="state.resetPwd.loading">
                重置密码
              </n-button>
            </div>
          </n-form>
        </n-tab-pane>
      </n-tabs>
      <div class="links-row">
        <n-button text size="small" @click="router.push({name: 'Home'})">返回首页</n-button>
        <n-button text type="primary" size="small" @click="router.push({name:'Login'})">前往登录</n-button>
      </div>
      <n-alert type="info" class="tip-alert">未绑定邮箱，无法重置密码</n-alert>
    </n-card>
  </div>
</template>

<style lang="scss" scoped>
.resetPwd {
  --primary: v-bind('themeVars.primaryColor');
  --border: v-bind('themeVars.borderColor');
  --text-1: v-bind('themeVars.textColor1');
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

  .auth-card {
    position: relative;
    width: 400px;
    max-width: 100%;
    animation: auth-rise .45s ease both;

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
    }

    .tip-alert {
      margin-top: 16px;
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

@media screen and (max-width: 500px) {
  .resetPwd {
    padding: 16px;

    .auth-card :deep(.n-card__content) {
      padding: 20px !important;
    }
  }
}

@media (prefers-reduced-motion: reduce) {
  .resetPwd .auth-card {
    animation: none;
  }
}
</style>
