<script setup>
const props = defineProps({
  online: {
    type: Boolean,
    default: false
  },
  onlineText: {
    type: String,
    default: '在线'
  },
  offlineText: {
    type: String,
    default: '离线'
  }
})
</script>

<template>
  <span class="status-badge" :class="props.online ? 'online' : 'offline'">
    <span class="dot"></span>
    {{ props.online ? props.onlineText : props.offlineText }}
  </span>
</template>

<style scoped lang="scss">
.status-badge {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 12px;
  font-weight: 500;
  white-space: nowrap;

  .dot {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    flex-shrink: 0;
  }

  &.online {
    color: var(--success-color, #18a058);

    .dot {
      background: var(--success-color, #18a058);
      box-shadow: 0 0 0 3px rgba(24, 160, 88, .15);
    }
  }

  &.offline {
    color: var(--error-color, #d03050);

    .dot {
      background: var(--error-color, #d03050);
    }
  }
}
</style>
