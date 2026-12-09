<script setup>
import {ref} from "vue";
import {useMenu} from "./useMenu.js";
import {localStore} from "../../store/local.js";
import {appStore} from "../../store/app.js";

const {menu, menuTreeDataComputed, renderMenuIcon, menuSelectChange} = useMenu()

const onMaskClick = () => {
  localStore().isCollapsed = true
}
const sideContainer = ref()
</script>

<template>
  <div ref="sideContainer">
    <n-drawer :show="!localStore().isCollapsed"
              width="80%"
              placement="left"
              :trap-focus="false"
              :block-scroll="false"
              :on-mask-click="onMaskClick"
              :to="sideContainer"
    >
      <n-drawer-content :title="appStore().siteConfig.title">
        <n-scrollbar style="height: calc(100vh - var(--header-height))">
          <n-menu
              accordion
              ref="menu"
              :indent="18"
              :options="menuTreeDataComputed"
              :render-icon="renderMenuIcon"
              :on-update:value="menuSelectChange"
              :value="localStore().menuKey"
          />
        </n-scrollbar>
      </n-drawer-content>
    </n-drawer>
  </div>
</template>

<style scoped lang="scss">
:deep(.n-drawer .n-drawer-content .n-drawer-body-content-wrapper) {
  box-sizing: border-box;
  padding: 0 !important;
}

:deep(.n-drawer-header) {
  height: var(--header-height) !important;
  box-sizing: border-box !important;
}

// 与桌面侧栏一致的胶囊选中态
:deep(.n-menu-item-content) {
  margin: 2px 8px;
  border-radius: var(--border-radius, 8px);

  &::before {
    border-radius: var(--border-radius, 8px);
    left: 0;
    right: 0;
  }
}

:deep(.n-menu-item-content--selected) {
  &::before {
    background-color: rgba(34, 153, 221, .12) !important;
  }

  .n-menu-item-content-header, .n-menu-item-content__icon {
    color: var(--primary-color, #2299dd) !important;
    font-weight: 600;
  }
}
</style>
