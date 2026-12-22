<!-- frontend/src/components/works/WorkSubnav.vue
     作品详情页吸顶子导航（2026-12-19 从 views/WorksPage.vue 拆出）：
     只保留三个下划线 tab（作品信息 / 游戏统计 / 编辑），带 role=tablist / role=tab。
     2026-12-19 用户：「tab左侧的小图加文字描述去除」「吸顶 tab 条右侧的状态徽章删除」。
     sticky 定位与背景渐变留在页面（.work-subnav 在滚动容器里），这里自带完整样式。 -->
<template>
  <div class="work-subnav">
    <div class="work-subnav-inner">
      <nav class="work-subnav-tabs" role="tablist" aria-label="作品详情分栏">
        <button
          v-for="tab in TABS"
          :key="tab.value"
          type="button"
          role="tab"
          class="work-tab-btn"
          :class="{ 'work-tab-btn--on': activeTab === tab.value }"
          :aria-selected="activeTab === tab.value"
          @click="emit('select', tab.value)"
        >
          {{ tab.label }}
        </button>
      </nav>
    </div>
  </div>
</template>

<script lang="ts">
export type WorkTab = 'info' | 'stats' | 'edit' | 'screenshots'
</script>

<script setup lang="ts">
const TABS: ReadonlyArray<{ value: WorkTab; label: string }> = [
  { value: 'info', label: '作品信息' },
  { value: 'stats', label: '游戏统计' },
  { value: 'edit', label: '编辑' },
  { value: 'screenshots', label: '截图' },
]

defineProps<{
  activeTab: WorkTab
}>()

const emit = defineEmits<{
  select: [tab: WorkTab]
}>()
</script>

<style scoped>
.work-subnav {
  position: sticky;
  top: 0;
  z-index: 20;
  background: var(--work-dyn-bg, var(--color-bg-primary));
  border-bottom: 1px solid var(--work-dyn-border, var(--color-border-light));
}

/* 2026-12-19 用户「hero与tab柔和过渡 同色调」：
   子导航（tab 条）顶部向上铺一段同色渐变，把 hero 底部（同用 --work-dyn-bg 收尾）
   与 tab 条之间的边界柔化掉；吸顶后这段会在滚动容器顶部被裁掉，不影响吸顶观感。 */
.work-subnav::before {
  content: '';
  position: absolute;
  left: 0;
  right: 0;
  top: -36px;
  height: 36px;
  pointer-events: none;
  background: linear-gradient(to bottom, transparent, var(--work-dyn-bg, var(--color-bg-primary)));
}

.work-subnav-inner {
  display: flex;
  align-items: center;
  gap: 14px;
  height: 58px;
  padding: 0 28px;
  min-width: 0;
}

.work-subnav-tabs {
  display: flex;
  align-items: stretch;
  align-self: stretch;
  gap: 24px;
  min-width: 0;
  margin-left: 0;
}

.work-tab-btn {
  display: inline-flex;
  align-items: center;
  height: 100%;
  padding: 0 2px;
  border: 0;
  border-bottom: 2px solid transparent;
  background: transparent;
  font: inherit;
  font-size: 14px;
  font-weight: 400;
  line-height: 1.4;
  white-space: nowrap;
  color: var(--color-text-tertiary);
  cursor: pointer;
  transition:
    color var(--motion-fast) var(--ease-enter),
    border-color var(--motion-fast) var(--ease-enter);
}

.work-tab-btn:hover {
  color: var(--color-text-secondary);
}

.work-tab-btn--on {
  font-weight: 500;
  color: var(--color-text-primary);
  border-bottom-color: var(--color-primary);
}

.work-tab-btn:focus-visible {
  outline: 2px solid var(--color-ring);
  outline-offset: -3px;
  border-radius: 4px;
}

@container workpage (max-width: 900px) {
  .work-subnav-inner {
    gap: 14px;
    padding: 0 16px;
  }

  .work-subnav-tabs {
    gap: 16px;
  }
}

@container workpage (max-width: 640px) {
  .work-subnav-tabs {
    margin-left: 0;
  }
}
</style>
