// frontend/src/utils/ripple.ts
//
// 全局点击波纹（2026-12-17 用户第 4 条「波纹 btn 点击动画」+ 同日「stats 数据源下拉框
// 点击特效使用波纹状 参考 library」）。
//
// 做法：在 document 上捕获 pointerdown，点在 `.n-button` 或 `[data-ripple]` 容器上的
// 左键点击，都往宿主元素里注入一颗 `.sr-ripple`（从指针位置向外扩散的圆）。
//   · .n-button / .n-base-selection / 日期选择器触发框 → 普通品牌色波纹（600ms，与按钮同款）；
//   · [data-ripple="wave"] → `.sr-ripple--wave` 径向渐变水纹（800ms，参考 library 的 .lib-ripple）。
// 样式与按压缩放写在 styles/global.css 里（类名 .sr-ripple）。
//
// 为什么不改每个组件模板：全站有上百颗 n-button（含 n-button 渲染的菜单项 / 弹窗按钮），
// 全局监听一处搞定，新增按钮自动获得效果。
//
// ⚠️ 用户要求「其他点击特效如 naive ui 使用的扩散光标移除」：
//   naive 自带的 `.n-base-wave` 已在 global.css 里 display:none，避免出现两层波纹。
// ⚠️ 尊重 prefers-reduced-motion：减弱动态效果时完全不注入。

const RIPPLE_CLASS = 'sr-ripple'

function prefersReducedMotion(): boolean {
  return typeof window !== 'undefined' && typeof window.matchMedia === 'function'
    ? window.matchMedia('(prefers-reduced-motion: reduce)').matches
    : false
}

/** 安装全局按钮波纹；重复调用只装一次 */
export function installButtonRipple(): void {
  if (typeof document === 'undefined') return
  if ((window as unknown as { __srRippleInstalled?: boolean }).__srRippleInstalled) return
  ;(window as unknown as { __srRippleInstalled?: boolean }).__srRippleInstalled = true

  document.addEventListener(
    'pointerdown',
    (event) => {
      if (event.button !== 0) return
      if (prefersReducedMotion()) return
      const target = event.target as Element | null
      if (!target || typeof target.closest !== 'function') return

      // .n-button：普通按钮波纹；[data-ripple]：任意可点容器（如 stats 数据源下拉框，
      // 2026-12-17 用户「stats 数据源下拉框点击特效使用波纹状 参考 library」）
      // 下拉框（.n-base-selection）、日期选择器触发框（.n-date-picker .n-input）与所有下拉触发器
      // [data-dropdown-trigger] 也走同一套点击波纹
      // （2026-12-17「下拉框 点击样式仿照btn」+ 2026-12-19「所有下拉框与 stats 对齐」）
      const host = target.closest(
        '.n-button, .n-base-selection, .n-date-picker .n-input, [data-ripple], [data-dropdown-trigger]',
      ) as HTMLElement | null
      if (!host) return
      const wave = host.dataset.ripple === 'wave'
      if (
        host.classList.contains('n-button--disabled') ||
        host.classList.contains('n-base-selection--disabled') ||
        host.classList.contains('n-input--disabled') ||
        host.closest('.n-date-picker--disabled') !== null ||
        host.getAttribute('aria-disabled') === 'true' ||
        (host as HTMLButtonElement).disabled ||
        host.querySelector('.n-base-selection--disabled')
      ) {
        return
      }

      // 连点时清掉上一颗还没散完的波纹，避免叠成一团
      host.querySelectorAll(`.${RIPPLE_CLASS}`).forEach((node) => node.remove())

      const rect = host.getBoundingClientRect()
      if (!rect.width || !rect.height) return
      const x = event.clientX - rect.left
      const y = event.clientY - rect.top
      // 按钮：半径 = 到四个角里最远的那个距离（铺满整颗按钮）；
      // 水纹（参考 library .lib-ripple）：直径 = 对角线 × 2，与 library 卡片水纹同口径
      const radius = wave
        ? Math.hypot(rect.width, rect.height)
        : Math.max(
            Math.hypot(x, y),
            Math.hypot(rect.width - x, y),
            Math.hypot(x, rect.height - y),
            Math.hypot(rect.width - x, rect.height - y),
          )

      const ripple = document.createElement('span')
      ripple.className = wave ? `${RIPPLE_CLASS} ${RIPPLE_CLASS}--wave` : RIPPLE_CLASS
      ripple.setAttribute('aria-hidden', 'true')
      ripple.style.width = `${radius * 2}px`
      ripple.style.height = `${radius * 2}px`
      ripple.style.left = `${x}px`
      ripple.style.top = `${y}px`
      host.appendChild(ripple)

      let removed = false
      const remove = () => {
        if (removed) return
        removed = true
        ripple.remove()
      }
      ripple.addEventListener('animationend', remove, { once: true })
      // 兜底：prefers-reduced-motion 在运行中切换 / 动画被浏览器吞掉时也要清理
      window.setTimeout(remove, 1000)
    },
    true,
  )
}
