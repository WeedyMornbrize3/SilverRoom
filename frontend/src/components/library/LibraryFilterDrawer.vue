<!-- frontend/src/components/library/LibraryFilterDrawer.vue
     游戏库筛选抽屉：右侧 380px，分组为数据源 / 游戏状态 / 标签（AND·OR）/ 添加时间 / 排序；条件先存草稿，
     底部「应用」才生效、「清除全部」立即回到默认；footer 固定底部，因为抽屉内容可能高于视口。 -->
<template>
  <n-drawer
    v-model:show="show"
    :width="380"
    placement="right"
    :auto-focus="false"
    :mask-style="maskStyle"
    @update:show="onShowChange"
  >
    <n-drawer-content :title="'筛选游戏'" :native-scrollbar="false" closable>
      <!-- 抽屉内容：分组之间用 gap 拉开，每组内部紧凑（与设置页同一套节奏） -->
      <div class="filter-body">
        <!-- ① 数据源 -->
        <FilterChipMultiGroup
          v-model="draft.sources"
          label="数据源"
          :options="SOURCE_OPTIONS"
        />

        <!-- ② 游戏状态 -->
        <FilterChipMultiGroup
          v-model="draft.statuses"
          label="游戏状态"
          :options="STATUS_OPTIONS"
        />

        <!-- ③ 标签：chip 输入 + AND/OR 切换 -->
        <div class="filter-section">
          <div class="flex items-center gap-2">
            <span class="filter-label">标签</span>
            <!-- AND / OR 切换：用 SegmentedControl（分段控件滑块），文案直接写 AND / OR。 -->
            <SegmentedControl
              class="tag-mode-seg ml-auto"
              :model-value="draft.tagMode"
              :options="TAG_MODE_OPTIONS"
              aria-label="标签匹配方式"
              size="medium"
              @update:model-value="(value) => (draft.tagMode = value === 'or' ? 'or' : 'and')"
            />
          </div>

          <TagFilterInput v-model="draft.tags" :options="tagOptions" label="标签筛选" />

          <!-- 只匹配到 0 部作品时即时提示，避免关了抽屉才发现筛空 -->
          <p v-if="draftPreviewCount === 0 && hasAnyDraftCondition" class="filter-warn">
            当前条件筛不到任何游戏，换个条件试试。
          </p>
        </div>

        <!-- ④ 添加时间 -->
        <div class="filter-section">
          <span class="filter-label">添加时间</span>
          <!-- 时间档位：SegmentedControl 分段滑块，选项为 全部（默认）/ 近一周 / 近一月 / 近一年 -->
          <SegmentedControl
            class="added-time-seg"
            :model-value="draft.addedPreset"
            :options="addedTimeOptions"
            aria-label="添加时间"
            size="medium"
            block
            @update:model-value="(value) => selectPreset(value as AddedTimePreset)"
          />

        </div>

        <!-- ⑤ 排序（首页陈列架的排序在各架子标题栏里，不显示这一组） -->
        <div v-if="showSort !== false" class="filter-section">
          <div class="flex items-center gap-2">
            <span class="filter-label">排序</span>
            <!-- 升/降序切换：一个按钮来回切，图标与文案同时变（不靠图标单独表意）。 -->
            <button
              type="button"
              class="sort-order-btn"
              :title="draft.sortOrder === 'asc' ? '当前升序，点击改为降序' : '当前降序，点击改为升序'"
              :aria-label="draft.sortOrder === 'asc' ? '当前升序，改为降序' : '当前降序，改为升序'"
              @click="toggleOrder"
            >
              <span
                :class="draft.sortOrder === 'asc' ? 'i-lucide-arrow-up-narrow-wide' : 'i-lucide-arrow-down-wide-narrow'"
                class="icon-xs"
                aria-hidden="true"
              />
              {{ draft.sortOrder === 'asc' ? '升序' : '降序' }}
            </button>
          </div>

          <div class="flex flex-wrap gap-1.5">
            <button
              v-for="option in SORT_OPTIONS"
              :key="option.value"
              type="button"
              class="multi-chip"
              :class="{ 'multi-chip--on': draft.sortKey === option.value }"
              :aria-pressed="draft.sortKey === option.value"
              @click="draft.sortKey = option.value"
            >
              {{ option.label }}
            </button>
          </div>

          <p class="filter-hint">
            排序不影响筛选结果，只改显示顺序。有搜索词时，作品名命中的会排在前面。
          </p>
        </div>
      </div>

      <!-- footer：固定在底部，任何时候都点得到。
           应用 = 把草稿整份拷进已应用并关抽屉；清除全部 = 立刻回到默认（不必再点应用）。 -->
      <template #footer>
        <div class="flex w-full items-center gap-2">
          <n-button size="small" :disabled="!anyCondition" @click="resetAll">
            <template #icon>
              <span class="i-lucide-rotate-ccw icon-xs" aria-hidden="true" />
            </template>
            清除全部
          </n-button>
          <!-- 预览计数：贴着眼睛告诉用户"这个条件会筛出几条"，避免点了应用才发现是 0 条 -->
          <span class="ml-auto text-xs text-tertiary tabular-nums">
            筛出 {{ draftPreviewCount }} / {{ total }} 款
          </span>
          <n-button type="primary" size="small" @click="applyDraft">应用</n-button>
        </div>
      </template>
    </n-drawer-content>
  </n-drawer>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { NButton, NDrawer, NDrawerContent } from 'naive-ui'
import type { LibraryWork } from '../../services/libraryService'
import {
  ADDED_TIME_OPTIONS,
  SORT_OPTIONS,
  SOURCE_OPTIONS,
  STATUS_OPTIONS,
  activeFilterCount,
  applyLibraryFilter,
} from '../../composables/useLibraryFilter'
import type {
  AddedTimePreset,
  LibraryFilterState,
  TagOption,
} from '../../composables/useLibraryFilter'
import TagFilterInput from './TagFilterInput.vue'
import SegmentedControl from '../ui/SegmentedControl.vue'
import FilterChipMultiGroup from './FilterChipMultiGroup.vue'

const props = defineProps<{
  /** 抽屉开关（v-model:show） */
  show: boolean
  /** 草稿条件（直接绑定对象，改它不会影响已应用的条件） */
  draft: LibraryFilterState
  /** 已应用条件（footer 的"清除全部"按钮要判断有没有条件） */
  applied: LibraryFilterState
  /** 库里全部作品（预览计数用） */
  works: LibraryWork[]
  /** 库里所有标签（带作品数），给 chip 输入的建议用 */
  tagOptions: TagOption[]
  /** 是否显示排序分组（首页陈列架视图为 false） */
  showSort?: boolean
}>()

const emit = defineEmits<{
  'update:show': [value: boolean]
  close: []
  apply: []
  reset: []
}>()

/** 标签匹配方式：AND（同时满足）/ OR（任一满足） */
const TAG_MODE_OPTIONS = [
  { value: 'and', label: 'AND' },
  { value: 'or', label: 'OR' },
]

/** 时间档位选项（转成可变数组给 SegmentedControl 的 options prop） */
const addedTimeOptions = ADDED_TIME_OPTIONS.map((option) => ({ value: option.value, label: option.label }))

/** n-drawer 的 v-model:show 需要一个本地可写 ref；变化再抛给父级 */
const showRef = ref(props.show)
watch(
  () => props.show,
  (value) => {
    showRef.value = value
  },
)
const show = computed({
  get: () => showRef.value,
  set: (value: boolean) => {
    showRef.value = value
    emit('update:show', value)
  },
})

/**
 * 遮罩观感与「添加游戏」弹窗一致：naive 的抽屉遮罩本身是 rgba(0,0,0,.3) 的纯色，
 * 这里补一层 backdrop-filter 虚化。用内联 style 而不是改主题，只影响这一个抽屉。
 */
const maskStyle = {
  backdropFilter: 'blur(8px)',
  backgroundColor: 'color-mix(in srgb, #000 32%, transparent)',
}

function onShowChange(value: boolean) {
  if (!value) emit('close')
}

/** 「全部作品」的数量（footer 里的分母） */
const total = computed(() => props.works.length)

/** 草稿条件下会筛出多少条（预览；不含排序的副作用） */
const draftPreviewCount = computed(() => applyLibraryFilter(props.works, props.draft).length)

/** 草稿里有没有任何条件（决定要不要显示"筛不到"的提示） */
const hasAnyDraftCondition = computed(() => activeFilterCount(props.draft) > 0)

/** 已应用里有没有条件（决定"清除全部"是否可点） */
const anyCondition = computed(() => activeFilterCount(props.applied) > 0)

/** 选时间档位：全部 / 近一周 / 近一月 / 近一年（都是滚动周期） */
function selectPreset(preset: AddedTimePreset) {
  props.draft.addedPreset = preset
  // 时间档位是滚动周期，清掉草稿里可能残留的起止日期，避免旧 localStorage 数据干扰
  props.draft.addedFrom = ''
  props.draft.addedTo = ''
}

function toggleOrder() {
  props.draft.sortOrder = props.draft.sortOrder === 'asc' ? 'desc' : 'asc'
}

function resetAll() {
  emit('reset')
}

function applyDraft() {
  emit('apply')
}
</script>

<style scoped>
/* 抽屉内容：分组之间 20px，组内紧凑。overflow 交给 n-drawer-content 自己的滚动区 */
.filter-body {
  display: flex;
  flex-direction: column;
  gap: 20px;
  padding-bottom: 4px;
}

.filter-section {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.filter-label {
  font-size: 12px;
  font-weight: 500;
  color: var(--color-text-secondary);
  white-space: nowrap;
}

/* 升/降序按钮：文字按钮带图标，悬停时变品牌色（与「清空」同一档次要动作） */
.sort-order-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  margin-left: auto;
  padding: 2px 8px;
  font-size: 11px;
  color: var(--color-text-secondary);
  background: transparent;
  border: 1px solid var(--color-border);
  border-radius: 999px;
  cursor: pointer;
  transition:
    color var(--motion-fast) var(--ease-enter),
    border-color var(--motion-fast) var(--ease-enter);
}
.sort-order-btn:hover {
  color: var(--color-brand-text);
  border-color: var(--color-primary);
}

/* 时间档位滑块：6 个选项在 380px 抽屉里用紧凑内边距 + 小一号字，避免换行/溢出 */
.added-time-seg :deep(.seg-opt) {
  padding: 0 4px;
  gap: 2px;
  font-size: 12px;
}

/* AND / OR 滑块：抽屉里和标签标题同一行，紧凑一点 */
.tag-mode-seg :deep(.seg-opt) {
  padding: 0 12px;
  font-size: 12px;
  min-width: 44px;
}

/* chip 样式（.multi-chip / --on）统一在 global.css（与 FilterChipMultiGroup 共用）。 */

/* 提示文案统一：小字、tertiary、不换行成两行以上（抽屉窄，长句要留出行距） */
.filter-hint,
.filter-warn {
  margin: 0;
  font-size: 11px;
  line-height: 1.6;
  color: var(--color-text-tertiary);
}
/* 「筛不到」用警示色：这是需要用户动作的信息，不能被当成普通说明读过去 */
.filter-warn {
  color: var(--color-warning);
}
</style>
