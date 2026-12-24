<!-- frontend/src/components/settings/sections/StorageSection.vue
     设置页「存储」分组：缓存清理。 -->
<template>
  <SettingsSection section-id="storage" icon="i-lucide-hard-drive" title="存储">
    <SettingsItem
      label="清理缓存"
      description="搜索结果的缩略图缓存在 cache/，随时可删；退出应用时也会自动清空（covers/ 里的入库封面不受影响）"
    >
      <CacheCleanup />
    </SettingsItem>
  </SettingsSection>
</template>

<script setup lang="ts">
import SettingsSection from '../SettingsSection.vue'
import SettingsItem from '../SettingsItem.vue'
import CacheCleanup from '../CacheCleanup.vue'
</script>
