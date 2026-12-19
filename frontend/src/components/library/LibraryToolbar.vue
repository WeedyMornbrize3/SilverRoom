<!-- frontend/src/components/library/LibraryToolbar.vue
     游戏库顶部工具条（2026-12-19 从 views/LibraryPage.vue 拆出）：
       左侧：胶囊搜索框（回车/清空立即生效，停止输入 1.5s 自动生效）+ 数量小字
             （平时「可见 / 总数」，批量模式下「已选 N 款」）；
       右侧：刷新 / 批量操作（批量模式下换成退出批量）/ 筛选（带条件数徽标）/
             「添加游戏」下拉按钮（手动搜索 / 从本地文件夹导入 / 从 Steam 导入）。
       无卡片外壳（2026-12-14 用户要求删掉原「游戏库」标题卡片）。
       class 透传到根 .lib-toolbar（方便页面容器查询 / 布局微调）。 -->
<template>
  <div class="lib-toolbar">
    <!-- 搜索框：胶囊形 + 淡色背景（仿参考 UI）。回车才搜，clearable 自带右侧清除按钮。 -->
    <n-input
      :value="searchText"
      class="lib-search"
      type="text"
      size="medium"
      round
      clearable
      placeholder="搜索游戏…"
      aria-label="库内搜索"
      @update:value="(value: string) => emit('update:searchText', value)"
      @keyup.enter="emit('submit-search')"
      @clear="emit('submit-search')"
    >
      <template #prefix>
        <span class="i-lucide-search icon-sm text-tertiary" aria-hidden="true" />
      </template>
    </n-input>

    <!-- 数量：批量模式下显示选择进度，平时显示「可见 / 总数」。
         ⚠️ 为什么平时也要显示"筛出 N / 共 M"而不只是总数：用户开着筛选时
         最容易以为"库里的东西丢了"，把分母明确写出来就没有这个疑问。 -->
    <span v-if="batchMode" class="lib-count">
      点击封面选择 · 已选
      <span class="text-primary font-medium tabular-nums">{{ selectedCount }}</span>
      款
    </span>
    <span v-else class="lib-count">
      <template v-if="filterActive">
        <span class="text-primary font-medium tabular-nums">{{ visibleCount }}</span>
        <span class="text-tertiary"> / {{ totalCount }} 款</span>
      </template>
      <template v-else>
        已入库 <span class="text-primary font-medium tabular-nums">{{ totalCount }}</span> 款
      </template>
    </span>

    <!-- 右侧按钮组：浅色底图标按钮（刷新 / 批量 / 筛选）+ 带图标与文字的「添加游戏」下拉 -->
    <div class="lib-toolbar-actions">
      <n-tooltip trigger="hover">
        <template #trigger>
          <n-button
            :style="toolButtonStyle"
            :disabled="loading"
            aria-label="刷新游戏库"
            @click="emit('refresh')"
          >
            <template #icon>
              <span class="i-lucide-refresh-cw icon-sm" aria-hidden="true" />
            </template>
          </n-button>
        </template>
        {{ loading ? '刷新中…' : '刷新游戏库' }}
      </n-tooltip>

      <n-tooltip v-if="!batchMode" trigger="hover">
        <template #trigger>
          <n-button
            :style="toolButtonStyle"
            :disabled="!canBatch"
            aria-label="批量操作"
            @click="emit('enter-batch')"
          >
            <template #icon>
              <span class="i-lucide-list-checks icon-sm" aria-hidden="true" />
            </template>
          </n-button>
        </template>
        批量操作
      </n-tooltip>
      <n-tooltip v-else trigger="hover">
        <template #trigger>
          <n-button :style="toolButtonStyle" aria-label="退出批量操作" @click="emit('exit-batch')">
            <template #icon>
              <span class="i-lucide-x icon-sm" aria-hidden="true" />
            </template>
          </n-button>
        </template>
        退出批量操作
      </n-tooltip>

      <n-badge
        :value="filterActiveCount"
        :max="99"
        :offset="[2, -2]"
        class="lib-filter-badge"
      >
        <n-tooltip trigger="hover">
          <template #trigger>
            <n-button
              :style="toolButtonStyle"
              class="lib-filter-btn"
              :class="{ 'lib-filter-btn--on': filterActiveCount > 0 }"
              aria-label="筛选游戏"
              @click="emit('open-filter')"
            >
              <template #icon>
                <span class="i-lucide-sliders-horizontal icon-sm" aria-hidden="true" />
              </template>
            </n-button>
          </template>
          {{ filterActiveCount > 0 ? `筛选游戏（已启用 ${filterActiveCount} 项条件）` : '筛选游戏' }}
        </n-tooltip>
      </n-badge>

      <n-dropdown
        v-model:show="addMenuOpen"
        trigger="click"
        placement="bottom-end"
        :options="addGameMenuOptions"
        :render-label="renderRichDropdownRow"
        @select="handleAddGameMenuSelect"
      >
        <n-button
          :style="addGameButtonStyle"
          class="dropdown-trigger"
          data-dropdown-trigger
          aria-label="添加游戏"
        >
          <template #icon>
            <span class="i-lucide-plus icon-sm" aria-hidden="true" />
          </template>
          <span class="lib-add-game-label">添加游戏</span>
          <!-- 箭头随菜单开合上下旋转（2026-12-17 用户第 1 条） -->
          <span
            class="i-lucide-chevron-down icon-xs ml-1 lib-add-game-arrow"
            :class="{ 'lib-add-game-arrow--open': addMenuOpen }"
            aria-hidden="true"
          />
        </n-button>
      </n-dropdown>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { NBadge, NButton, NDropdown, NInput, NTooltip } from 'naive-ui'
import { richOption, renderRichDropdownRow } from '../../utils/dropdownMenu'

/** 「添加游戏」下拉菜单能触发的三种模式 */
export type AddGameMenuKey = 'manual' | 'folder' | 'steam'

withDefaults(
  defineProps<{
    searchText: string
    visibleCount: number
    totalCount: number
    filterActive: boolean
    filterActiveCount: number
    batchMode: boolean
    selectedCount: number
    loading: boolean
    /** 当前是否有可见作品可进入批量模式 */
    canBatch?: boolean
  }>(),
  { canBatch: true },
)

const emit = defineEmits<{
  'update:searchText': [value: string]
  'submit-search': []
  refresh: []
  'enter-batch': []
  'exit-batch': []
  'open-filter': []
  'add-game': [mode: AddGameMenuKey]
}>()

/** 工具条浅底图标按钮 / 添加游戏按钮的内联主题变量（naive 会把按钮色写成内联变量，class 盖不住） */
const toolButtonStyle: Record<string, string> = {
  width: '36px',
  height: '36px',
  padding: '0',
  borderRadius: '10px',
  '--n-color': 'color-mix(in srgb, var(--color-bg-card) 88%, transparent)',
  '--n-color-hover': 'var(--color-bg-hover)',
  '--n-color-pressed': 'var(--color-bg-tertiary)',
  '--n-color-focus': 'var(--color-bg-hover)',
  '--n-text-color': 'var(--color-text-secondary)',
  '--n-text-color-hover': 'var(--color-text-primary)',
  '--n-text-color-pressed': 'var(--color-text-primary)',
  '--n-text-color-focus': 'var(--color-text-primary)',
  '--n-border': '1px solid color-mix(in srgb, var(--color-border) 55%, transparent)',
  '--n-border-hover': '1px solid var(--color-border)',
  '--n-border-pressed': '1px solid var(--color-border)',
  '--n-border-focus': '1px solid var(--color-border)',
}
const addGameButtonStyle: Record<string, string> = {
  ...toolButtonStyle,
  width: 'auto',
  padding: '0 14px',
  fontSize: '13px',
  fontWeight: '500',
  // 下拉触发器与 stats 的 n-select 对齐：hover/pressed/focus 不改变底色与描边，
  // 反馈只由「按下缩放 + 波纹」给出 —— 统一由 global.css 的 [data-dropdown-trigger] 变量锁回静息值。
}

/** 下拉菜单开合状态：控制「添加游戏」箭头上下旋转（2026-12-17 用户第 1 条） */
const addMenuOpen = ref(false)

/** 「添加游戏」下拉菜单（2026-12-17 用户第 2 条：从本地文件夹导入 与 从 Steam 导入 互换位置） */
const addGameMenuOptions = [
  richOption({
    key: 'manual',
    label: '手动搜索',
    description: '输入关键词搜索 DLsite / Steam / VNDB 作品',
    menuIcon: 'i-lucide-search',
  }),
  richOption({
    key: 'folder',
    label: '从本地文件夹导入',
    description: '选择 DLsite 游戏目录批量扫描添加',
    menuIcon: 'i-lucide-folder-open',
  }),
  richOption({
    key: 'steam',
    label: '从 Steam 导入',
    description: '扫描本机已安装的 Steam 库游戏',
    menuIcon: 'i-lucide-gamepad-2',
  }),
]

function handleAddGameMenuSelect(key: string | number) {
  if (key === 'manual' || key === 'folder' || key === 'steam') {
    emit('add-game', key)
  }
}
</script>

<style scoped>
/* ===== 顶部工具条（2026-12-15 改版：仿参考 UI）=====
   胶囊搜索框 + 浅色底图标按钮 + 带图标与文字的「添加游戏」下拉按钮。
   搜索框与按钮都是 36px 高，整行垂直居中对齐。 */
.lib-toolbar {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 2px 0;
}

.lib-search {
  flex: 1 1 auto;
  min-width: 160px;
  max-width: 560px;
}

.lib-search {
  border-radius: 999px !important;
  background: color-mix(in srgb, var(--color-bg-card) 62%, transparent) !important;
}

.lib-search :deep(.n-input__border),
.lib-search :deep(.n-input__state-border) {
  border-radius: 999px !important;
}

/* 数量小字：不换行、数字等宽 */
.lib-count {
  flex-shrink: 0;
  font-size: 12px;
  color: var(--color-text-tertiary);
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
}

/* 右侧按钮组 */
.lib-toolbar-actions {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  gap: 8px;
  margin-left: auto;
}

/* 筛选按钮有生效条件时：品牌色描边（用户要求「有筛选时按钮变成主题色描边」） */
.lib-filter-btn {
  position: relative;
}
.lib-filter-btn--on {
  color: var(--color-brand-text) !important;
}
.lib-filter-btn--on::after {
  content: '';
  position: absolute;
  inset: -2px;
  border: 1px solid var(--color-primary);
  border-radius: 10px;
  pointer-events: none;
}

/* 徽标容器：让 naive 的圆点压在按钮右上角而不把这一行撑高 */
.lib-filter-badge {
  display: inline-flex;
  align-items: center;
  line-height: 1;
}

/* 添加游戏箭头：随菜单开合上下旋转（2026-12-17 用户第 1 条） */
.lib-add-game-arrow {
  transition: transform var(--motion-base) var(--ease-enter);
}
.lib-add-game-arrow--open {
  transform: rotate(180deg);
}

/* 窄窗：隐藏添加游戏按钮的文字只留图标，避免工具条折成两行（容器查询块放最末尾） */
@container lib-body (max-width: 620px) {
  .lib-toolbar .lib-add-game-label {
    display: none;
  }
}
</style>
