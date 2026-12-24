<!-- frontend/src/components/home/HomeLibraryHeroWidget.vue
     首页「最近游玩」组件：复用 LibraryHeroCarousel，不带右侧封面、高度撑满卡片。 -->
<template>
  <LibraryHeroCarousel :show-cover="false" fill class="h-full" />
</template>

<script setup lang="ts">
import LibraryHeroCarousel from '../library/LibraryHeroCarousel.vue'
</script>
