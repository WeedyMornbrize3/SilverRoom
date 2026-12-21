<template>
  <!-- min-h-0 + overflow-y-auto：设置页内容会略高于可用高度。
       由于 MainLayout 的 router-view 是 overflow-hidden（为支撑 TODO 页的 flex 高度链），
       这里必须自己滚，否则底部会被裁掉。上下边缘按滚动位置渐隐（v-scroll-fade）。 -->
  <div v-scroll-fade class="scroll-fade settings-page select-none min-h-0 overflow-y-auto scrollbar-theme">
    <h1 class="settings-title">
      <slot name="title">设置</slot>
    </h1>
    <!-- 2026-12-20 用户：「设置大卡片之间添加间隔」——不再用 card-stack 的共享边框贴合法，
         大卡片之间留 16px 间隔（与 stats 卡片间隔同口径）。 -->
    <div class="settings-container settings-card-stack">
      <slot />
    </div>
  </div>
</template>

<style scoped>
.settings-page {
  /* #72（2026-12-21）：数据源卡片内容较长，展开/折叠会让页面高度越过视口，
     滚动条出现/消失时内容区宽度突然少/多 8px，卡片看起来就"错位"，
     切换折叠时还会横向抖一下。始终预留滚动条槽位，卡片宽度不再随列表长度变化。 */
  scrollbar-gutter: stable;
}

.settings-card-stack {
  gap: 16px;
}
</style>
