// frontend/src/stores/App.ts
// 应用级偏好（非主题、非侧边栏）：窗口与壳层行为。
// 目前有「标题栏关闭按钮的行为」「标签显示数量」，
// 未来同类偏好也放这里。
import { defineStore } from 'pinia'
import { ref, watch } from 'vue'
import {
  readStorageJson,
  readStorageString,
  writeStorageJson,
  writeStorageString,
} from '../utils/storage'

/**
 * 关闭按钮（标题栏 X）的行为：
 *   ask    每次询问：弹出浮层让用户选
 *   hide   隐藏到系统托盘（窗口完全不可见，靠托盘图标唤回）
 *   close  退出程序
 *
 * 注：刻意不提供「最小化到任务栏」——标题栏左侧已有独立的最小化按钮，
 * 放在关闭行为里属于重复入口，且会让「关闭」这个决定变得含糊。
 */
export type CloseAction = 'ask' | 'hide' | 'close'

export const CLOSE_ACTION_OPTIONS: { value: CloseAction; label: string; description: string }[] = [
  { value: 'ask', label: '每次询问', description: '弹出选择：隐藏到托盘 / 退出程序' },
  { value: 'hide', label: '隐藏到托盘', description: '窗口完全隐藏，点托盘图标唤回' },
  { value: 'close', label: '退出程序', description: '直接退出程序' },
]

const STORAGE_KEY = 'close-action'
const VALID: CloseAction[] = ['ask', 'hide', 'close']

/**
 * 作品标签的显示数量上限（只影响 DLsite 解析出来的 tags 显示多少，
 * 用户自己加的标签始终全部显示）。值落在 [TAG_LIMIT_MIN, TAG_LIMIT_MAX]。
 */
export const TAG_LIMIT_MIN = 4
export const TAG_LIMIT_MAX = 64
export const TAG_LIMIT_DEFAULT = 24
const TAG_LIMIT_KEY = 'tag-limit'

function clampTagLimit(value: number): number {
  if (!Number.isFinite(value)) return TAG_LIMIT_DEFAULT
  return Math.min(TAG_LIMIT_MAX, Math.max(TAG_LIMIT_MIN, Math.round(value)))
}

/**
 * 作品页（/works）左右两侧的留白宽度（px）。
 *
 * ⚠️ 2026-12-02 起**不再参与布局**：用户要求「work界面全屏显示 不在外套容器」，
 * /works 那两层嵌套 n-split 与 WorksSplitBar 一起删掉了，内容直接铺满可用宽度。
 * 这里保留这几个字段只为了两件事：
 *   1. 老 localStorage 里的 `works-split` 能正常读回、不报错（读到也只是存着）；
 *   2. 万一以后要在 /works 里恢复"可拖留白"，store 这一半不用重写。
 */
export type WorksSplitSide = 'left' | 'right'

const WORKS_SPLIT_KEY = 'works-split'
const WORKS_SPLIT_LIMIT = 720

function clampWorksSplit(value: unknown): number {
  const n = Number(value)
  if (!Number.isFinite(n) || n <= 0) return 0
  return Math.min(WORKS_SPLIT_LIMIT, Math.round(n))
}

export const useAppStore = defineStore('app', () => {
  const closeAction = ref<CloseAction>('ask')
  const tagLimit = ref(TAG_LIMIT_DEFAULT)
  /** 作品页左侧留白（px；2026-12-02 起不参与布局，仅保留读写接口） */
  const worksSplitLeft = ref(0)
  /** 作品页右侧留白（px；同上） */
  const worksSplitRight = ref(0)

  function setCloseAction(value: CloseAction) {
    closeAction.value = value
    writeStorageString(STORAGE_KEY, value)
  }

  function setTagLimit(value: number) {
    tagLimit.value = clampTagLimit(value)
  }

  /** 设置作品页某一侧的留白宽度（px；越小越好，别吃满整页） */
  function setWorksSplit(side: WorksSplitSide, value: number) {
    if (side === 'left') worksSplitLeft.value = clampWorksSplit(value)
    else worksSplitRight.value = clampWorksSplit(value)
  }

  /** 双侧一起写（恢复默认时用） */
  function resetWorksSplit() {
    worksSplitLeft.value = 0
    worksSplitRight.value = 0
  }

  /** 从 localStorage 恢复；值非法时回到默认（ask） */
  function restoreState() {
    const saved = readStorageString(STORAGE_KEY, '') as CloseAction | ''
    closeAction.value = saved && VALID.includes(saved) ? saved : 'ask'

    const savedTagLimit = Number(readStorageString(TAG_LIMIT_KEY, ''))
    tagLimit.value = clampTagLimit(savedTagLimit || TAG_LIMIT_DEFAULT)

    const split = readStorageJson<{ left?: unknown; right?: unknown }>(
      WORKS_SPLIT_KEY,
      {},
      (value) =>
        value && typeof value === 'object' ? (value as { left?: unknown; right?: unknown }) : undefined,
    )
    worksSplitLeft.value = clampWorksSplit(split.left)
    worksSplitRight.value = clampWorksSplit(split.right)
  }

  // 兜底：任何路径改了它都落盘，避免只在 setter 里持久化被绕过
  watch(closeAction, (v) => writeStorageString(STORAGE_KEY, v))
  watch(tagLimit, (v) => writeStorageString(TAG_LIMIT_KEY, String(v)))
  watch([worksSplitLeft, worksSplitRight], () =>
    writeStorageJson(WORKS_SPLIT_KEY, { left: worksSplitLeft.value, right: worksSplitRight.value }),
  )

  return {
    closeAction,
    setCloseAction,
    tagLimit,
    setTagLimit,
    // 作品页左右留白（Split 条拖出来的）
    worksSplitLeft,
    worksSplitRight,
    setWorksSplit,
    resetWorksSplit,
    restoreState,
  }
})
