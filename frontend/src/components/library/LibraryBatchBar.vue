<!-- frontend/src/components/library/LibraryBatchBar.vue
     右侧批量操作长条（2026-12-19 从 views/LibraryPage.vue 拆出）：
       · 浮空的独立小卡片（宽 56px），胶囊形、半透明毛玻璃，Teleport 到 body；
       · 不挤压网格：网格宽度在任何窗口尺寸下都与批量模式无关；
       · 定位由本组件自己测量（要同时知道网格行的 rect 与自身 offsetHeight）：
           · 横向 right：外侧留白够就贴在内容区右边缘之外，不够就收到离窗口右边 12px；
           · 纵向 top：在网格区域（网格顶部 → 视口底部）里居中，不压标题栏按钮。
       · 条内只放图标：标题图标 + 已选数量 + 全选 / 删除 / 退出三个图标按钮。
     页面通过 anchor-el 传入网格行元素（gridRowEl），并监听 toggle-all / delete / exit。 -->
<template>
  <Transition name="lib-drawer">
    <!-- ⚠️ 必须 Teleport 到 body（2026-12-14 修「大窗口下胶囊只显示部分」）。
         根因：这一页的滚动容器 `.lib-page.scroll-fade` 同时有
         `overflow-y: auto`（→ overflow-x 被算成 auto/hidden）和 `mask-image`
         （scroll-fade 的边缘渐隐），两者都会把**内部 position:fixed 的后代裁到自己的
         边界内**。而胶囊的 right 是相对**视口**算的，大窗口下内容区只有 1280 宽、
         居中后外侧留白在滚动容器之外 —— 胶囊右半边就伸出了滚动容器，被整条切掉。 -->
    <Teleport to="body">
      <aside
        v-if="show"
        ref="panelEl"
        class="lib-batch-panel"
        :style="panelStyle"
        aria-label="批量操作"
        title="批量操作：点击封面选择作品"
      >
        <span class="i-lucide-list-checks icon-sm text-brand flex-center" aria-hidden="true" />

        <p class="lib-batch-count" :title="`已选 ${selectedCount} / ${totalCount}`">
          <span class="lib-batch-num">{{ selectedCount }}</span>
          <span class="lib-batch-total">/{{ totalCount }}</span>
        </p>

        <!-- 操作竖向排布（用户要求）：全选 / 删除所选 / 退出 -->
        <div class="lib-batch-actions">
          <n-tooltip placement="left" :delay="300">
            <template #trigger>
              <n-button
                size="small"
                quaternary
                :disabled="!totalCount || removing"
                :aria-label="allSelected ? '取消全选' : '全选'"
                @click="emit('toggle-all')"
              >
                <template #icon>
                  <span :class="allSelected ? 'i-lucide-square-check-big' : 'i-lucide-square'" class="icon-sm" aria-hidden="true" />
                </template>
              </n-button>
            </template>
            {{ allSelected ? '取消全选' : '全选' }}
          </n-tooltip>

          <n-popconfirm
            positive-text="删除"
            negative-text="取消"
            :positive-button-props="{ type: 'error' }"
            @positive-click="emit('delete')"
          >
            <template #trigger>
              <n-button
                size="small"
                quaternary
                type="error"
                :disabled="!selectedCount || removing"
                :loading="removing"
                aria-label="删除所选"
              >
                <template #icon>
                  <span class="i-lucide-trash-2 icon-sm" aria-hidden="true" />
                </template>
              </n-button>
            </template>
            删除选中的 {{ selectedCount }} 款游戏？封面文件也会一并删除。
          </n-popconfirm>

          <n-tooltip placement="left" :delay="300">
            <template #trigger>
              <n-button size="small" quaternary aria-label="退出批量操作" @click="emit('exit')">
                <template #icon>
                  <span class="i-lucide-x icon-sm" aria-hidden="true" />
                </template>
              </n-button>
            </template>
            退出批量
          </n-tooltip>
        </div>
      </aside>
    </Teleport>
  </Transition>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { NButton, NPopconfirm, NTooltip } from 'naive-ui'
import { useResizeObserver } from '../../composables/useResizeObserver'

const props = withDefaults(
  defineProps<{
    show?: boolean
    /** 用于测量「内容区右边缘到视口右侧还剩多少」的网格行元素 */
    anchorEl?: HTMLElement | null
    selectedCount?: number
    totalCount?: number
    allSelected?: boolean
    removing?: boolean
  }>(),
  { show: false, anchorEl: null, selectedCount: 0, totalCount: 0, allSelected: false, removing: false },
)

const emit = defineEmits<{
  'toggle-all': []
  delete: []
  exit: []
}>()

/** 长条宽 / 与内容区的间距 / 与窗口边的最小呼吸位（px），与 CSS 里的宽度必须一致 */
const BATCH_PANEL_WIDTH = 56
const BATCH_PANEL_GAP = 8
const BATCH_PANEL_MIN_EDGE = 12

const panelEl = ref<HTMLElement | null>(null)
/** 长条右边缘离视口右边的距离（px） */
const panelRight = ref(BATCH_PANEL_MIN_EDGE)
/** 长条上边缘离视口顶部的距离（px）；0 = 还没测到，此时保持 CSS 里的居中兜底 */
const panelTop = ref(0)

const panelStyle = computed(() => ({
  right: `${panelRight.value}px`,
  top: `${panelTop.value}px`,
}))

/** 测量并写入长条的 right（横向定位） */
function measureRight() {
  const row = props.anchorEl
  if (!row) return
  const rect = row.getBoundingClientRect()
  const outerSpace = window.innerWidth - rect.right
  // 整条放到内容区右侧需要：间距 + 条宽 + 右边最小呼吸位
  const needed = BATCH_PANEL_GAP + BATCH_PANEL_WIDTH + BATCH_PANEL_MIN_EDGE
  panelRight.value = outerSpace >= needed
    ? outerSpace - BATCH_PANEL_GAP - BATCH_PANEL_WIDTH
    : BATCH_PANEL_MIN_EDGE
  measureTop()
}

/** 测量并写入长条的 top（在网格区域里纵向居中，不压标题栏按钮） */
function measureTop() {
  const row = props.anchorEl
  if (!row) return
  const rect = row.getBoundingClientRect()
  const top = Math.max(rect.top, 0)
  const bottom = window.innerHeight
  // 可用高度不够整条时，贴着上界放（优先保证不压标题栏按钮）
  const space = bottom - top
  const panelH = panelEl.value?.offsetHeight ?? 0
  panelTop.value = panelH > 0 && space > panelH
    ? Math.round(top + (space - panelH) / 2)
    : Math.round(top + 8)
}

/**
 * 进入批量模式的第一帧先量 right（网格位置已知），
 * 第二帧等长条渲染出来（能取到 offsetHeight）再按真实高度量 top。
 */
function scheduleMeasure() {
  void nextTick(() => {
    measureRight()
    void nextTick(measureTop)
  })
}

// 侧栏折叠/展开只改内容区宽度、不改窗口尺寸，单靠 window.resize 会漏掉这种变化
const resize = useResizeObserver(() => measureRight())

watch(
  () => props.anchorEl,
  (el) => {
    if (el) {
      resize.observe(el)
      scheduleMeasure()
    }
  },
  { immediate: true, flush: 'post' },
)

watch(
  () => props.show,
  (visible) => {
    if (visible) scheduleMeasure()
    else void nextTick(measureRight)
  },
  { flush: 'post' },
)

onMounted(() => {
  window.addEventListener('resize', measureRight)
  measureRight()
})

onUnmounted(() => {
  window.removeEventListener('resize', measureRight)
})
</script>

<style scoped>
/* ===== 右侧批量操作长条（批量模式下浮出的独立小卡片，胶囊形）=====
   定位（两个方向的算法都在 script 里，见 measureRight / measureTop）：
     · 横向 right 由 JS 算 —— 外侧留白够就整条贴到内容区右边缘之外（只用那条本来空着的
       留白，谁也碰不到）；不够就收到离窗口右边 12px（宁可轻微压住最后一列卡片的右角，
       也不能被窗口裁掉）。
     · 纵向 top 由 JS 算 —— 在**网格区域**（网格顶部 → 视口底部）里居中，
       而不是相对整个视口居中（旧写法会让长条压住标题卡片里的「退出批量」按钮）。
     · fixed 而不是 absolute：页面滚动时它要一直停在视野里。
   胶囊形：border-radius 取宽度的一半 999px，两端自然成半圆。
   z-index 1050：低于标题栏（1100）、高于侧栏（1000）与页面内容。 */
.lib-batch-panel {
  position: fixed;
  /* 纵向位置由 measureTop() 按「网格区域」算出来写进内联 top。
     ⚠️ 这里**不能再写 translateY(-50%)**：内联 top 已经给的是上边缘坐标。 */
  top: 50%;
  z-index: 1050;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
  width: 56px;
  /* 上下比左右多留 8px：胶囊两端的半圆会"吃掉"视觉空间，内容要往中间收一点 */
  padding: 16px 0;
  border: 1px solid var(--color-border);
  border-radius: 999px;
  /* 2026-12-14：改成半透明毛玻璃，窄窗口压住最后一列封面右角时还能透出下面的图 */
  background: color-mix(in srgb, var(--color-bg-card) 72%, transparent);
  backdrop-filter: blur(14px) saturate(1.2);
  -webkit-backdrop-filter: blur(14px) saturate(1.2);
  box-shadow: var(--color-shadow-heavy);
}

.lib-batch-count {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 1px;
  margin: 0;
  line-height: 1.1;
  font-variant-numeric: tabular-nums;
}

.lib-batch-num {
  font-size: 15px;
  font-weight: 600;
  color: var(--color-text-primary);
}

.lib-batch-total {
  font-size: 10px;
  color: var(--color-text-tertiary);
}

/* 操作竖向排布（用户要求）：一条竖线三个图标按钮 */
.lib-batch-actions {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
}

/* 出入场：从右侧滑入 + 淡入（元素自身不带 translateY，纵向位置由内联 top 决定） */
.lib-drawer-enter-active,
.lib-drawer-leave-active {
  transition:
    opacity var(--motion-slow) var(--ease-enter),
    transform var(--motion-slow) var(--ease-enter);
}

.lib-drawer-enter-from,
.lib-drawer-leave-to {
  opacity: 0;
  transform: translateX(12px);
}
</style>
