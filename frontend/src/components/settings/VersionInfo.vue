<!-- frontend/src/components/settings/VersionInfo.vue -->
<!-- 版本号标签（version 缺省为 beta）。 -->
<template>
  <n-tag size="small" :bordered="true">{{ version }}</n-tag>
</template>

<script setup lang="ts">
import { NTag } from 'naive-ui'

withDefaults(defineProps<{
  version?: string
}>(), {
  version: 'beta'
})
</script>
