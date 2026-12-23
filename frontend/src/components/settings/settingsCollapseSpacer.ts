// frontend/src/components/settings/settingsCollapseSpacer.ts
// 设置页折叠时的「临时底部占位」上下文：占位高度 = 各已折叠卡片收起的高度之和，折叠期间总高度不变。
// 值为响应式记录（sectionId → 占位高度 px），由 SettingsPage provide、SettingsSection inject。
import type { InjectionKey } from 'vue'

export type SettingsCollapseSpacerState = Record<string, number>

export const SETTINGS_COLLAPSE_SPACER_KEY: InjectionKey<SettingsCollapseSpacerState> = Symbol(
  'settings-collapse-spacer',
)
