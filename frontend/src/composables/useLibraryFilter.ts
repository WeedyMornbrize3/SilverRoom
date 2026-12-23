// frontend/src/composables/useLibraryFilter.ts
// 游戏库（/library）的「库内搜索 + 筛选 + 排序」状态与算法；草稿 draft 与已应用 applied 分开，点「应用」才生效。
// 条件写 localStorage；搜索范围是作品名 + 制作方 + 标签，标签支持 AND/OR。

import { computed, reactive, ref, watch } from 'vue'
import { readStorageJson, writeStorageJson } from '../utils/storage'
import type { LibraryPlayStatus, LibrarySource, LibraryWork } from '../services/libraryService'
import { normalizePlayStatus } from '../services/libraryService'
import { LIBRARY_SOURCES } from '../services/sources'

// ===== 对外类型 =====

/** 标签匹配方式：AND = 必须同时带全部已选标签；OR = 带任意一个就算命中 */
export type TagMatchMode = 'and' | 'or'

/**
 * 添加时间的快捷档：全部（默认）/ 近一周 / 近一月 / 近一年。
 * 后三档都是**滚动周期**（含今天往前推）。
 */
export type AddedTimePreset = 'all' | 'week7' | 'day30' | 'year'

/** 排序依据（六项） */
export type SortKey =
  | 'createdAt'
  | 'name'
  | 'webRating'
  | 'userRating'
  | 'playTime'
  | 'lastLaunch'

/** 排序方向：asc = 升序（小 → 大 / A → Z），desc = 降序 */
export type SortOrder = 'asc' | 'desc'

/**
 * 一个可选的标签 + 库里有多少部作品带它。
 *
 * 定义在 composable 里而不是 .vue 组件里，方便抽屉组件与 TagFilterInput 共用同一类型。
 */
export interface TagOption {
  tag: string
  count: number
}

/**
 * 一整套筛选条件（draft 与 applied 都是这个形状）。
 *
 * query 存的是「已提交的搜索词」，输入框的实时内容不在这里。
 */
export interface LibraryFilterState {
  /** 已提交的搜索词（回车后才落到这里）；空串 = 不搜 */
  query: string
  /** 数据源多选；空数组 = 不限制 */
  sources: LibrarySource[]
  /** 游戏状态多选；空数组 = 不限制 */
  statuses: LibraryPlayStatus[]
  /** 已选标签 */
  tags: string[]
  /** 标签匹配方式 */
  tagMode: TagMatchMode
  /** 添加时间快捷档 */
  addedPreset: AddedTimePreset
  /** 自定义起止日期（仅 addedPreset === 'custom' 时有意义），格式 YYYY-MM-DD */
  addedFrom: string
  addedTo: string
  /** 排序依据 + 方向 */
  sortKey: SortKey
  sortOrder: SortOrder
}

// ===== 常量（界面直接复用，避免文案与值两处维护）=====

/**
 * 数据源选项：从 services/sources.ts 的 LIBRARY_SOURCES 生成，顺序、label 与图标统一维护；
 * 额外带上 source 让 FilterChipMultiGroup 在文字前渲染图标。
 */
export const SOURCE_OPTIONS: ReadonlyArray<{ value: LibrarySource; label: string; source: string }> =
  LIBRARY_SOURCES.map((item) => ({ value: item.value, label: item.label, source: item.value }))

/** 游戏状态选项：直接复用服务层那份（value 与后端一一对应，中文文案只在前端） */
export const STATUS_OPTIONS: ReadonlyArray<{ value: LibraryPlayStatus; label: string }> = [
  { value: 'wishlist', label: '想玩' },
  { value: 'playing', label: '在玩' },
  { value: 'finished', label: '玩过' },
  { value: 'onhold', label: '搁置' },
  { value: 'dropped', label: '弃坑' },
]

/** 添加时间快捷档（「全部」放在最前且为默认） */
export const ADDED_TIME_OPTIONS: ReadonlyArray<{ value: AddedTimePreset; label: string }> = [
  { value: 'all', label: '全部' },
  { value: 'week7', label: '近一周' },
  { value: 'day30', label: '近一月' },
  { value: 'year', label: '近一年' },
]

/** 排序依据选项 */
export const SORT_OPTIONS: ReadonlyArray<{ value: SortKey; label: string }> = [
  { value: 'createdAt', label: '添加时间' },
  { value: 'name', label: '作品名' },
  { value: 'webRating', label: '网上评分' },
  { value: 'userRating', label: '我的评分' },
  { value: 'playTime', label: '累计游玩时长' },
  { value: 'lastLaunch', label: '最近启动' },
]

/** localStorage 的键。带版本号：条件结构变化时旧数据要能安全丢掉 */
const STORAGE_KEY = 'library-filter-v1'

/** 默认条件：全部不限制 + 与原列表一致的排序（添加时间降序 = 最近入库在前） */
export function defaultFilterState(): LibraryFilterState {
  return {
    query: '',
    sources: [],
    statuses: [],
    tags: [],
    tagMode: 'and',
    addedPreset: 'all',
    addedFrom: '',
    addedTo: '',
    sortKey: 'createdAt',
    sortOrder: 'desc',
  }
}

/** 深拷贝一份条件（草稿 ↔ 已应用之间来回拷） */
export function cloneFilterState(state: LibraryFilterState): LibraryFilterState {
  return {
    ...state,
    sources: [...state.sources],
    statuses: [...state.statuses],
    tags: [...state.tags],
  }
}

// ===== 条件 ↔ 数值：徽标计数 / 是否在筛选中 =====

/**
 * 「已启用条件数」——筛选按钮上的数字徽标。
 *
 * 计数单位是维度而不是选项个数：勾了 DLsite + Steam 两个来源仍然算 1 项。
 * 标签只要选了（哪怕 1 个）算 1 项；搜索词有内容也算 1 项。
 */
export function activeFilterCount(state: LibraryFilterState): number {
  let count = 0
  if (state.query.trim()) count += 1
  if (state.sources.length) count += 1
  if (state.statuses.length) count += 1
  if (state.tags.length) count += 1
  if (state.addedPreset !== 'all') count += 1
  // 排序不算「筛选条件」：它不减少结果集，只是换顺序。
  // 如果算进徽标，用户"只想改个排序"也会看到一个提示数字，反而误以为筛掉了东西。
  return count
}

// ===== 日期工具 =====

/** 本地日期 YYYY-MM-DD（**不用 toISOString**：它按 UTC 切，晚上会差一天） */
function localDayKey(date: Date): string {
  const y = date.getFullYear()
  const m = `${date.getMonth() + 1}`.padStart(2, '0')
  const d = `${date.getDate()}`.padStart(2, '0')
  return `${y}-${m}-${d}`
}

/**
 * 把一条作品的「添加时间」转成本地日期文本。
 *
 * 后端给的是 RFC3339 带时区的字符串（time.Time 序列化）。取不出来（空串/老数据）
 * 就返回空串，调用方按"日期未知"处理 —— 未知日期不该被判成"不符合"，否则
 * 一切按时间筛选都会把老记录整批藏起来。
 */
function addedDayOf(work: LibraryWork): string {
  const raw = (work as { createdAt?: unknown }).createdAt
  if (typeof raw !== 'string' || !raw.trim()) return ''
  const ms = new Date(raw).getTime()
  if (!Number.isFinite(ms)) return ''
  return localDayKey(new Date(ms))
}

/** 快捷档 → 起止日期（含两端）。返回空串表示该端不限制 */
function presetRange(preset: AddedTimePreset, today: Date): { from: string; to: string } {
  const day = (offset: number) => {
    const date = new Date(today.getFullYear(), today.getMonth(), today.getDate())
    date.setDate(date.getDate() - offset)
    return localDayKey(date)
  }
  const todayKey = localDayKey(today)
  switch (preset) {
    case 'week7':
      // 近一周 = 今天与前 6 天（含今天共 7 个自然日）
      return { from: day(6), to: todayKey }
    case 'day30':
      // 近一月 = 今天往前 30 个自然日（含今天）
      return { from: day(29), to: todayKey }
    case 'year':
      // 近一年 = 今天往前 365 个自然日（含今天）—— 滚动周期，不是自然年
      return { from: day(364), to: todayKey }
    default:
      return { from: '', to: '' }
  }
}

/** 把各种形态的日期入参收敛成 YYYY-MM-DD（n-date-picker 给的是时间戳数字） */
export function toDayKey(value: unknown): string {
  if (typeof value === 'number' && Number.isFinite(value)) {
    return localDayKey(new Date(value))
  }
  if (typeof value === 'string') {
    const trimmed = value.trim()
    if (!trimmed) return ''
    if (/^\d{4}-\d{2}-\d{2}/.test(trimmed)) return trimmed.slice(0, 10)
    const ms = new Date(trimmed).getTime()
    return Number.isFinite(ms) ? localDayKey(new Date(ms)) : ''
  }
  return ''
}

// ===== 搜索 =====

/**
 * 搜索命中判定：作品名 / 制作方 / 标签，忽略大小写。
 *
 * 用 includes 而不是分词：作品名多是日文/中文的连续串；query 按空白切开要求全部命中。
 */
function matchesQuery(work: LibraryWork, query: string): boolean {
  const terms = query
    .toLowerCase()
    .split(/\s+/)
    .filter(Boolean)
  if (!terms.length) return true
  const name = (work.name ?? '').toLowerCase()
  const maker = (work.maker ?? '').toLowerCase()
  const tags = (work.tags ?? []).join('\u0000').toLowerCase()
  return terms.every(
    (term) => name.includes(term) || maker.includes(term) || tags.includes(term),
  )
}

/** 是否在作品名上命中（排序用：名称命中的排最前） */
function matchesName(work: LibraryWork, query: string): boolean {
  const terms = query
    .toLowerCase()
    .split(/\s+/)
    .filter(Boolean)
  if (!terms.length) return false
  const name = (work.name ?? '').toLowerCase()
  return terms.every((term) => name.includes(term))
}

// ===== 排序 =====

/** 把可能为空的字符串时间转成毫秒；解析不出按 0（排到队尾） */
function timeMs(raw: unknown): number {
  if (typeof raw !== 'string' || !raw.trim()) return 0
  const ms = new Date(raw).getTime()
  return Number.isFinite(ms) ? ms : 0
}

/**
 * 数字比较器的空值口径：空值排在可见数据之后（0 = 没有评价 / 0 秒 = 没玩过）。
 * 降序时它们本来就该在最后；升序时空值会冲在最前面，符合"从小到大"的字面含义，不做特殊处理。
 */
function compareBy(key: SortKey, order: SortOrder) {
  const dir = order === 'asc' ? 1 : -1
  return (a: LibraryWork, b: LibraryWork): number => {
    switch (key) {
      case 'name': {
        // 作品名用本地化排序而不是逐字节比：日文假名/汉字混排时，
        // 逐字节会把"あ"排在"ア"后面这种反直觉顺序。localeCompare 是浏览器的
        // 标准做法，本机 WebView2 支持。
        return a.name.localeCompare(b.name, 'ja') * dir
      }
      case 'webRating':
        return ((a.webRating ?? 0) - (b.webRating ?? 0)) * dir
      case 'userRating':
        return ((a.userRating ?? 0) - (b.userRating ?? 0)) * dir
      case 'playTime':
        return ((a.playTimeTotalSeconds ?? 0) - (b.playTimeTotalSeconds ?? 0)) * dir
      case 'lastLaunch':
        return (timeMs(a.lastLaunchAt) - timeMs(b.lastLaunchAt)) * dir
      case 'createdAt':
      default:
        return (timeMs(a.createdAt) - timeMs(b.createdAt)) * dir
    }
  }
}

// ===== 主逻辑 =====

/**
 * 汇总库里所有标签 + 每标签带多少部作品（抽屉里 chip 输入的下拉建议用）。
 *
 * 只算当前库里的作品，按标签文本不区分大小写合并；计数是作品数，与 /stats 的标签分布同一口径。
 * 排序：作品数降序，并列按标签文本升序。
 */
export function buildTagOptions(works: LibraryWork[]): TagOption[] {
  const buckets = new Map<string, { tag: string; count: number }>()
  for (const work of works) {
    const seen = new Set<string>()
    for (const raw of work.tags ?? []) {
      const tag = raw.trim()
      if (!tag) continue
      const key = tag.toLowerCase()
      // 同一个作品带重复标签时只算一次（数据里偶有重复，尤其是抓取 + 手工都加过同一词）
      if (seen.has(key)) continue
      seen.add(key)
      const bucket = buckets.get(key)
      if (bucket) {
        bucket.count += 1
      } else {
        buckets.set(key, { tag, count: 1 })
      }
    }
  }
  return [...buckets.values()].sort((a, b) => {
    if (a.count !== b.count) return b.count - a.count
    return a.tag.localeCompare(b.tag, 'ja')
  })
}

/**
 * 对一份列表做「搜索 → 筛选 → 排序」，返回新数组（不改入参）。
 *
 * 抽成独立函数：抽屉的实时预览与页面网格共用同一份实现，预览数字与实际结果同源。
 *
 * 筛选维度之间是 AND；每个维度内部：
 *   · 数据源 / 状态：多选项之间是 OR；
 *   · 标签：按 tagMode，AND（同时带全部）或 OR（带任意一个）。
 */
export function applyLibraryFilter(
  works: LibraryWork[],
  state: LibraryFilterState,
): LibraryWork[] {
  const query = state.query.trim()
  const term = query.toLowerCase()
  const hasQuery = Boolean(query)

  // 时间范围先算好（只算一次，别在每条的 filter 里反复 new Date）
  const today = new Date()
  const range = presetRange(state.addedPreset, today)

  const selectedTags = state.tags.map((tag) => tag.trim()).filter(Boolean)

  const filtered = works.filter((work) => {
    if (!matchesQuery(work, query)) return false

    if (state.sources.length && !state.sources.includes(work.source as LibrarySource)) {
      return false
    }

    if (
      state.statuses.length &&
      !state.statuses.includes(normalizePlayStatus(work.playStatus))
    ) {
      return false
    }

    if (selectedTags.length) {
      const workTags = (work.tags ?? []).map((tag) => tag.toLowerCase())
      const hit = state.tagMode === 'and'
        ? selectedTags.every((tag) => workTags.includes(tag.toLowerCase()))
        : selectedTags.some((tag) => workTags.includes(tag.toLowerCase()))
      if (!hit) return false
    }

    if (range.from || range.to) {
      const day = addedDayOf(work)
      // 日期未知（老记录）不被时间条件排除：用户没法在这个维度上判断它，
      // 藏起来只会让他以为"作品没了"。宁可多给一条。
      if (day) {
        if (range.from && day < range.from) return false
        if (range.to && day > range.to) return false
      }
    }

    return true
  })

  const compare = compareBy(state.sortKey, state.sortOrder)
  // 有搜索词时，名称命中的排在前面，其余按选定排序。
  // 用 sort 而不是先分成两组：分组再拼接会丢掉选定排序，也会让"同名但不同字段命中"
  // 的作品位置突然互换，看起来像在乱跳。
  return filtered.sort((a, b) => {
    if (hasQuery && term) {
      const aName = matchesName(a, query)
      const bName = matchesName(b, query)
      if (aName !== bName) return aName ? -1 : 1
    }
    return compare(a, b)
  })
}

/**
 * 这个 composable 在页面 setup 里调一次，返回草稿/已应用两份状态与操作。
 *
 * 为什么把「抽屉开关」「库里所有标签」也放进来：它们都是"筛选这件事"的一部分，
 * 页面只用拿到一个对象就能把工具条与抽屉都接好。
 */
export function useLibraryFilter() {
  /** 已应用（真正作用在网格上的）条件；初值从 localStorage 读回 */
  const applied = reactive<LibraryFilterState>(loadState())
  /** 抽屉里的草稿；打开抽屉时从 applied 拷一份 */
  const draft = reactive<LibraryFilterState>(cloneFilterState(applied))
  /** 抽屉是否打开 */
  const drawerOpen = ref(false)
  /** 已应用条件是否非默认（工具条据此给筛选按钮上色） */
  const activeCount = computed(() => activeFilterCount(applied))

  /** 打开抽屉：每次都从 applied 重新拷，丢掉上次没点应用就关掉的改动 */
  function openDrawer() {
    Object.assign(draft, cloneFilterState(applied))
    drawerOpen.value = true
  }

  /** 关抽屉（不改 applied） */
  function closeDrawer() {
    drawerOpen.value = false
  }

  /** 点「应用」：把草稿整份拷到已应用上，然后关抽屉 */
  function applyDraft() {
    Object.assign(applied, cloneFilterState(draft))
    drawerOpen.value = false
  }

  /** 清除全部条件（回到默认），并立刻生效 —— 这个按钮的语义就是"现在就恢复全量" */
  function resetAll() {
    const next = defaultFilterState()
    Object.assign(draft, cloneFilterState(next))
    Object.assign(applied, cloneFilterState(next))
  }

  /**
   * 工具条搜索框提交：提交的搜索词立刻生效（不必再点抽屉里的应用），
   * 同时同步进 draft，保证之后打开抽屉看到的条件与生效的一致。
   */
  function setQuery(query: string) {
    const value = query.trim()
    applied.query = value
    draft.query = value
  }

  /**
   * 对一份列表应用**已生效**的条件（网格渲染走这个）。
   * 实现见上面独立的 applyLibraryFilter —— 抽屉的预览与这里同源。
   */
  function apply(works: LibraryWork[], state: LibraryFilterState = applied): LibraryWork[] {
    return applyLibraryFilter(works, state)
  }

  // ===== 持久化 =====
  // 只存 applied：draft 是"还没生效的打算"，重启后再冒出来会让用户困惑。
  watch(
    applied,
    () => {
      // 隐私模式/配额满：writeStorageJson 静默失败，绝不能让筛选功能因此报错
      writeStorageJson(STORAGE_KEY, applied)
    },
    { deep: true },
  )

  return {
    applied,
    draft,
    drawerOpen,
    activeCount,
    openDrawer,
    closeDrawer,
    applyDraft,
    resetAll,
    setQuery,
    apply,
  }
}

// ===== 读回（放在最后，避免上面的常量被 hoist 影响阅读顺序）=====

/**
 * 从 localStorage 读回条件。
 *
 * 逐字段校验：存储可能缺字段或类型不对（比如 sources 里出现已删除的来源名），
 * 整份信任会让页面抛错白屏；任何一项不认识就退回默认值。
 */
function loadState(): LibraryFilterState {
  const fallback = defaultFilterState()
  const parsed = readStorageJson<unknown>(STORAGE_KEY, null)
  if (!parsed || typeof parsed !== 'object') return fallback
  const source = parsed as Record<string, unknown>

  const pickArray = <T extends string>(value: unknown, allowed: readonly T[]): T[] => {
    if (!Array.isArray(value)) return []
    const set = new Set(allowed as readonly string[])
    return value.filter((item): item is T => typeof item === 'string' && set.has(item))
  }

  const pickEnum = <T extends string>(value: unknown, allowed: readonly T[], fallbackValue: T): T => {
    return typeof value === 'string' && (allowed as readonly string[]).includes(value)
      ? (value as T)
      : fallbackValue
  }

  return {
    query: typeof source.query === 'string' ? source.query : '',
    sources: pickArray(
      source.sources,
      SOURCE_OPTIONS.map((item) => item.value),
    ),
    statuses: pickArray(
      source.statuses,
      STATUS_OPTIONS.map((item) => item.value),
    ),
    tags: Array.isArray(source.tags)
      ? source.tags.filter((item): item is string => typeof item === 'string' && item.trim() !== '')
      : [],
    tagMode: pickEnum(source.tagMode, ['and', 'or'] as const, 'and'),
    addedPreset: pickEnum(
      source.addedPreset,
      ADDED_TIME_OPTIONS.map((item) => item.value),
      'all',
    ),
    addedFrom: toDayKey(source.addedFrom),
    addedTo: toDayKey(source.addedTo),
    sortKey: pickEnum(
      source.sortKey,
      SORT_OPTIONS.map((item) => item.value),
      'createdAt',
    ),
    sortOrder: pickEnum(source.sortOrder, ['asc', 'desc'] as const, 'desc'),
  }
}
