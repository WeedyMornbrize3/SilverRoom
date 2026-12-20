<template>
  <div class="flex h-screen w-screen bg-primary pt-[30px]">
    <TitleBar />

    <!-- 侧栏与页面内容在**同一条 flex 行**里排布（用户 2026-11-28：「与其他 router ui 一起排布」）。
         2026-11-28 之前 aside 是 `fixed` 覆盖层，靠给 router-view 加 padding-left 让位；
         现在改成普通 flex 子项：宽度由 Sidebar 自己过渡（折叠 72 / 展开 250），
         内容区自然跟在后面，不再需要"让位补偿"这种两处耦合的写法。
         右内边距（16px）与 MainLayout 内容的 p-4 同一口径，侧栏与卡片之间是一条统一的留白。 -->
    <div class="flex-1 min-w-0 min-h-0 flex">
      <!-- #61（2026-12-20 用户口径）：「在点击折叠时，在过渡动画前，计算结束时的内容排布，
           提前使用结束后的内容排布，然后过渡动画」。
           · 外层占位槽的宽度**立即**切到目标宽度（无过渡）→ 内容区只重排一次，
             直接落到结束时的布局（容器查询 / 图表只在点击瞬间重算一次）；
           · 侧栏本体在槽内绝对定位，宽度仍走 300ms 过渡：
             展开时槽已预留 250px，侧栏从 72 长到 250（空白被填满）；
             折叠时槽已缩到 72px，侧栏从 250 缩到 72 覆盖在内容上（逐渐露出内容）。
           动画期间内容区宽度不变，不再逐帧重排。 -->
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
/* 占位槽宽度立即变化（不要 transition）；侧栏本体在槽内绝对定位、自己过渡宽度 */
.sidebar-slot {
  position: relative;
  flex-shrink: 0;
  height: 100%;
}

.sidebar-slot :deep(.sidebar) {
  position: absolute;
  top: 0;
  left: 0;
  height: 100%;
}
</style>
