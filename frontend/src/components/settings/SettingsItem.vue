<!-- frontend/src/components/settings/SettingsItem.vue -->
<!-- 设置项：左侧标签 + 说明，右侧控件插槽。 -->
<template>
  <div class="settings-item">
    <div class="item-info">
      <span class="item-label">{{ label }}</span>
      <span v-if="description" class="item-description">{{ description }}</span>
    </div>
    <div class="item-control">
      <slot />
    </div>
  </div>
</template>

<script setup lang="ts">
defineProps<{
  label: string
  description?: string
}>()
</script>

<style scoped>
/* 窄容器下设置项上下排布，控件占满宽度 */
@container settings-section (max-width: 600px) {
  .settings-item {
    flex-direction: column;
    align-items: flex-start;
    gap: 10px;
  }

  .item-control {
    width: 100%;
    margin-left: 0;
  }
}
</style>
