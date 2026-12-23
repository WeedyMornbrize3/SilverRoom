// frontend/src/utils/motion.ts
// JS 驱动的动效（WAAPI 数字滚动 / 排名行入场）共用的「减弱动态效果」判断：每次调用重新读 matchMedia，不缓存。
// CSS 动画由 frontend/src/styles/global.css 的 @media (prefers-reduced-motion: reduce) 兜底；关联：frontend/src/components/stats/RollingNumber.vue、frontend/src/components/stats/WorkRankList.vue。

/** 当前系统是否要求减弱动态效果 */
export function prefersReducedMotion(): boolean {
  return typeof window !== 'undefined' && typeof window.matchMedia === 'function'
    ? window.matchMedia('(prefers-reduced-motion: reduce)').matches
    : false
}
