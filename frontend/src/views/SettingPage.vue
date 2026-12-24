<!-- frontend/src/views/SettingPage.vue
     设置页：按扩展点注册表 + 布局偏好渲染设置分组（外观 / 通用 / 界面与导航 / 网络 / 数据源 / 存储 / 日志）。 -->
<template>
  <SettingsPage>
    <template v-for="section in visibleSections" :key="section.id">
      <!-- 插件贡献的设置分组：宿主统一套一层卡片壳（标题 / 图标 / 折叠） -->
      <SettingsSection
        v-if="section.id.includes(':')"
        :section-id="section.id"
        :icon="section.icon"
        :title="section.title"
      >
        <component :is="section.component" />
      </SettingsSection>
      <!-- 内置分组：组件自带 SettingsSection 壳 -->
      <component :is="section.component" v-else />
    </template>
  </SettingsPage>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import SettingsPage from '../components/settings/SettingsPage.vue'
import SettingsSection from '../components/settings/SettingsSection.vue'
import { getSettingsSections } from '../extensions/registry'
import type { SettingsSectionManifest } from '../extensions/types'
import { useLayoutStore } from '../stores/layoutStore'

const layoutStore = useLayoutStore()

const visibleSections = computed<SettingsSectionManifest[]>(() =>
  layoutStore.settingsOrder
    .map((id) => getSettingsSections().find((section) => section.id === id))
    .filter(
      (section): section is SettingsSectionManifest =>
        Boolean(section) && !layoutStore.isHidden('settings', section!.id),
    ),
)
</script>
