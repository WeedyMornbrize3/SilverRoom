// frontend/src/utils/motion.ts
//
// JS 驱动的动效（WAAPI 数字滚动 / 排名行入场）共用的「减弱动态效果」判断（TODO #92）。
// CSS 动画由 styles/global.css 的 @media (prefers-reduced-motion: reduce) 兜底；
// utils/ripple.ts 里有一份等价的私有判断（点击波纹），这里不动它，避免影响其他行为。
//
// 每次都重新读 matchMedia，而不是在模块加载时缓存：系统/自动化测试可能在页面
// 打开之后才切换偏好，下一次刷新时必须立刻生效（命中则直接落定，不播动画）。

/** 当前系统是否要求减弱动态效果 */
export function prefersReducedMotion(): boolean {
  return typeof window !== 'undefined' && typeof window.matchMedia === 'function'
    ? window.matchMedia('(prefers-reduced-motion: reduce)').matches
    : false
}
