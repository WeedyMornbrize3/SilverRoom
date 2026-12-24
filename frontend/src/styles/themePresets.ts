// frontend/src/styles/themePresets.ts
// 四色主题清单：一套主题 = 主背景 / 次一级 / 再次一级 / 品牌色，其余 token 由 frontend/src/styles/theme.ts 计算，勿在此手写第二份颜色。
// 新增主题往 THEME_PRESETS 追加一项；自定义主题由设置页现调（存 frontend/src/stores/Theme.ts，不在此列表）；配色来源 colorhunt.co。

import { reactive } from 'vue'

/** 一套主题的四个基准色（其余颜色由 frontend/src/styles/theme.ts 推导） */
export interface ThemePalette {
  /** 主要背景色 */
  bgPrimary: string
  /** 次一级背景色 */
  bgSecondary: string
  /** 再次一级背景色 */
  bgTertiary: string
  /** 品牌色（最次一级） */
  brand: string
}

export interface ThemePreset {
  /** 稳定 id：写进 localStorage，改名不影响已保存的选择 */
  id: string
  /** 设置页显示的名字 */
  name: string
  /** 设置页的一句话说明 */
  description: string
  /** 浅色模式下的四色 */
  light: ThemePalette
  /** 深色模式下的四色 */
  dark: ThemePalette
}

const BUILTIN_THEME_PRESETS: ThemePreset[] = [
  {
    id: 'ember',
    name: '默认',
    description: '难道你们不觉得这很神圣吗',
    light: {
      bgPrimary: '#f2f1f6',
      bgSecondary: '#e6e5ee',
      bgTertiary: '#dad9e6',
      brand: '#6b728e',
    },
    dark: {
      bgPrimary: '#101418',
      bgSecondary: '#1b222a',
      bgTertiary: '#232c35',
      brand: '#2dd4bf',
    },
  },
]

// reactive：插件贡献的主题在运行期注册 / 回收时，设置页的主题列表能跟着更新
export const THEME_PRESETS: ThemePreset[] = reactive(BUILTIN_THEME_PRESETS.slice())

/** 注册一个主题预设（插件贡献主题时调用）；同 id 已存在则忽略 */
export function registerThemePreset(preset: ThemePreset): void {
  if (THEME_PRESETS.some((item) => item.id === preset.id)) return
  THEME_PRESETS.push(preset)
}

/** 按前缀回收主题预设（插件停用 / 卸载时回收 `${pluginId}:` 开头的主题） */
export function unregisterThemePresetsByPrefix(prefix: string): void {
  for (let index = THEME_PRESETS.length - 1; index >= 0; index -= 1) {
    if (THEME_PRESETS[index]!.id.startsWith(prefix)) THEME_PRESETS.splice(index, 1)
  }
}

export const DEFAULT_THEME_ID = 'nightfall'

/**
 * 「自定义」主题的固定 id：用户在设置页的四个圆盘上现调颜色时切到它。
 * 它**不在** THEME_PRESETS 里 —— 值由用户在 localStorage 里维护
 * （frontend/src/stores/Theme.ts 的 theme-custom），这里只负责把四色拼成同构的 ThemePreset，
 * 好让 frontend/src/styles/theme.ts 完全不用区分内置主题与自定义主题。
 */
export const CUSTOM_THEME_ID = 'custom'

/** 自定义主题在设置页显示的名字与说明 */
export const CUSTOM_THEME_NAME = '自定义'
export const CUSTOM_THEME_DESCRIPTION = '四个圆盘现调的四色，未保存前随明暗各自一套'

/**
 * 四色槽位的渲染顺序与文案 —— 设置页那四个圆盘按这个数组生成。
 *
 * 顺序沿用主题定义里的层级：主背景 → 次一级 → 再次一级 → 品牌色。
 * 改这里的顺序等于改设置页圆盘的顺序，其它代码不用动。
 */
export const THEME_PALETTE_SLOTS: readonly {
  key: keyof ThemePalette
  label: string
  hint: string
}[] = [
  { key: 'bgPrimary', label: '主背景', hint: '页面底色' },
  { key: 'bgSecondary', label: '次背景', hint: '卡片 / 浮层' },
  { key: 'bgTertiary', label: '控件底', hint: '输入框 / 悬停' },
  { key: 'brand', label: '品牌色', hint: '主按钮 / 选中 / 焦点环' },
]

/** 一套自定义主题：明暗各四个颜色（和内置主题的数据形状完全一致） */
export interface CustomThemePalette {
  light: ThemePalette
  dark: ThemePalette
}

/**
 * 把「用户现调的四色」拼成和内置主题同构的 ThemePreset。
 * 纯函数：不读 localStorage、不碰 DOM，store 只负责存取与校验。
 */
export function buildCustomPreset(palette: CustomThemePalette): ThemePreset {
  return {
    id: CUSTOM_THEME_ID,
    name: CUSTOM_THEME_NAME,
    description: CUSTOM_THEME_DESCRIPTION,
    light: palette.light,
    dark: palette.dark,
  }
}

/**
 * 按 id 取主题；未知 id（localStorage 里残留的失效 id / 拼错）回落到默认主题，
 * 保证任何情况下都能拿到一份可用的四色。
 * 注意：自定义主题不走这里（它的四色在 store 里），store 会先判断 id。
 */
export function getThemePreset(id?: string | null): ThemePreset {
  const found = THEME_PRESETS.find((preset) => preset.id === id)
  return found ?? THEME_PRESETS.find((preset) => preset.id === DEFAULT_THEME_ID) ?? THEME_PRESETS[0]
}
