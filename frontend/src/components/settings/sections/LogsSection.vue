<!-- frontend/src/components/settings/sections/LogsSection.vue
     设置页「日志」分组：启用 / 级别 / 保留策略 / 目录与清空。 -->
<template>
  <SettingsSection section-id="logs" icon="i-lucide-scroll-text" title="日志">
    <LogSettings />
  </SettingsSection>
</template>

<script setup lang="ts">
import SettingsSection from '../SettingsSection.vue'
import LogSettings from '../LogSettings.vue'
</script>
