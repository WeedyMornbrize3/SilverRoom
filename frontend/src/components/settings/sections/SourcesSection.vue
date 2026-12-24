<!-- frontend/src/components/settings/sections/SourcesSection.vue
     设置页「数据源」分组：启停 / 自动补源 / 拖拽调整补源顺序。 -->
<template>
  <SettingsSection section-id="sources" icon="i-lucide-database" title="数据源">
    <SourceSettingsPanel />
  </SettingsSection>
</template>

<script setup lang="ts">
import SettingsSection from '../SettingsSection.vue'
import SourceSettingsPanel from '../SourceSettingsPanel.vue'
</script>
