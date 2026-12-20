// src/stores/Theme.ts
import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import type { ThemePalette, ThemePreset } from '../styles/themePresets'
import {
  CUSTOM_THEME_ID,
  CUSTOM_THEME_DESCRIPTION,
  DEFAULT_THEME_ID,
  THEME_PRESETS,
  buildCustomPreset,
  getThemePreset,
  type CustomThemePalette,
} from '../styles/themePresets'
import { applyThemeVars } from '../styles/theme'
import { normalizeHex } from '../utils/color'
import { readStorageJson, readStorageString, writeStorageJson, writeStorageString } from '../utils/storage'
import { settingsApi } from '../services/settingsService'

export type ThemeMode = 'light' | 'dark' | 'system'
/** 四色的四个槽位（与 ThemePalette 的字段一一对应） */
export type PaletteKey = keyof ThemePalette

/** 用户命名保存的一套自定义主题（明暗各一套四色，#62） */
export interface CustomTheme extends CustomThemePalette {
  id: string
  name: string
  description?: string
}

const MEDIA_QUERY = '(prefers-color-scheme: dark)'
/** localStorage 缓存键（fast boot；数据库 app_settings 的 ui.theme 才是权威存储） */
const MODE_KEY = 'theme-mode'
const PRESET_KEY = 'theme-id'
const CUSTOM_KEY = 'theme-custom'
const CUSTOM_THEMES_KEY = 'theme-custom-themes'
/** SQLite app_settings 里的主题配置键 */
const SETTINGS_KEY = 'ui.theme'

/**
 * 把任意存下来的东西收敛成一套合法的四色。
 * 用户可能在 DevTools 里改坏了 localStorage / 数据库里是旧版本 —— 缺哪个槽位就用
 * fallback 里同名的那个补上，绝不让半套颜色进到 theme.ts 的对比度计算里。
 */
function sanitizePalette(raw: unknown, fallback: ThemePalette): ThemePalette {
  const source = (raw ?? {}) as Partial<Record<PaletteKey, unknown>>
  const pick = (key: PaletteKey): string =>
    normalizeHex(typeof source[key] === 'string' ? (source[key] as string) : null) ?? fallback[key]
  return {
    bgPrimary: pick('bgPrimary'),
    bgSecondary: pick('bgSecondary'),
    bgTertiary: pick('bgTertiary'),
    brand: pick('brand'),
  }
}

/** 读一份自定义四色；缺项用内置默认主题的四色补（保证任何情况下都能渲染） */
function readCustomPalette(): CustomThemePalette {
  const base = getThemePreset(DEFAULT_THEME_ID)
  const raw = readStorageJson<Partial<Record<'light' | 'dark', unknown>>>(
    CUSTOM_KEY,
    {},
    (value) =>
      value && typeof value === 'object' ? (value as Partial<Record<'light' | 'dark', unknown>>) : undefined,
  )
  return {
    light: sanitizePalette(raw.light, base.light),
    dark: sanitizePalette(raw.dark, base.dark),
  }
}

/** 收敛任意外部数据（localStorage / 数据库）里的一组命名自定义主题 */
function normalizeCustomThemes(raw: unknown): CustomTheme[] {
  if (!Array.isArray(raw)) return []
  const base = getThemePreset(DEFAULT_THEME_ID)
  const seen = new Set<string>()
  const out: CustomTheme[] = []
  for (const item of raw) {
    if (!item || typeof item !== 'object') continue
    const obj = item as Record<string, unknown>
    const id = typeof obj.id === 'string' ? obj.id.trim() : ''
    const name = typeof obj.name === 'string' ? obj.name.trim() : ''
    if (!id || !name || id === CUSTOM_THEME_ID || seen.has(id)) continue
    seen.add(id)
    out.push({
      id,
      name,
      description:
        typeof obj.description === 'string' && obj.description.trim()
          ? obj.description.trim()
          : '用户保存的自定义主题',
      light: sanitizePalette(obj.light, base.light),
      dark: sanitizePalette(obj.dark, base.dark),
    })
  }
  return out
}

function readCustomThemes(): CustomTheme[] {
  const raw = readStorageJson<unknown>(CUSTOM_THEMES_KEY, [], (value) =>
    Array.isArray(value) ? value : undefined,
  )
  return normalizeCustomThemes(raw)
}

/** 把主题 id 收敛成合法值（内置 id / 临时自定义 'custom' / 已保存的命名主题 id） */
function sanitizeThemeId(id: string | null | undefined, themes: CustomTheme[]): string {
  const raw = (id ?? '').trim()
  if (!raw) return getThemePreset(null).id
  if (raw === CUSTOM_THEME_ID) return CUSTOM_THEME_ID
  if (themes.some((theme) => theme.id === raw)) return raw
  if (THEME_PRESETS.some((preset) => preset.id === raw)) return raw
  return getThemePreset(raw).id
}

export const useThemeStore = defineStore('theme', () => {
  // ===== State =====
  const mode = ref<ThemeMode>('system') // 当前模式：light / dark / system
  /** 当前四色主题 id：内置主题 id / 'custom'（临时自定义）/ 已保存命名主题 id */
  const themeId = ref(getThemePreset(null).id)
  /** 当前自定义主题的四色（明暗各一套；与内置主题互不影响） */
  const customPalette = ref<CustomThemePalette>(readCustomPalette())
  /** 用户命名保存的自定义主题列表（#62，进主题下拉框） */
  const customThemes = ref<CustomTheme[]>(readCustomThemes())
  /**
   * 系统偏好是否深色。
   * 必须放进 ref 而不是在 computed 里直接读 matchMedia：
   * computed 只跟踪响应式依赖，matchMedia.matches 不是响应式的，
   * 系统切换后 effectiveTheme 不会重算 —— naive-ui 的主题也就不会跟着换。
   */
  const systemDark = ref(typeof window !== 'undefined' && window.matchMedia(MEDIA_QUERY).matches)

  // ===== Getters =====
  // 实际生效的主题（考虑系统偏好）
  const effectiveTheme = computed<'light' | 'dark'>(() => {
    if (mode.value === 'system') return systemDark.value ? 'dark' : 'light'
    return mode.value
  })

  // 是否为深色模式
  const isDark = computed(() => effectiveTheme.value === 'dark')

  /** 当前是否选中了某个已保存的命名自定义主题 */
  const customThemeById = computed<CustomTheme | null>(
    () => customThemes.value.find((theme) => theme.id === themeId.value) ?? null,
  )

  /** 是不是自定义主题（含临时自定义 'custom' 与命名保存的）——决定圆盘四象限是否可调色 */
  const isCustom = computed(() => themeId.value === CUSTOM_THEME_ID || Boolean(customThemeById.value))
  const isNamedCustom = computed(() => Boolean(customThemeById.value))

  // 当前四色主题（内置 / 自定义 / 命名自定义拼成同构对象；设置页与 App 都读它）
  const activePreset = computed<ThemePreset>(() => {
    if (themeId.value === CUSTOM_THEME_ID) return buildCustomPreset(customPalette.value)
    const named = customThemeById.value
    if (named) {
      return {
        id: named.id,
        name: named.name,
        description: named.description ?? CUSTOM_THEME_DESCRIPTION,
        light: named.light,
        dark: named.dark,
      }
    }
    return getThemePreset(themeId.value)
  })

  /** 当前明暗下正在生效的那四个颜色（设置页四个圆盘直接绑它） */
  const activePalette = computed<ThemePalette>(() => activePreset.value[effectiveTheme.value])

  /**
   * 主题签名：明暗 + 主题 id + 当前四色。
   *
   * 为什么不能只看 id：自定义主题的 id 一直是 'custom'，用户拖动色盘时 id 不变，
   * 只监听 `effectiveTheme:themeId` 的话 naive 主题与图表都不会重算（换肤只生效一半）。
   * 把当前四色捏进签名里，任何一次取色都会让依赖它的 watch/computed 重跑。
   */
  const themeSignature = computed(() => {
    const p = activePalette.value
    return `${effectiveTheme.value}:${themeId.value}:${p.bgPrimary}${p.bgSecondary}${p.bgTertiary}${p.brand}`
  })

  // ===== 持久化（#62：SQLite app_settings 为权威，localStorage 做启动缓存）=====
  let saveTimer: ReturnType<typeof setTimeout> | undefined

  function snapshot(): string {
    return JSON.stringify({
      mode: mode.value,
      themeId: themeId.value,
      custom: customPalette.value,
      customThemes: customThemes.value,
    })
  }

  function writeCache() {
    writeStorageString(MODE_KEY, mode.value)
    writeStorageString(PRESET_KEY, themeId.value)
    writeStorageJson(CUSTOM_KEY, customPalette.value)
    writeStorageJson(CUSTOM_THEMES_KEY, customThemes.value)
  }

  /** 写入数据库（合并 250ms 内的连续取色操作）；localStorage 缓存立即更新 */
  function persist() {
    writeCache()
    if (saveTimer) clearTimeout(saveTimer)
    saveTimer = setTimeout(() => {
      saveTimer = undefined
      void settingsApi.set(SETTINGS_KEY, snapshot()).catch(() => {
        // 写库失败不影响当前界面使用，下次改动会再试
      })
    }, 250)
  }

  /** 立即写库（首次启动迁移旧配置时用） */
  function persistNow() {
    writeCache()
    void settingsApi.set(SETTINGS_KEY, snapshot()).catch(() => {})
  }

  // ===== Actions =====
  /**
   * 把「当前四色主题 + 当前明暗」写进 <html> 的 CSS 变量。
   * naive-ui 的 themeOverrides 随后从这些变量里读色值，所以必须在本函数之后同步。
   */
  const applyTheme = () => {
    applyThemeVars(activePreset.value, effectiveTheme.value)
  }

  // 设置主题模式
  const setMode = (newMode: ThemeMode) => {
    mode.value = newMode
    applyTheme()
    persist()
  }

  /** 换一套四色主题（内置 id / 'custom' / 已保存命名主题 id） */
  const setThemeId = (id: string) => {
    const next = sanitizeThemeId(id, customThemes.value)
    const named = customThemes.value.find((theme) => theme.id === next)
    if (named) {
      customPalette.value = { light: { ...named.light }, dark: { ...named.dark } }
    }
    if (next === themeId.value) return
    themeId.value = next
    applyTheme()
    persist()
  }

  /**
   * 改自定义四色里的某一个槽位（当前明暗那一套）。
   *
   * 用户 2026-11-28：「主题配色由四色选择改为四色圆盘显示四种颜色，并提供自定义 rgb 选色」。
   * 所以点开任一圆盘调色即进入自定义主题：先把当前生效的四色**整份抄成底板**
   * （否则一调色就会从内置主题跳到一份过期/默认的自定义配色，观感很突兀），再改那一个槽位。
   * 颜色非法（null / 半截输入）直接忽略，保持原值。
   * 若当前是已保存的命名自定义主题，则直接改这套主题并持久化（#62）。
   */
  const setCustomColor = (key: PaletteKey, value: string | null) => {
    const normalized = normalizeHex(value)
    if (!normalized) return
    const scheme = effectiveTheme.value
    const named = customThemeById.value

    if (named) {
      const current = named[scheme]
      if (current[key] === normalized) return
      const nextTheme: CustomTheme = {
        ...named,
        [scheme]: { ...current, [key]: normalized },
      }
      customThemes.value = customThemes.value.map((theme) =>
        theme.id === named.id ? nextTheme : theme,
      )
      customPalette.value = {
        light: { ...nextTheme.light },
        dark: { ...nextTheme.dark },
      }
      applyTheme()
      persist()
      return
    }

    // 首次进入自定义（或从内置主题转过来）：以"当前看到的四色"为底板
    if (themeId.value !== CUSTOM_THEME_ID) {
      const seed = getThemePreset(themeId.value)
      customPalette.value = { light: { ...seed.light }, dark: { ...seed.dark } }
      themeId.value = CUSTOM_THEME_ID
    }

    const current = customPalette.value[scheme]
    if (current[key] !== normalized) {
      customPalette.value = {
        ...customPalette.value,
        [scheme]: { ...current, [key]: normalized },
      }
    }
    applyTheme()
    persist()
  }

  /** 「恢复默认」：把当前明暗下的自定义四色退回内置默认主题的那一套 */
  const resetCustomColors = () => {
    const base = getThemePreset(DEFAULT_THEME_ID)
    const scheme = effectiveTheme.value
    const named = customThemeById.value
    if (named) {
      const nextTheme: CustomTheme = {
        ...named,
        [scheme]: { ...base[scheme] },
      }
      customThemes.value = customThemes.value.map((theme) =>
        theme.id === named.id ? nextTheme : theme,
      )
      customPalette.value = { light: { ...nextTheme.light }, dark: { ...nextTheme.dark } }
      applyTheme()
      persist()
      return
    }
    customPalette.value = {
      ...customPalette.value,
      [scheme]: { ...base[scheme] },
    }
    if (themeId.value === CUSTOM_THEME_ID) applyTheme()
    persist()
  }

  /**
   * 把当前自定义四色保存成一套命名主题（#62 用户口径：「同时支持命名 加进下拉框」）。
   * 保存后自动选中这套主题；空名字用「自定义主题 N」兜底。
   */
  const saveCustomTheme = (name: string): string => {
    const trimmed = name.trim()
    const id = `custom-${Date.now().toString(36)}-${customThemes.value.length + 1}`
    const theme: CustomTheme = {
      id,
      name: trimmed || `自定义主题 ${customThemes.value.length + 1}`,
      description: '用户保存的自定义主题',
      light: { ...customPalette.value.light },
      dark: { ...customPalette.value.dark },
    }
    customThemes.value = [...customThemes.value, theme]
    themeId.value = id
    customPalette.value = { light: { ...theme.light }, dark: { ...theme.dark } }
    applyTheme()
    persist()
    return id
  }

  /** 删除一套命名自定义主题（当前正在用它则回到默认主题） */
  const deleteCustomTheme = (id: string) => {
    const next = customThemes.value.filter((theme) => theme.id !== id)
    if (next.length === customThemes.value.length) return
    customThemes.value = next
    if (themeId.value === id) {
      themeId.value = getThemePreset(DEFAULT_THEME_ID).id
      applyTheme()
    }
    persist()
  }

  // 切换深色/浅色（在 light 和 dark 之间切换，忽略 system）
  const toggleTheme = () => {
    if (mode.value === 'dark') {
      setMode('light')
    } else if (mode.value === 'light') {
      setMode('dark')
    } else {
      // 如果在 system 模式，根据当前生效的主题切换
      setMode(effectiveTheme.value === 'dark' ? 'light' : 'dark')
    }
  }

  // 恢复启动缓存（localStorage）：先让首屏立刻有正确的主题，随后再由数据库同步覆盖
  const restoreState = () => {
    const savedMode = readStorageString(MODE_KEY, '') as ThemeMode | ''
    if (savedMode && ['light', 'dark', 'system'].includes(savedMode)) {
      mode.value = savedMode
    } else {
      mode.value = 'system'
    }
    customThemes.value = readCustomThemes()
    customPalette.value = readCustomPalette()
    const savedId = readStorageString(PRESET_KEY, '') || null
    themeId.value = sanitizeThemeId(savedId, customThemes.value)
    const named = customThemes.value.find((theme) => theme.id === themeId.value)
    if (named) {
      customPalette.value = { light: { ...named.light }, dark: { ...named.dark } }
    }
    systemDark.value = window.matchMedia(MEDIA_QUERY).matches
    applyTheme()
  }

  /**
   * 从数据库（app_settings.ui.theme）同步主题配置（#62）。
   *   · 数据库还没有记录（升级首启）：把当前 localStorage 里的旧配置迁移进数据库；
   *   · 有记录：以数据库为权威覆盖内存 + 回写 localStorage 缓存。
   */
  const syncFromDb = async () => {
    try {
      const raw = await settingsApi.get(SETTINGS_KEY)
      if (!raw.trim()) {
        persistNow()
        return
      }
      const parsed = JSON.parse(raw) as {
        mode?: unknown
        themeId?: unknown
        custom?: unknown
        customThemes?: unknown
      }
      if (parsed.mode === 'light' || parsed.mode === 'dark' || parsed.mode === 'system') {
        mode.value = parsed.mode
      }
      const themes = normalizeCustomThemes(parsed.customThemes)
      customThemes.value = themes
      if (parsed.custom && typeof parsed.custom === 'object') {
        const custom = parsed.custom as Partial<Record<'light' | 'dark', unknown>>
        const base = getThemePreset(DEFAULT_THEME_ID)
        customPalette.value = {
          light: sanitizePalette(custom.light, base.light),
          dark: sanitizePalette(custom.dark, base.dark),
        }
      }
      const requested = typeof parsed.themeId === 'string' ? parsed.themeId : themeId.value
      themeId.value = sanitizeThemeId(requested, themes)
      const named = themes.find((theme) => theme.id === themeId.value)
      if (named) {
        customPalette.value = { light: { ...named.light }, dark: { ...named.dark } }
      }
      systemDark.value = window.matchMedia(MEDIA_QUERY).matches
      applyTheme()
      writeCache()
    } catch {
      // 数据库不可用 / 数据损坏：保持启动缓存里的主题，不打断界面
    }
  }

  // ===== 监听系统主题变化 =====
  const setupSystemListener = () => {
    const mediaQuery = window.matchMedia(MEDIA_QUERY)
    const handler = (event: MediaQueryListEvent) => {
      systemDark.value = event.matches
      if (mode.value === 'system') applyTheme()
    }
    mediaQuery.addEventListener('change', handler)
    return () => mediaQuery.removeEventListener('change', handler)
  }

  return {
    // State
    mode,
    themeId,
    customPalette,
    customThemes,
    // Getters
    effectiveTheme,
    isDark,
    isCustom,
    isNamedCustom,
    customThemeById,
    activePreset,
    activePalette,
    themeSignature,
    // Actions
    setMode,
    setThemeId,
    setCustomColor,
    resetCustomColors,
    saveCustomTheme,
    deleteCustomTheme,
    toggleTheme,
    restoreState,
    syncFromDb,
    setupSystemListener,
    applyTheme,
  }
})
