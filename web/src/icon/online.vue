<script setup>
const props = defineProps({
  size: {
    default: 12,
    type: Number,
  },
  online: {
    default: false,
    type: Boolean,
  }
})

</script>

<template>
  <span :style="{
    display: 'inline-block',
    width: props.size + 'px',
    height: props.size + 'px',
    backgroundColor: props.online ? 'var(--success-color, #18a058)' : 'var(--error-color, #d03050)',
    borderRadius: '50%'
  }"></span>
</template>

<style scoped lang="scss">

</style>
