<!-- frontend/src/components/settings/sections/LayoutSection.vue
     设置页「界面与导航」分组：侧栏导航、首页组件、作品 tab、设置分组的顺序与显隐。 -->
<template>
  <SettingsSection section-id="layout" icon="i-lucide-layout-dashboard" title="界面与导航">
    <LayoutSettingsPanel />
  </SettingsSection>
</template>

<script setup lang="ts">
import SettingsSection from '../SettingsSection.vue'
import LayoutSettingsPanel from '../LayoutSettingsPanel.vue'
</script>
