// frontend/src/extensions/registry.ts
// 扩展点注册表：所有页面、首页组件、作品 tab、设置分组都从这里注册与读取，路由 / 侧栏 / 首页按表生成。

import type {
  HomeWidgetManifest,
  PageManifest,
  SettingsSectionManifest,
  WorkTabManifest,
} from './types'

const pages = new Map<string, PageManifest>()
const homeWidgets = new Map<string, HomeWidgetManifest>()
const workTabs = new Map<string, WorkTabManifest>()
const settingsSections = new Map<string, SettingsSectionManifest>()

function assertFree(table: Map<string, unknown>, id: string, kind: string) {
  if (table.has(id)) throw new Error(`${kind}「${id}」重复注册`)
}

/** 注册一个页面（路由 + 侧栏条目） */
export function registerPage(manifest: PageManifest): void {
  assertFree(pages, manifest.id, '页面')
  pages.set(manifest.id, manifest)
}

/** 注册一个首页组件卡片 */
export function registerHomeWidget(manifest: HomeWidgetManifest): void {
  assertFree(homeWidgets, manifest.id, '首页组件')
  homeWidgets.set(manifest.id, manifest)
}

/** 注册一个作品详情 tab */
export function registerWorkTab(manifest: WorkTabManifest): void {
  assertFree(workTabs, manifest.id, '作品 tab')
  workTabs.set(manifest.id, manifest)
}

/** 注册一个设置页分组 */
export function registerSettingsSection(manifest: SettingsSectionManifest): void {
  assertFree(settingsSections, manifest.id, '设置分组')
  settingsSections.set(manifest.id, manifest)
}

function sorted<T extends { order: number }>(table: Map<string, T>): T[] {
  return [...table.values()].sort((a, b) => a.order - b.order)
}

/** 全部页面（按默认顺序） */
export function getPages(): PageManifest[] {
  return sorted(pages)
}

/** 全部首页组件（按默认顺序） */
export function getHomeWidgets(): HomeWidgetManifest[] {
  return sorted(homeWidgets)
}

/** 全部作品详情 tab（按默认顺序） */
export function getWorkTabs(): WorkTabManifest[] {
  return sorted(workTabs)
}

/** 全部设置页分组（按默认顺序） */
export function getSettingsSections(): SettingsSectionManifest[] {
  return sorted(settingsSections)
}

/** 按 id 取页面声明 */
export function getPageById(id: string): PageManifest | undefined {
  return pages.get(id)
}

/** 按 id 取首页组件声明 */
export function getHomeWidgetById(id: string): HomeWidgetManifest | undefined {
  return homeWidgets.get(id)
}
