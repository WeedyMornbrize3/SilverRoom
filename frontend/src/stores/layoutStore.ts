// frontend/src/stores/layoutStore.ts
// 界面布局偏好：侧栏导航、作品 tab、设置分组、首页组件的顺序与显隐 / 尺寸，整份存 app_settings 的 ui.layout。

import { defineStore } from 'pinia'
import { computed, reactive, ref } from 'vue'
import { settingsApi } from '../services/settingsService'
import { getHomeWidgets, getPages, getSettingsSections, getWorkTabs } from '../extensions/registry'
import { toastError } from '../utils/toast'
import { logError } from '../utils/log'

/** 可排序 / 显隐的分组建模：nav 侧栏、workTabs 作品 tab、settings 设置分组 */
export type LayoutKind = 'nav' | 'workTabs' | 'settings'

/** 一组顺序 + 隐藏清单 */
export interface OrderLayout {
  order: string[]
  hidden: string[]
}

/** 首页组件布局项：w 占 1 或 2 列，h 占多少行（行高单位） */
export interface HomeWidgetLayout {
  id: string
  w: number
  h: number
}

/** 首页组件布局：可见组件（含尺寸）+ 已隐藏组件 */
export interface HomeLayout {
  widgets: HomeWidgetLayout[]
  hidden: string[]
}

export interface UiLayout {
  nav: OrderLayout
  workTabs: OrderLayout
  settings: OrderLayout
  home: HomeLayout
}

const LAYOUT_KEY = 'ui.layout'

/** 首页组件允许的列数与行数范围 */
export const HOME_WIDGET_MIN_H = 1
export const HOME_WIDGET_MAX_H = 4

function defaultIds(kind: LayoutKind): string[] {
  if (kind === 'nav') return getPages().filter((p) => p.nav !== 'hidden').map((p) => p.id)
  if (kind === 'workTabs') return getWorkTabs().map((t) => t.id)
  return getSettingsSections().map((s) => s.id)
}

function defaultLayout(): UiLayout {
  const homeWidgets = getHomeWidgets()
  return {
    nav: { order: defaultIds('nav'), hidden: [] },
    workTabs: { order: defaultIds('workTabs'), hidden: [] },
    settings: { order: defaultIds('settings'), hidden: [] },
    home: {
      widgets: homeWidgets.map((w) => ({ id: w.id, w: w.defaultSize.w, h: w.defaultSize.h })),
      hidden: [],
    },
  }
}

/** 把保存过的顺序与当前注册表对齐：补上新注册的 id、保留暂时不存在的 id（插件停用时的偏好） */
function normalizeGroup(
  kind: LayoutKind,
  saved: Partial<OrderLayout> | undefined,
  fill: 'start' | 'end' = 'end',
): OrderLayout {
  const registered = defaultIds(kind)
  const savedOrder = Array.isArray(saved?.order) ? saved!.order : []
  const savedHidden = Array.isArray(saved?.hidden) ? saved!.hidden : []
  // 保留未知 id（插件被禁用 / 未加载时其贡献项不在注册表里）：
  // 布局偏好不能因插件暂时停用而丢失，重新启用后按原顺序 / 显隐恢复。
  // 读取方（Sidebar / HomePage / SettingPage / LayoutSettingsPanel）会按注册表过滤，
  // 不在注册表里的 id 不会渲染，也不会出现在布局设置里。
  const kept = savedOrder.filter((id, index) => savedOrder.indexOf(id) === index)
  const missing = registered.filter((id) => !kept.includes(id))
  const order = fill === 'start' ? [...missing, ...kept] : [...kept, ...missing]
  const hidden = savedHidden.filter((id, index) => savedHidden.indexOf(id) === index)
  return { order, hidden }
}

function normalizeLayout(saved: Partial<UiLayout> | undefined): UiLayout {
  const base = defaultLayout()
  if (!saved) return base
  const savedHome = saved.home
  const registeredWidgets = getHomeWidgets()
  const seen = new Set<string>()
  const widgets: HomeWidgetLayout[] = []
  for (const item of Array.isArray(savedHome?.widgets) ? savedHome!.widgets : []) {
    // 保留未知组件（插件停用时的贡献项）的尺寸偏好，重新启用后按原尺寸恢复
    if (!item || typeof item.id !== 'string' || !item.id || seen.has(item.id)) continue
    seen.add(item.id)
    widgets.push({
      id: item.id,
      w: item.w === 2 ? 2 : 1,
      h: Math.min(HOME_WIDGET_MAX_H, Math.max(HOME_WIDGET_MIN_H, Math.round(Number(item.h) || 1))),
    })
  }
  for (const manifest of registeredWidgets) {
    if (seen.has(manifest.id)) continue
    seen.add(manifest.id)
    widgets.push({ id: manifest.id, w: manifest.defaultSize.w, h: manifest.defaultSize.h })
  }
  const savedHidden = Array.isArray(savedHome?.hidden) ? savedHome!.hidden : []
  const hidden = savedHidden.filter((id, index) => savedHidden.indexOf(id) === index)
  // 被隐藏的组件不出现在可见列表里；新注册的组件默认可见
  const visibleWidgets = widgets.filter((w) => !hidden.includes(w.id))
  for (const manifest of registeredWidgets) {
    if (!hidden.includes(manifest.id) && !visibleWidgets.some((w) => w.id === manifest.id)) {
      visibleWidgets.push({ id: manifest.id, w: manifest.defaultSize.w, h: manifest.defaultSize.h })
    }
  }
  return {
    nav: normalizeGroup('nav', saved.nav),
    workTabs: normalizeGroup('workTabs', saved.workTabs),
    settings: normalizeGroup('settings', saved.settings),
    home: { widgets: visibleWidgets, hidden },
  }
}

export const useLayoutStore = defineStore('layout', () => {
  const layout = reactive<UiLayout>(defaultLayout())
  const loaded = ref(false)
  let saveToken = 0

  /** 侧栏导航顺序（含隐藏标记，由使用方过滤） */
  const navOrder = computed(() => layout.nav.order)
  const navHidden = computed(() => layout.nav.hidden)
  const workTabOrder = computed(() => layout.workTabs.order)
  const workTabHidden = computed(() => layout.workTabs.hidden)
  const settingsOrder = computed(() => layout.settings.order)
  const settingsHidden = computed(() => layout.settings.hidden)
  const homeWidgets = computed(() => layout.home.widgets)
  const homeHidden = computed(() => layout.home.hidden)

  /** 从 app_settings 读取并合并布局；读不到保持默认 */
  async function restore(): Promise<void> {
    try {
      const raw = await settingsApi.get(LAYOUT_KEY)
      const parsed = raw ? (JSON.parse(raw) as Partial<UiLayout>) : undefined
      Object.assign(layout, normalizeLayout(parsed))
    } catch (err) {
      logError('layout', err, '读取界面布局失败')
    } finally {
      loaded.value = true
    }
  }

  /** 把当前布局写回 app_settings；失败只提示不阻断操作 */
  async function persist(): Promise<void> {
    const token = ++saveToken
    try {
      await settingsApi.set(LAYOUT_KEY, JSON.stringify(layout))
    } catch (err) {
      if (token === saveToken) {
        toastError('保存界面布局失败', {
          description: err instanceof Error ? err.message : String(err),
        })
      }
    }
  }

  function isHidden(kind: LayoutKind, id: string): boolean {
    return layout[kind].hidden.includes(id)
  }

  function setOrder(kind: LayoutKind, ids: string[]): void {
    const allowed = new Set(layout[kind].order)
    const next = ids.filter((id) => allowed.has(id))
    for (const id of layout[kind].order) {
      if (!next.includes(id)) next.push(id)
    }
    layout[kind].order = next
  }

  function toggleHidden(kind: LayoutKind, id: string): void {
    const hidden = layout[kind].hidden
    layout[kind].hidden = hidden.includes(id) ? hidden.filter((x) => x !== id) : [...hidden, id]
  }

  /** 首页组件拖拽换位：把 sourceId 移到 targetId 的位置 */
  function moveHomeWidget(sourceId: string, targetId: string): boolean {
    const list = layout.home.widgets
    const from = list.findIndex((w) => w.id === sourceId)
    const to = list.findIndex((w) => w.id === targetId)
    if (from < 0 || to < 0 || from === to) return false
    const [moved] = list.splice(from, 1)
    list.splice(to, 0, moved)
    return true
  }

  function setHomeWidgetSize(id: string, w: number, h: number): void {
    const item = layout.home.widgets.find((widget) => widget.id === id)
    if (!item) return
    item.w = w === 2 ? 2 : 1
    item.h = Math.min(HOME_WIDGET_MAX_H, Math.max(HOME_WIDGET_MIN_H, Math.round(h)))
  }

  function hideHomeWidget(id: string): void {
    layout.home.widgets = layout.home.widgets.filter((w) => w.id !== id)
    if (!layout.home.hidden.includes(id) && getHomeWidgets().some((w) => w.id === id)) {
      layout.home.hidden = [...layout.home.hidden, id]
    }
  }

  function showHomeWidget(id: string): void {
    if (!getHomeWidgets().some((w) => w.id === id)) return
    layout.home.hidden = layout.home.hidden.filter((x) => x !== id)
    if (!layout.home.widgets.some((w) => w.id === id)) {
      const manifest = getHomeWidgets().find((w) => w.id === id)
      layout.home.widgets.push({
        id,
        w: manifest?.defaultSize.w ?? 1,
        h: manifest?.defaultSize.h ?? 2,
      })
    }
  }

  /** 恢复默认布局（顺序、显隐、尺寸全部回到注册表默认值） */
  function reset(): void {
    Object.assign(layout, defaultLayout())
  }

  /**
   * 注册表变化（插件启用 / 禁用）后按当前注册表重新对齐布局：
   * 新增的贡献项追加到末尾 / 默认可见；已消失的 id 保留在偏好里（等重新启用后恢复）。
   */
  function syncFromRegistry(): void {
    Object.assign(layout, normalizeLayout(layout))
  }

  return {
    layout,
    loaded,
    navOrder,
    navHidden,
    workTabOrder,
    workTabHidden,
    settingsOrder,
    settingsHidden,
    homeWidgets,
    homeHidden,
    restore,
    persist,
    isHidden,
    setOrder,
    toggleHidden,
    moveHomeWidget,
    setHomeWidgetSize,
    hideHomeWidget,
    showHomeWidget,
    reset,
    syncFromRegistry,
  }
})
