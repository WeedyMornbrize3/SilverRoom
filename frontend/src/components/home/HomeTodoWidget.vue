<!-- frontend/src/components/home/HomeTodoWidget.vue
     首页「TODO」组件：复用完整 TodoList，隐藏其自带页头（标题由卡片头提供）。 -->
<template>
  <TodoList hide-header class="h-full" />
</template>

<script setup lang="ts">
import TodoList from '../todo/TodoList.vue'
</script>
