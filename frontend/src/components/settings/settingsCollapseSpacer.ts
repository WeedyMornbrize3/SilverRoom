// frontend/src/components/settings/settingsCollapseSpacer.ts
//
// 设置页折叠时的「临时底部占位」上下文（2026-12-23 用户反馈修复）：
//   设置页滚到底后点折叠，页面高度变矮，浏览器会把 scrollTop 夹紧回弹，
//   被点的卡片标题会一下滑走一段（实测约 375px）。
//
// 做法：SettingsPage 在卡片列表最底部放一个占位块，其高度 = 各已折叠卡片收起的高度之和；
// 折叠时占位块用同样的 300ms 缓动从 0 长到卡片内容高度、同时卡片内容从原高收到 0，
// 页面总高度保持不变 → scrollTop 不变、卡片停在原位。展开时占位块同步收回到 0。
//
// 值是响应式记录（sectionId → 占位高度 px），由 SettingsPage provide、SettingsSection inject。
import type { InjectionKey } from 'vue'

export type SettingsCollapseSpacerState = Record<string, number>

export const SETTINGS_COLLAPSE_SPACER_KEY: InjectionKey<SettingsCollapseSpacerState> = Symbol(
  'settings-collapse-spacer',
)
