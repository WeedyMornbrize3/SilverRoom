<!-- 主布局：标题栏、侧边栏槽位与内容区；内容区按侧栏目标宽度预先排布，折叠动画期间不重排。
     关联：frontend/src/components/layout/Sidebar.vue、frontend/src/components/layout/TitleBar.vue、frontend/src/stores/Sidebar.ts。 -->
<template>
  <div class="flex h-screen w-screen bg-primary pt-[30px]">
    <TitleBar />

    <!-- 侧栏与页面内容在同一条 flex 行里排布：侧栏槽位宽度由 Sidebar 自己过渡（折叠 72 / 展开 250），
         内容区自然跟在后面。右内边距（16px）与内容区 p-4 保持一致，侧栏与卡片之间留白统一。 -->
    <div class="flex-1 min-w-0 min-h-0 flex">
      <!-- 内容区按折叠/展开后的目标宽度预排布，动画期间不重排：
           · .content-viewport 是可见视口，宽度随侧栏槽位 300ms 过渡，overflow-hidden 裁掉折叠期间右侧多出的部分；
           · .content-sizer 是排布画布，宽度立刻取「窗口宽 − 目标侧栏宽」，页面里的 @container 断点/网格列数/分栏
             在点击瞬间就按目标宽度排好，动画期间宽度不变，条目位置与宽高不变化；
           · 侧栏本体在槽内绝对定位、宽度同样走 300ms 过渡，槽与侧栏同步增缩；
           · 所有页面共用这套机制，不按页面写特例。 -->
      <div class="sidebar-slot" :style="{ width: sidebarStore.sidebarWidth + 'px' }">
        <Sidebar />
      </div>

      <div class="content-viewport flex-1 min-w-0 min-h-0 overflow-hidden flex">
        <!-- 内容区自己开滚动（各页面内部还有一层）。p-6（24px）是「侧栏右边缘 → 内容卡片」的间距；
             带 meta.fullBleed 的页面（/works）去掉这层 p-6。 -->
        <div class="content-sizer" :style="{ width: contentTargetWidth + 'px' }">
          <router-view
            class="flex-1 min-w-0 min-h-0 flex flex-col overflow-hidden bg-primary"
            :class="route.meta.fullBleed ? 'p-0' : 'p-6'"
          />
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { useSidebarStore } from '../stores/Sidebar'
import Sidebar from '../components/layout/Sidebar.vue'
import TitleBar from '../components/layout/TitleBar.vue'

const sidebarStore = useSidebarStore()
const route = useRoute()

/**
 * 视口宽度（CSS px，含滚动条前），用于计算目标内容宽度。
 * 目标内容宽度 = 窗口宽 − 目标侧栏宽（sidebarStore.sidebarWidth 在点击瞬间即目标值），
 * 折叠/展开动画期间保持不变，页面 @container 布局只算一次。
 */
const viewportWidth = ref(typeof window !== 'undefined' ? window.innerWidth : 0)
const contentTargetWidth = computed(() => Math.max(0, viewportWidth.value - sidebarStore.sidebarWidth))

function onWindowResize() {
  viewportWidth.value = window.innerWidth
}

// 组件挂载时恢复侧边栏状态
onMounted(() => {
  onWindowResize()
  window.addEventListener('resize', onWindowResize)
  sidebarStore.restoreState()
})

onUnmounted(() => {
  window.removeEventListener('resize', onWindowResize)
})
</script>

<style scoped>
/* 占位槽宽度与侧栏同速过渡（槽与侧栏本体用同一条时长/缓动，避免错位）；
   内容区排布由 .content-sizer 按目标宽度先算好，不随过渡逐帧重排。 */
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

/* 可见视口：宽度由 flex 布局随侧栏槽位一起 300ms 过渡；折叠时内层画布更宽，
   overflow-hidden 把右侧先裁掉，动画结束视口刚好长到目标宽度。 */
.content-viewport {
  overflow: hidden;
}

/* 排布画布：宽度 = 目标内容宽度（内联 style），动画期间不变 → 页面内 @container 布局
   在点击瞬间就按折叠/展开后的宽度排好，条目位置与宽高在动画过程中不再变化。 */
.content-sizer {
  display: flex;
  flex-direction: column;
  flex: 0 0 auto;
  height: 100%;
  min-width: 0;
}
</style>
