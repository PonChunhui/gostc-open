<script setup>
import {localStore} from "../../store/local.js";

const props = defineProps({
  showBorder: {
    type: Boolean,
    default: true,
  },
  space: {
    type: Boolean,
    default: false,
  },
  vertical:{
    type:Boolean,
    default:false
  }
})

</script>


<template>
  <n-el class="content-container" tag="div" :style="{
      borderColor:'var(--border-color)',
      borderRadius:'var(--border-radius)',
      borderWidth:props.showBorder?'1px':'0',
      borderStyle:'solid',
      background:'var(--card-color)',
      boxShadow:localStore().darkTheme?'none':'0 1px 2px rgba(0,0,0,.04), 0 2px 4px rgba(0,0,0,.02)',
    }">
    <n-space v-if="props.space" align="center" :vertical="props.vertical">
      <slot></slot>
    </n-space>
    <slot v-else></slot>
  </n-el>
</template>

<style lang="scss" scoped>
.content-container {
  margin: 20px;
  width: calc(100% - 40px);
  padding: 0 !important;
}
</style>