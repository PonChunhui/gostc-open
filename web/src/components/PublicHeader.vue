<script setup>
import {computed} from "vue";
import {useRouter} from "vue-router";
import {useThemeVars} from "naive-ui";
import {appStore} from "../store/app.js";
import {localStore} from "../store/local.js";

const router = useRouter()
const themeVars = useThemeVars()
const logged = computed(() => !!localStore().auth.token)

// 与后台顶栏同一配方：暗色品牌炭黑 #303133，亮色主题卡面 + 底边框，60px 高
const headerBg = computed(() => localStore().darkTheme ? '#303133' : themeVars.value.cardColor)
const headerFg = computed(() => localStore().darkTheme ? '#F1F1F1' : themeVars.value.textColor1)
const headerBorder = computed(() => localStore().darkTheme ? 'transparent' : themeVars.value.borderColor)
</script>

<template>
  <header class="public-header">
    <div class="inner">
      <div class="brand" @click="router.push({name: 'Home'})">
        <img v-if="appStore().siteConfig.favicon" :src="appStore().siteConfig.favicon" class="logo" alt="">
        <span class="title">{{ appStore().siteConfig.title }}</span>
      </div>
      <nav class="nav">
        <a class="link" href="/docs/" target="_blank" rel="noopener">帮助文档</a>
        <router-link class="link" :to="{name: 'Download'}">客户端下载</router-link>
        <n-button v-if="!logged" size="small" type="primary" @click="router.push({name: 'Login'})">登录</n-button>
        <n-button v-else size="small" type="primary" @click="router.push({name: 'Dashboard'})">进入控制台</n-button>
      </nav>
    </div>
  </header>
</template>

<style lang="scss" scoped>
.public-header {
  --primary: v-bind('themeVars.primaryColor');
  position: sticky;
  top: 0;
  z-index: 10;
  border-bottom: 1px solid v-bind(headerBorder);
  background: v-bind(headerBg);
  color: v-bind(headerFg);
  transition: background-color .2s ease, color .2s ease;

  .inner {
    max-width: 1100px;
    margin: 0 auto;
    height: 60px;
    padding: 0 20px;
    box-sizing: border-box;
    display: flex;
    align-items: center;
    justify-content: space-between;
  }

  .brand {
    display: flex;
    align-items: center;
    gap: 8px;
    cursor: pointer;
    user-select: none;

    .logo {
      width: 26px;
      height: 26px;
      border-radius: 6px;
    }

    .title {
      font-size: 1.15em;
      font-weight: 600;
      color: inherit;
    }
  }

  .nav {
    display: flex;
    align-items: center;
    gap: 18px;

    .link {
      position: relative;
      color: v-bind('themeVars.textColor2');
      text-decoration: none;
      font-size: .95em;
      padding-bottom: 2px;
      transition: color .2s ease;

      &::after {
        content: '';
        position: absolute;
        left: 0;
        bottom: -2px;
        width: 100%;
        height: 2px;
        border-radius: 1px;
        background: var(--primary);
        transform: scaleX(0);
        transform-origin: left;
        transition: transform .2s ease;
      }

      &:hover {
        color: var(--primary);

        &::after {
          transform: scaleX(1);
        }
      }
    }
  }

  @media (max-width: 600px) {
    .inner {
      padding: 0 12px;
    }

    .nav {
      gap: 10px;

      .link {
        font-size: .85em;
      }
    }
  }
}
</style>