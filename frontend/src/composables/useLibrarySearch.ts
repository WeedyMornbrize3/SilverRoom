// frontend/src/composables/useLibrarySearch.ts
// 库内搜索框的输入值 / 防抖提交 / 与已应用条件双向同步（2026-12-19 从 LibraryPage 抽出）。
//
// 口径（2026-12-18 用户）：
//   · 连续打字时网格不跟着每个字符跳 —— 停手 1500ms 后自动生效；
//   · 回车 / 点清除按钮立即生效；
//   · 从抽屉里「应用 / 清除全部」改了已生效条件后，输入框要跟回来（反向 watch）。
import { onUnmounted, ref, watch, type Ref } from 'vue'
import type { LibraryFilterState } from './useLibraryFilter'

/** 停止输入后自动提交的延迟（ms） */
export const SEARCH_DEBOUNCE_MS = 1500

export interface LibrarySearchHandle {
  /** 输入框的实时值（v-model 绑到 LibraryToolbar） */
  searchText: Ref<string>
  /** 立即提交当前输入（回车 / 清空 / 防抖到点） */
  submitSearch: () => void
}

export function useLibrarySearch(
  applied: LibraryFilterState,
  setQuery: (query: string) => void,
): LibrarySearchHandle {
  const searchText = ref(applied.query)
  /** 搜索防抖计时器；回车/清空时先清掉它，避免 1.5 秒后又提交一次旧词 */
  let debounceTimer: ReturnType<typeof setTimeout> | undefined
  /** 上一次真正提交的词：避免「提交后同步输入框」再次触发防抖提交同一句 */
  let lastSubmittedQuery = applied.query

  function submitSearch() {
    if (debounceTimer !== undefined) {
      clearTimeout(debounceTimer)
      debounceTimer = undefined
    }
    setQuery(searchText.value)
    lastSubmittedQuery = applied.query
    // 提交后立刻同步一次：setQuery 会 trim，输入框里的前后空格顺手削掉
    searchText.value = applied.query
  }

  /**
   * 输入停止 1500ms 后自动提交（2026-12-18 用户「改为停止输入后1.5秒」）。
   * 这里只监听**输入框自己的值**，不监听 applied.query —— 后者被提交/抽屉/清空改回时
   * 已由下面的反向 watch 同步，再走一次防抖只会制造一次多余的提交。
   */
  watch(searchText, (value) => {
    if (debounceTimer !== undefined) clearTimeout(debounceTimer)
    // 清空立即生效（点 ✕ 走 @clear；键盘删空走这里），不等 1.5 秒
    if (!value.trim()) {
      submitSearch()
      return
    }
    debounceTimer = setTimeout(() => {
      debounceTimer = undefined
      if (searchText.value === value && value.trim() !== lastSubmittedQuery) submitSearch()
    }, SEARCH_DEBOUNCE_MS)
  })

  onUnmounted(() => {
    if (debounceTimer !== undefined) clearTimeout(debounceTimer)
  })

  /**
   * 抽屉里改了条件（含「清除全部」把搜索词清掉）之后，把搜索框的值跟回来。
   * 不做这一步的话：用户在抽屉点「清除全部」，条件确实全清了，但工具条搜索框里
   * 还留着刚才的词 —— 界面自相矛盾。
   */
  watch(
    () => applied.query,
    (value) => {
      if (searchText.value !== value) searchText.value = value
    },
  )

  return { searchText, submitSearch }
}
