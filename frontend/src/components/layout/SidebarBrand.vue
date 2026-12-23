<!-- frontend/src/components/layout/SidebarBrand.vue
     侧边栏品牌区：展开态显示 logo + 名称，尺寸对齐 router 内容区卡片 header（50 行高 / 20 图标 / 12 内边距）。
     logo 来自 frontend/src/config/brand.ts（LOGO_SRC 优先，否则 LOGO_ICON）；折叠由 frontend/src/components/layout/Sidebar.vue 的 n-collapse-transition 控制。 -->
<template>
  <div class="sidebar-brand">
    <span class="sidebar-brand-mark" :style="markStyle">
      <img
        v-if="LOGO_SRC"
        :src="LOGO_SRC"
        :alt="APP_NAME"
        class="w-full h-full object-contain"
        draggable="false"
      />
      <span v-else :class="LOGO_ICON" class="icon-md" aria-hidden="true" />
    </span>
    <span class="sidebar-brand-name">{{ APP_NAME }}</span>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { APP_NAME, LOGO_ICON, LOGO_SIZE, LOGO_SRC } from '../../config/brand'

/** logo 盒子尺寸由 frontend/src/config/brand.ts 的 LOGO_SIZE 决定（换图/换尺寸不用改样式） */
const markStyle = computed(() => ({
  width: `${LOGO_SIZE}px`,
  height: `${LOGO_SIZE}px`,
  fontSize: `${LOGO_SIZE}px`,
}))
</script>

<style scoped>
/* 尺寸全部对齐 router 内容区的卡片 header（见文件顶部注释）：
   50 行高 / 20 图标 / 15 文字 / 10 间距 / 12 内边距。 */
.sidebar-brand {
  display: flex;
  align-items: center;
  gap: 10px;
  flex: 1;
  /* min-width: 0 保证名称能用省略号收窄，不把侧栏撑宽 */
  min-width: 0;
  height: 50px;
  padding: 0 12px;
  color: var(--color-brand-text);
}

.sidebar-brand-mark {
  display: inline-flex;
  flex-shrink: 0;
  align-items: center;
  justify-content: center;
  line-height: 1;
}

/* 名称：字号/字重/颜色与 n-card 标题同一套（18px / 600 / text-primary） */
.sidebar-brand-name {
  overflow: hidden;
  font-size: 18px;
  font-weight: 600;
  line-height: 1.4;
  letter-spacing: 0;
  white-space: nowrap;
  text-overflow: ellipsis;
  color: var(--color-text-primary);
}
</style>
