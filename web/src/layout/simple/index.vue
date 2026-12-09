<script setup>
import Header from "../components/Header.vue";
import SideMenu from "../components/SideMenu.vue";
import Menu from "../components/Menu.vue"
import {computed, ref} from "vue";
import router from "../../router/index.js";
import {localStore} from "../../store/local.js";
import {appStore} from "../../store/app.js";

// 是否为侧滑菜单
const layoutDirectionIsSideComputed = computed(() => {
  return appStore().width >= 500
})

// 品牌区：favicon 优先，加载失败/为空回退字母标
const logoError = ref(false)
const brandInitial = computed(() => (appStore().siteConfig.title || 'G').trim().charAt(0).toUpperCase())
const goHome = () => {
  router.push({name: 'Dashboard'})
}
</script>

<template>
  <!-- 桌面：侧栏通顶贯穿全高，顶栏仅覆盖右侧内容区 -->
  <n-layout v-if="layoutDirectionIsSideComputed" has-sider class="layout-container">
    <n-layout-sider
        bordered
        collapse-mode="width"
        :collapsed-width="64"
        :width="240"
        :collapsed="localStore().siderCollapsed"
    >
      <div class="sider-brand" :class="{collapsed: localStore().siderCollapsed}" @click="goHome">
        <img v-if="appStore().siteConfig.favicon && !logoError"
             class="brand-logo" :src="appStore().siteConfig.favicon" alt=""
             @error="logoError = true">
        <div v-else class="brand-mark">{{ brandInitial }}</div>
        <span v-if="!localStore().siderCollapsed" class="brand-name">{{ appStore().siteConfig.title }}</span>
      </div>
      <Menu/>
    </n-layout-sider>
    <n-layout class="layout-main">
      <n-layout-header>
        <Header/>
      </n-layout-header>
      <n-layout-content class="layout-body">
        <n-scrollbar style="max-height: calc(100vh - var(--header-height))">
          <slot></slot>
        </n-scrollbar>
      </n-layout-content>
    </n-layout>
  </n-layout>

  <!-- 移动端：顶栏 + 抽屉菜单 -->
  <n-layout v-else class="layout-container">
    <n-layout-header>
      <Header/>
    </n-layout-header>
    <SideMenu/>
    <n-layout-content class="layout-body">
      <n-scrollbar style="max-height: calc(100vh - var(--header-height))">
        <slot></slot>
      </n-scrollbar>
    </n-layout-content>
  </n-layout>
</template>

<style lang="scss" scoped>
.layout-container {
  height: 100vh;

  .layout-body {
    height: calc(100vh - var(--header-height));
  }
}

.sider-brand {
  display: flex;
  align-items: center;
  gap: 10px;
  height: var(--brand-height);
  padding: 0 16px;
  box-sizing: border-box;
  border-bottom: 1px solid var(--border-color);
  cursor: pointer;
  user-select: none;
  overflow: hidden;

  &.collapsed {
    justify-content: center;
    padding: 0;
  }

  .brand-logo {
    width: 30px;
    height: 30px;
    object-fit: contain;
    flex-shrink: 0;
  }

  .brand-mark {
    width: 30px;
    height: 30px;
    flex-shrink: 0;
    display: flex;
    align-items: center;
    justify-content: center;
    border-radius: var(--border-radius, 8px);
    background: var(--primary-color, #2299dd);
    color: #fff;
    font-weight: 700;
    font-size: 16px;
  }

  .brand-name {
    font-size: 16px;
    font-weight: 700;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
}
</style>
