// frontend/src/utils/scrollFade.ts
// v-scroll-fade 指令：按滚动位置写 --scroll-fade-top / --scroll-fade-bottom，只在对应方向还有内容时淡边缘（配合 frontend/src/styles/global.css 的 .scroll-fade）。
// 注意：mask 会成为 fixed 后代的包含块，只加在纯列表/正文的滚动容器上，不要包 fixed 浮层。

import type { Directive } from 'vue'

/** 渐隐高度：比常规留白略大一点，肉眼能看出「下面还有」但不至于吃掉首行 */
const FADE_SIZE = 28

function sync(el: HTMLElement) {
  const maxScroll = el.scrollHeight - el.clientHeight
  const scrollable = maxScroll > 1
  const top = scrollable && el.scrollTop > 1 ? FADE_SIZE : 0
  const bottom = scrollable && el.scrollTop < maxScroll - 1 ? FADE_SIZE : 0
  el.style.setProperty('--scroll-fade-top', `${top}px`)
  el.style.setProperty('--scroll-fade-bottom', `${bottom}px`)
}

/** 每个元素一份清理函数（WeakMap 避免把闭包挂在 DOM 上） */
const cleanups = new WeakMap<HTMLElement, () => void>()

export const vScrollFade: Directive<HTMLElement> = {
  mounted(el) {
    let frame = 0
    const schedule = () => {
      if (frame) return
      frame = window.requestAnimationFrame(() => {
        frame = 0
        sync(el)
      })
    }

    el.addEventListener('scroll', schedule, { passive: true })

    // 容器尺寸变化（窗口缩放 / 侧栏折叠 / tab 从 display:none 变可见）
    const resizeObserver = new ResizeObserver(schedule)
    resizeObserver.observe(el)

    // 内容变化（搜索结果、候选分页、待办增删）—— scrollHeight 变了但容器尺寸没变，
    // ResizeObserver 不会触发，用 MutationObserver 兜住。
    const mutationObserver = new MutationObserver(schedule)
    mutationObserver.observe(el, { childList: true, subtree: true, characterData: true })

    // 图片加载完会改变内容高度（封面 data URL 是异步填进来的）
    el.addEventListener('load', schedule, true)
    schedule()

    cleanups.set(el, () => {
      if (frame) window.cancelAnimationFrame(frame)
      el.removeEventListener('scroll', schedule)
      el.removeEventListener('load', schedule, true)
      resizeObserver.disconnect()
      mutationObserver.disconnect()
    })
  },

  unmounted(el) {
    cleanups.get(el)?.()
    cleanups.delete(el)
  },
}
