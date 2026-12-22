<template>
  <div class="flex h-screen w-screen bg-primary pt-[30px]">
    <TitleBar />

    <!-- 侧栏与页面内容在**同一条 flex 行**里排布（用户 2026-11-28：「与其他 router ui 一起排布」）。
         2026-11-28 之前 aside 是 `fixed` 覆盖层，靠给 router-view 加 padding-left 让位；
         现在改成普通 flex 子项：宽度由 Sidebar 自己过渡（折叠 72 / 展开 250），
         内容区自然跟在后面，不再需要"让位补偿"这种两处耦合的写法。
         右内边距（16px）与 MainLayout 内容的 p-4 同一口径，侧栏与卡片之间是一条统一的留白。 -->
    <div class="flex-1 min-w-0 min-h-0 flex">
      <!-- 2026-12-22 用户 #95 口径：「先用响应式布局把相关显示条目按折叠后的位置排好、
           宽高不变，然后折叠过程中不改变排布」——
           · .content-viewport 是可见视口：宽度随侧栏一起 300ms 过渡（折叠时逐渐变宽、
             展开时逐渐变窄），overflow-hidden 负责折叠期间裁掉右侧多出来的部分；
           · .content-sizer 是排布画布：宽度**立刻**取「折叠/展开后的目标内容宽度」
             （窗口宽 − 目标侧栏宽），页面里的 @container 断点/网格列数/分栏在点击瞬间
             就按目标宽度排好；动画期间它的宽度不变，所以条目位置与宽高都不再变化
             （展开时视口右侧留白逐渐收窄，折叠时右侧逐渐露出）；
           · 侧栏本体在槽内绝对定位、宽度也走同一条 300ms 过渡，槽与侧栏同步增缩；
           · 所有页面共用这套机制，不按页面写特例。 -->
      <div class="sidebar-slot" :style="{ width: sidebarStore.sidebarWidth + 'px' }">
        <Sidebar />
      </div>

      <div class="content-viewport flex-1 min-w-0 min-h-0 overflow-hidden flex">
        <!-- 内容区自己开滚动（各页面内部还有一层）。留白沿用原来的 p-6(24px)：
             侧栏不再是覆盖层，所以这 24px 就是「侧栏右边缘 → 内容卡片」的真实间距。
             2026-12-02：带 meta.fullBleed 的页面（/works）去掉这层 p-6。 -->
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
 * 视口宽度（CSS px，含滚动条前）：用来算「目标内容宽度」。
 * 目标内容宽度 = 窗口宽 − 目标侧栏宽（sidebarStore.sidebarWidth 在点击瞬间就是目标值），
 * 折叠/展开动画期间保持不变，页面 @container 布局因此只算一次、不再逐帧重排。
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
