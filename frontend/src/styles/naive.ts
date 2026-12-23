// frontend/src/styles/naive.ts
// naive-ui 全局配置：响应式 ConfigProvider props（主题/主题覆盖/中文文案）与脱离组件树的 message 实例。
// 注意：两处共用同一个 naiveConfig 对象，避免树内组件与 discrete toast 配置分叉；主题覆盖由 frontend/src/styles/naiveTheme.ts 生成。
import { createDiscreteApi, darkTheme, dateZhCN, zhCN, type GlobalTheme, type GlobalThemeOverrides } from 'naive-ui'
import { reactive } from 'vue'
import { buildThemeOverrides, readDesignTokens } from './naiveTheme'

/** 全局中文文案（naive 默认英文） */
export const naiveLocale = zhCN
export const naiveDateLocale = dateZhCN

export const naiveConfig = reactive<{
  theme: GlobalTheme | null
  themeOverrides: GlobalThemeOverrides
}>({
  theme: null,
  themeOverrides: {},
})

/**
 * 主题变化时重新读一遍 token 并更新 naive 配置。
 * 必须在 `data-theme` 已写到 <html> 之后调用（frontend/src/App.vue 用 flush: 'post' 保证）。
 */
export function syncNaiveTheme(isDark: boolean): void {
  if (typeof document === 'undefined') return
  naiveConfig.theme = isDark ? darkTheme : null
  naiveConfig.themeOverrides = buildThemeOverrides(readDesignTokens())
}

const discrete = createDiscreteApi(['message', 'notification'], {
  configProviderProps: naiveConfig,
  messageProviderProps: {
    placement: 'top',
    max: 3,
    duration: 3000,
    keepAliveOnHover: true,
    closable: false,
  },
})

/** 全局一次性反馈（入口是 frontend/src/utils/toast.ts，业务代码不要直接用） */
export const message = discrete.message
/** 保留给以后确实需要「通知卡片」的场合；目前没有调用点 */
export const notification = discrete.notification
