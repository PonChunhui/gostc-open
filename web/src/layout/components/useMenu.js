import {computed, h, nextTick, ref, watch} from "vue";
import router, {allRouters} from "../../router/index.js";
import MenuIconSvg from "./MenuIconSvg.vue";
import {localStore} from "../../store/local.js";
import {appStore} from "../../store/app.js";
import {routerToMenu} from "../../utils/routerToMenu.js";
import {normalRouters} from "../../router/routers/normal.js";

// 菜单构建/选择逻辑统一复用：桌面 Menu、移动抽屉 SideMenu、全局搜索 MenuSearch 共用
export function useMenu() {
  const menuTreeDataComputed = computed(() => {
    const funcMap = new Map()
    funcMap.set("funcWeb", appStore().siteConfig.funcWeb)
    funcMap.set("funcForward", appStore().siteConfig.funcForward)
    funcMap.set("funcTunnel", appStore().siteConfig.funcTunnel)
    funcMap.set("funcP2P", appStore().siteConfig.funcP2P)
    funcMap.set("funcProxy", appStore().siteConfig.funcProxy)
    funcMap.set("funcTun", appStore().siteConfig.funcTun)
    funcMap.set("funcNode", appStore().siteConfig.funcNode)
    funcMap.set("funcCfg", appStore().siteConfig.funcCfg)
    if (appStore().userInfo.admin === 1) {
      return routerToMenu(allRouters, funcMap)
    }
    return routerToMenu(normalRouters, funcMap)
  })

  const renderMenuIcon = (option) => {
    return h(MenuIconSvg, {svg: option.iconSvg}, null)
  }

  const menuSelectChange = (key, item) => {
    if (item?.link) {
      window.open(item.link, '_blank')
      return
    }
    if (router.currentRoute.value.name === key) {
      return
    }
    localStore().menuKey = key
    router.push({name: key})
  }

  const menu = ref()
  watch(router.currentRoute, () => {
    nextTick(() => {
      menu.value?.showOption()
    })
  })

  return {menu, menuTreeDataComputed, renderMenuIcon, menuSelectChange}
}

// 拍平菜单树供快捷导航搜索：组标题作为前缀上下文
export function flattenMenu(options, groupLabel = '') {
  const result = []
  for (const item of options || []) {
    if (item.children?.length) {
      result.push(...flattenMenu(item.children, item.label))
    } else if (item.show !== false) {
      result.push({label: item.label, groupLabel, key: item.key, link: item.link})
    }
  }
  return result
}
