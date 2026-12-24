<!-- frontend/src/components/settings/sections/PluginsSection.vue
     设置页「插件」分组：本地插件列表、启停（信任确认）、权限撤销/恢复、重载与卸载。 -->
<template>
  <SettingsSection section-id="plugins" icon="i-lucide-puzzle" title="插件">
    <PluginSettingsPanel />
  </SettingsSection>
</template>

<script setup lang="ts">
import SettingsSection from '../SettingsSection.vue'
import PluginSettingsPanel from '../PluginSettingsPanel.vue'
</script>
