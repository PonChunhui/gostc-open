<script setup>
import {useMenu} from "./useMenu.js";
import {localStore} from "../../store/local.js";

const {menu, menuTreeDataComputed, renderMenuIcon, menuSelectChange} = useMenu()
</script>

<template>
  <n-scrollbar style="height: calc(100vh - var(--brand-height))">
    <n-menu
        accordion
        ref="menu"
        :collapsed="localStore().siderCollapsed"
        :collapsed-width="64"
        :collapsed-icon-size="22"
        :indent="18"
        :options="menuTreeDataComputed"
        :render-icon="renderMenuIcon"
        :on-update:value="menuSelectChange"
        :value="localStore().menuKey"
    />
  </n-scrollbar>
</template>

<style scoped lang="scss">
// 胶囊菜单：圆角选中态 + 主色半透明底，hover 浅底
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

// 组子菜单标题弱化为次要色小字
:deep(.n-submenu-children .n-menu-item-content-header) {
  font-size: 13px;
}
</style>
