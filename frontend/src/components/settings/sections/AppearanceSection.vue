<!-- frontend/src/components/settings/sections/AppearanceSection.vue
     设置页「外观」分组：明暗模式、主题模式、四色主题。 -->
<template>
  <SettingsSection section-id="appearance" icon="i-lucide-palette" title="外观">
    <SettingsItem :label="modeDes" description="点击切换 深色/浅色 模式">
      <ThemeToggle />
    </SettingsItem>

    <SettingsItem label="主题模式" description="选择您偏好的主题模式">
      <ThemeModeSelector v-model="themeMode" />
    </SettingsItem>

    <SettingsItem label="主题配色" :description="themeStore.activePreset.description">
      <ThemePalettePicker />
    </SettingsItem>
  </SettingsSection>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useThemeStore } from '../../../stores/Theme'
import SettingsSection from '../SettingsSection.vue'
import SettingsItem from '../SettingsItem.vue'
import ThemeToggle from '../ThemeToggle.vue'
import ThemeModeSelector from '../ThemeModeSelector.vue'
import ThemePalettePicker from '../ThemePalettePicker.vue'

const themeStore = useThemeStore()
const themeMode = computed({
  get: () => themeStore.mode,
  set: (value: 'light' | 'dark' | 'system') => themeStore.setMode(value),
})
const modeDes = computed(() => (themeStore.isDark ? '深色模式' : '浅色模式'))
</script>
