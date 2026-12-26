<!-- frontend/src/views/HomePage.vue
     首页：固定两列布局——左上最近游玩 hero（不带封面）、左下应用启动时长热力图、右侧 TODO。 -->
<template>
  <div class="home-page select-none">
    <div class="home-grid">
      <LibraryHeroCarousel :show-cover="false" fill class="home-hero" />
      <HomeHeatmap class="home-heatmap-slot" />
      <TodoList class="home-todo" />
    </div>
  </div>
</template>

<script setup lang="ts">
import LibraryHeroCarousel from '../components/library/LibraryHeroCarousel.vue'
import HomeHeatmap from '../components/home/HomeHeatmap.vue'
import TodoList from '../components/todo/TodoList.vue'
</script>

<style scoped>
.home-page {
  height: 100%;
  min-height: 0;
  container-type: inline-size;
  container-name: home-page;
}

.home-grid {
  display: grid;
  grid-template-columns: minmax(0, 3fr) minmax(0, 2fr);
  grid-template-rows: minmax(0, 1fr) minmax(0, 1fr);
  grid-template-areas:
    "hero todo"
    "heatmap todo";
  gap: 14px;
  height: 100%;
  min-height: 0;
  min-width: 0;
}

.home-hero {
  grid-area: hero;
  min-width: 0;
  min-height: 0;
}

.home-heatmap-slot {
  grid-area: heatmap;
  min-width: 0;
  min-height: 0;
}

.home-todo {
  grid-area: todo;
  min-width: 0;
  min-height: 0;
}

@container home-page (max-width: 720px) {
  .home-grid {
    grid-template-columns: minmax(0, 1fr);
    grid-template-rows: minmax(0, 0.9fr) minmax(0, 0.8fr) minmax(0, 1.4fr);
    grid-template-areas:
      "hero"
      "heatmap"
      "todo";
  }

  .home-hero :deep(.lib-hero-title) {
    font-size: 24px;
  }
}
</style>
