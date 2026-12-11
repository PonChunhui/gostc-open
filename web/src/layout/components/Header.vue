<script setup>
import MenuCollapsed from "./MenuCollapsed.vue";
import MenuSearch from "./MenuSearch.vue";
import UserMenu from "./UserMenu.vue";
import {NButton, NIcon, useThemeVars} from "naive-ui"
import {appStore} from "../../store/app.js";
import {computed, onMounted, onUnmounted, ref} from "vue";
import router from "../../router/index.js";
import {localStore} from "../../store/local.js";
import {getLocale, setLocale} from "../../i18n/index.js";

const currentLocale = computed(() => getLocale())
const toggleLocale = () => {
  setLocale(getLocale() === 'zh' ? 'en' : 'zh')
}

// 顶栏表面：暗色保持品牌炭黑 #303133，亮色走主题卡面，全站（含公共页顶栏）同一配方
const themeVars = useThemeVars()
const headerBg = computed(() => localStore().darkTheme ? '#303133' : themeVars.value.cardColor)
const headerFg = computed(() => localStore().darkTheme ? '#F1F1F1' : themeVars.value.textColor1)
const headerBorder = computed(() => localStore().darkTheme ? 'none' : `1px solid ${themeVars.value.borderColor}`)

// 面包屑：当前路由链的 meta.title，纯展示
const breadcrumbs = computed(() =>
    router.currentRoute.value.matched.filter(r => r.meta?.title).map(r => r.meta.title))
const showBreadcrumb = computed(() => appStore().width > 768 && breadcrumbs.value.length > 0)

// 全局快捷导航
const searchOpen = ref(false)
const onGlobalKeydown = (e) => {
  if ((e.ctrlKey || e.metaKey) && (e.key === 'k' || e.key === 'K')) {
    e.preventDefault()
    searchOpen.value = !searchOpen.value
  }
}
onMounted(() => window.addEventListener('keydown', onGlobalKeydown))
onUnmounted(() => window.removeEventListener('keydown', onGlobalKeydown))
</script>

<template>
  <div class="header-container">
    <MenuCollapsed/>
    <n-breadcrumb v-if="showBreadcrumb" class="header-breadcrumb">
      <n-breadcrumb-item v-for="(title, i) in breadcrumbs" :key="i">{{ title }}</n-breadcrumb-item>
    </n-breadcrumb>
    <div v-if="appStore().width < 500" class="header-title-sm">{{ appStore().siteConfig.title }}</div>
    <div style="flex: 1"></div>

    <div class="header-actions">
      <!--  全局搜索  -->
      <n-button quaternary circle size="small" :focusable="false" :style="{color: headerFg}"
                @click="searchOpen = true">
        <template #icon>
          <n-icon :size="18">
            <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor"
                 stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <circle cx="11" cy="11" r="7"></circle>
              <path d="M21 21l-4.35-4.35"></path>
            </svg>
          </n-icon>
        </template>
      </n-button>
      <!--  语言切换  -->
      <n-button size="tiny" quaternary :style="{color: headerFg}" :focusable="false" @click="toggleLocale">
        {{ currentLocale === 'zh' ? 'EN' : '中文' }}
      </n-button>
      <!--  夜间模式  -->
      <n-button quaternary circle size="small" :focusable="false" :style="{color: headerFg}"
                @click="localStore().darkTheme = !localStore().darkTheme">
        <template #icon>
          <n-icon :size="18">
            <svg v-if="localStore().darkTheme" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24">
              <g fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <circle cx="12" cy="12" r="4"></circle>
                <path d="M3 12h1m8-9v1m8 8h1m-9 8v1M5.6 5.6l.7.7m12.1-.7l-.7.7m0 11.4l.7.7m-12.1-.7l-.7.7"></path>
              </g>
            </svg>
            <svg v-else xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24">
              <path
                  d="M9.5 4c4.41 0 8 3.59 8 8s-3.59 8-8 8c-.34 0-.68-.02-1.01-.07c1.91-2.16 3.01-4.98 3.01-7.93s-1.1-5.77-3.01-7.93C8.82 4.02 9.16 4 9.5 4m0-2c-1.82 0-3.53.5-5 1.35c2.99 1.73 5 4.95 5 8.65s-2.01 6.92-5 8.65c1.47.85 3.18 1.35 5 1.35c5.52 0 10-4.48 10-10S15.02 2 9.5 2z"
                  fill="currentColor"></path>
            </svg>
          </n-icon>
        </template>
      </n-button>
      <!--  用户菜单（含账户操作：修改密码/二步验证/退出登录）  -->
      <UserMenu v-if="localStore().auth.token"/>
    </div>

    <MenuSearch v-model:show="searchOpen"/>
  </div>
</template>

<style lang="scss" scoped>
.header-container {
  padding: 0 12px;
  background-color: v-bind(headerBg);
  color: v-bind(headerFg);
  border-bottom: v-bind(headerBorder);
  box-sizing: border-box;
  height: var(--header-height);
  display: flex;
  align-items: center;
  gap: 10px;
  transition: background-color .2s ease, color .2s ease;

  .header-breadcrumb {
    font-size: 13px;

    :deep(.n-breadcrumb-item:last-child .n-breadcrumb-item__link) {
      font-weight: 600;
    }
  }

  .header-title-sm {
    font-size: 15px;
    font-weight: 700;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .header-actions {
    display: flex;
    align-items: center;
    gap: 6px;
  }
}
</style>
