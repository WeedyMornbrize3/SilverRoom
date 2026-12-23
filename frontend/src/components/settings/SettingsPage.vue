<!-- frontend/src/components/settings/SettingsPage.vue -->
<!-- 设置页容器：标题插槽、卡片列表与折叠占位块。
     关联：frontend/src/components/settings/SettingsSection.vue、frontend/src/components/settings/settingsCollapseSpacer.ts、frontend/src/stores/App.ts。 -->
<template>
  <!-- min-h-0 + overflow-y-auto：设置页内容会略高于可用高度。
       由于 MainLayout 的 router-view 是 overflow-hidden（为支撑待办页的 flex 高度链），
       这里必须自己滚，否则底部会被裁掉。上下边缘按滚动位置渐隐（v-scroll-fade）。 -->
  <div v-scroll-fade class="scroll-fade settings-page select-none min-h-0 overflow-y-auto scrollbar-theme">
    <h1 class="settings-title">
      <slot name="title">设置</slot>
    </h1>
    <!-- 大卡片之间留 16px 间隔（与 stats 卡片间隔同口径）。 -->
    <div class="settings-container settings-card-stack">
      <slot />
      <!-- 折叠占位块：高度随已折叠卡片内容高度同步变化，
           让设置页总高度在折叠动画期间保持不变，滚动位置不被浏览器夹紧、卡片不滑走。 -->
      <div
        class="settings-collapse-spacer"
        :style="{ height: `${spacerHeight}px` }"
        aria-hidden="true"
      />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, provide, reactive } from 'vue'
import {
  SETTINGS_COLLAPSE_SPACER_KEY,
  type SettingsCollapseSpacerState,
} from './settingsCollapseSpacer'

const spacerState = reactive<SettingsCollapseSpacerState>({})
provide(SETTINGS_COLLAPSE_SPACER_KEY, spacerState)

const spacerHeight = computed(() =>
  Object.values(spacerState).reduce((sum, height) => sum + (height > 0 ? height : 0), 0),
)
</script>

<style scoped>
.settings-page {
  /* 数据源卡片内容较长，展开/折叠会让页面高度越过视口，
     滚动条出现/消失时内容区宽度突然少/多 8px，卡片看起来就"错位"，
     切换折叠时还会横向抖一下。始终预留滚动条槽位，卡片宽度不再随列表长度变化。 */
  scrollbar-gutter: stable;
}

.settings-card-stack {
  gap: 16px;
}

/* 与 naive n-collapse-transition 同一条缓动与时长（300ms cubic-bezier(.4,0,.2,1)），
   这样占位块长/收与卡片内容收/长的速度一致，总高度全程不变。 */
.settings-collapse-spacer {
  flex-shrink: 0;
  pointer-events: none;
  transition: height 300ms cubic-bezier(0.4, 0, 0.2, 1);
}
</style>
