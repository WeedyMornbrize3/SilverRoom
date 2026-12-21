<template>
  <div class="flex h-screen w-screen bg-primary pt-[30px]">
    <TitleBar />

    <!-- 侧栏与页面内容在**同一条 flex 行**里排布（用户 2026-11-28：「与其他 router ui 一起排布」）。
         2026-11-28 之前 aside 是 `fixed` 覆盖层，靠给 router-view 加 padding-left 让位；
         现在改成普通 flex 子项：宽度由 Sidebar 自己过渡（折叠 72 / 展开 250），
         内容区自然跟在后面，不再需要"让位补偿"这种两处耦合的写法。
         右内边距（16px）与 MainLayout 内容的 p-4 同一口径，侧栏与卡片之间是一条统一的留白。 -->
    <div class="flex-1 min-w-0 min-h-0 flex">
      <!-- 2026-12-21 用户 #77：改回**动态调整**（不提前计算槽宽）。
           · 外层占位槽的宽度跟侧栏一起走 300ms 过渡，内容区随侧栏逐帧重排；
           · 侧栏本体在槽内绝对定位、宽度也走同一条 300ms 过渡，
             槽与侧栏同步增缩，不再出现"槽先变、侧栏后追"的错位；
           · 原来担心的卡顿（ECharts 每帧 resize）在 StatsChart 里改成防抖：
             过渡期间连续尺寸事件被合并，动画结束后只 resize 一次。 -->
      <div class="sidebar-slot" :style="{ width: sidebarStore.sidebarWidth + 'px' }">
        <Sidebar />
      </div>

      <!-- 内容区自己开滚动（各页面内部还有一层）。留白沿用原来的 p-6(24px)：
           侧栏不再是覆盖层，所以这 24px 就是「侧栏右边缘 → 内容卡片」的真实间距，
           与改动前完全一致（以前是 padding-left=侧栏宽 + p-6）。

           2026-12-02：带 meta.fullBleed 的页面（/works）**去掉这层 p-6** ——
           用户要求「work界面全屏显示 不在外套容器」，页面自己贴到侧栏与窗口边缘。
           其余页面仍是 p-6，全站间距口径不变。 -->
      <router-view
        class="flex-1 min-w-0 min-h-0 flex flex-col overflow-hidden bg-primary"
        :class="route.meta.fullBleed ? 'p-0' : 'p-6'"
      />
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted } from 'vue'
import { useRoute } from 'vue-router'
import { useSidebarStore } from '../stores/Sidebar'
import Sidebar from '../components/layout/Sidebar.vue'
import TitleBar from '../components/layout/TitleBar.vue'

const sidebarStore = useSidebarStore()
const route = useRoute()

// 组件挂载时恢复侧边栏状态
onMounted(() => {
  sidebarStore.restoreState()
})
</script>

<style scoped>
/* 占位槽宽度与侧栏同速过渡（2026-12-21 #77：恢复动态调整）；
   侧栏本体在槽内绝对定位，两者用同一条时长/缓动，避免边框/内容追不上。 */
.sidebar-slot {
  position: relative;
  flex-shrink: 0;
  height: 100%;
  transition: width 300ms cubic-bezier(0.4, 0, 0.2, 1);
  will-change: width;
}

.sidebar-slot :deep(.sidebar) {
  position: absolute;
  top: 0;
  left: 0;
  height: 100%;
}
</style>
