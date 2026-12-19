// frontend/src/composables/useResizeObserver.ts
// 监听元素尺寸变化（2026-12-19 整理，替代各组件里手写的 ResizeObserver）。
//
// 为什么需要它：侧栏折叠/展开只改内容区宽度、不改窗口尺寸，单靠 window.resize 会漏；
// LibraryPage、StatsPage、SegmentedControl、TagWordCloud 四处各写了一份
// 「创建 → 判空 → observe → onUnmounted disconnect」，抽成 composable 后
// 组件只关心「尺寸变了要做什么」。
//
// 用法（在 setup 中调用）：
//   const resize = useResizeObserver(() => measure())
//   onMounted(() => resize.observe(elRef.value))
// 卸载时自动 disconnect；组件不需要自己管理 ResizeObserver 实例。
//
// 环境不支持 ResizeObserver 时 observe 是空操作（与原手写代码的 typeof 判空一致）。

import { onBeforeUnmount } from 'vue'

export interface ResizeObserverHandle {
  /** 开始监听一个元素；传 null/undefined 时忽略 */
  observe: (target: Element | null | undefined) => void
  /** 停止监听一个元素 */
  unobserve: (target: Element | null | undefined) => void
  /** 停止全部监听并释放实例 */
  disconnect: () => void
}

export function useResizeObserver(callback: ResizeObserverCallback): ResizeObserverHandle {
  let observer: ResizeObserver | null = null

  function ensureObserver(): ResizeObserver | null {
    if (observer) return observer
    if (typeof ResizeObserver === 'undefined') return null
    observer = new ResizeObserver((entries, obs) => callback(entries, obs))
    return observer
  }

  function observe(target: Element | null | undefined) {
    if (!target) return
    ensureObserver()?.observe(target)
  }

  function unobserve(target: Element | null | undefined) {
    if (target) observer?.unobserve(target)
  }

  function disconnect() {
    observer?.disconnect()
    observer = null
  }

  onBeforeUnmount(disconnect)

  return { observe, unobserve, disconnect }
}
