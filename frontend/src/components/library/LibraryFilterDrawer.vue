<!-- frontend/src/components/library/LibraryFilterDrawer.vue
     游戏库筛选抽屉（2026-12-14 新增）。

     用户原话：「library界面添加筛选游戏功能 放置在原游戏库所在卡片位置右侧
     点击筛选游戏功能后使用 naive ui抽屉 Drawer 右 弹出筛选选项 比如数据源筛选
     标签筛选参考 shadcn vue的tags input 通过添加时间筛选 游戏状态筛选
     并可以自行调节筛选相关条目的升序降序」。

     问清后的口径：
       · 抽屉：右侧、宽 380px、标题「筛选游戏」+ 右上 ✕、遮罩半透明 + 背景模糊
         （与「添加游戏」弹窗同一套 mask 观感）、内容区可滚；
       · 数据源 / 游戏状态：多选 chip 组，不选任何一项 = 该维度不限制；
       · 标签：chip 输入 + 库里标签下拉建议 + AND/OR 切换；
       · 添加时间：快捷档（全部 / 近 7 天 / 近 30 天 / 近 90 天 / 今年 / 自定义）
         + 自定义时出现 n-date-picker range；
       · 排序：排序依据（6 项）+ 升序/降序切换按钮；
       · 生效：底部「应用」按钮点下去才生效（不是即时生效）；
       · 附加：底部「清除全部」一键回到默认。

     为什么把「应用」放在 footer 而不是跟随滚动内容：抽屉内容可能高于视口
     （标签 + 时间 + 排序），按钮跟内容一起滚走的话，用户到底部才发现要点，
     又要滚回去改。footer 固定在抽屉底部，任何时候都能点到。 -->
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
            <!-- AND / OR 切换：用户要求「AND / OR 都做，抽屉里给一个切换开关」。
                 用 n-radio-group 块状按钮而不是 n-switch：两个状态都是"正常选项"，
                 没有哪个是"关掉"，开关语义会暗示其中一个是不活跃的。
                 文字写「同时满足 / 任一满足」而不是 AND/OR —— 中文界面上
                 AND/OR 对不写代码的人也未必一眼看懂。 -->
            <n-radio-group
              v-model:value="draft.tagMode"
              size="small"
              class="ml-auto"
              name="tag-match-mode"
              aria-label="标签匹配方式"
            >
              <n-radio-button value="and">同时满足</n-radio-button>
              <n-radio-button value="or">任一满足</n-radio-button>
            </n-radio-group>
          </div>

          <TagFilterInput v-model="draft.tags" :options="tagOptions" label="标签筛选" />

          <!-- 只匹配到 0 部作品时给个即时提示：用户不必关抽屉再发现筛空了 -->
          <p v-if="draftPreviewCount === 0 && hasAnyDraftCondition" class="filter-warn">
            当前条件筛不到任何游戏，换个条件试试。
          </p>
        </div>

        <!-- ④ 添加时间 -->
        <div class="filter-section">
          <span class="filter-label">添加时间</span>
          <div class="flex flex-wrap gap-1.5">
            <button
              v-for="option in ADDED_TIME_OPTIONS"
              :key="option.value"
              type="button"
              class="multi-chip"
              :class="{ 'multi-chip--on': draft.addedPreset === option.value }"
              :aria-pressed="draft.addedPreset === option.value"
              @click="selectPreset(option.value)"
            >
              {{ option.label }}
            </button>
          </div>

          <!-- 自定义区间：只在档位是「自定义」时出现（省下平时的高度）。
               value-format 用 yyyy-MM-dd 与 composable 里的 toDayKey 对齐，
               后端/库里的 created_at 也是按本地日期比较的。 -->
          <n-date-picker
            v-if="draft.addedPreset === 'custom'"
            v-model:formatted-value="customRange"
            type="daterange"
            value-format="yyyy-MM-dd"
            size="small"
            clearable
            class="w-full"
            start-placeholder="起始日期"
            end-placeholder="结束日期"
          />
        </div>

        <!-- ⑤ 排序 -->
        <div class="filter-section">
          <div class="flex items-center gap-2">
            <span class="filter-label">排序</span>
            <!-- 升/降序切换：用户要求「可以自行调节筛选相关条目的升序降序」。
                 一个按钮来回切，图标与文案同时变（不靠图标单独表意）。 -->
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
import { NButton, NDatePicker, NDrawer, NDrawerContent, NRadioButton, NRadioGroup } from 'naive-ui'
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
}>()

const emit = defineEmits<{
  'update:show': [value: boolean]
  close: []
  apply: []
  reset: []
}>()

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
 * 遮罩观感与「添加游戏」弹窗一致（用户要求「与现有添加游戏弹窗同一套 mask 观感」）。
 * naive 的抽屉遮罩本身是 rgba(0,0,0,.3) 的纯色，这里补一层 backdrop-filter 虚化。
 * 用内联 style 而不是改主题：只影响这一个抽屉，主题里的遮罩色是全站共用的。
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

/**
 * 自定义区间的双向绑定：n-date-picker 的 formatted-value 是 [string, string] | null，
 * 而草稿里存的是两个独立字符串（addedFrom / addedTo）。
 * 这里做一层转换，让「清空日历」也能正确落回空串 —— 否则清空后草稿里还留着旧日期，
 * 看起来日历是空的、筛出来却还是旧范围。
 */
const customRange = computed<[string, string] | null>({
  get: (): [string, string] | null => {
    if (props.draft.addedFrom && props.draft.addedTo) {
      return [props.draft.addedFrom, props.draft.addedTo]
    }
    return null
  },
  set: (value: [string, string] | null) => {
    if (Array.isArray(value) && value.length === 2 && value[0] && value[1]) {
      props.draft.addedFrom = value[0]
      props.draft.addedTo = value[1]
    } else {
      props.draft.addedFrom = ''
      props.draft.addedTo = ''
    }
  },
})

/**
 * 选时间档位。
 *
 * 点「自定义」时**保留**已经填过的日期（用户可能只是想回去改一下），
 * 点其它档位时清掉自定义日期 —— 不然日期还留在草稿里，下次点回「自定义」
 * 会突然冒出一段上次的区间，看起来像自己填的。
 */
function selectPreset(preset: AddedTimePreset) {
  props.draft.addedPreset = preset
  if (preset !== 'custom') {
    props.draft.addedFrom = ''
    props.draft.addedTo = ''
  }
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

/* chip 样式与 FilterChipMultiGroup 内部的一致（那是 scoped 的，这里要用一份）
   —— 抽屉里的"时间档位"与"排序依据"都复用这套外观，保证同一抽屉内视觉统一。 */
.multi-chip {
  padding: 3px 10px;
  font-size: 12px;
  line-height: 18px;
  color: var(--color-text-secondary);
  background: transparent;
  border: 1px solid var(--color-border);
  border-radius: 999px;
  cursor: pointer;
  transition:
    color var(--motion-fast) var(--ease-enter),
    border-color var(--motion-fast) var(--ease-enter),
    background-color var(--motion-fast) var(--ease-enter);
}
.multi-chip:hover {
  color: var(--color-text-primary);
  border-color: var(--color-border-dark);
}
.multi-chip--on {
  color: var(--color-brand-text);
  background: var(--color-primary-light);
  border-color: var(--color-primary);
  font-weight: 500;
}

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
