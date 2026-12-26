<!-- frontend/src/views/SettingPage.vue
     设置页：按扩展点注册表顺序渲染设置分组（外观 / 通用 / 网络 / 数据源 / 存储 / 日志）。 -->
<template>
  <SettingsPage>
    <component :is="section.component" v-for="section in sections" :key="section.id" />
  </SettingsPage>
</template>

<script setup lang="ts">
import SettingsPage from '../components/settings/SettingsPage.vue'
import { getSettingsSections } from '../extensions/registry'

const sections = getSettingsSections()
</script>
