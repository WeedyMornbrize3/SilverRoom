// frontend/src/composables/useResizeObserver.ts
// 监听元素尺寸变化（侧栏折叠/展开只改内容区宽度，单靠 window.resize 会漏）。
// 卸载时自动 disconnect；环境不支持 ResizeObserver 时 observe 是空操作。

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
