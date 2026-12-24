<!-- frontend/src/components/settings/sections/NetworkSection.vue
     设置页「网络」分组：代理模式与手动代理。 -->
<template>
  <SettingsSection section-id="network" icon="i-lucide-globe" title="网络">
    <ProxySettings />
  </SettingsSection>
</template>

<script setup lang="ts">
import SettingsSection from '../SettingsSection.vue'
import ProxySettings from '../ProxySettings.vue'
</script>
