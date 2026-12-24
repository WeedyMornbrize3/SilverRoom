// frontend/src/extensions/registry.ts
// 扩展点注册表：所有页面、首页组件、作品 tab、设置分组都从这里注册与读取，路由 / 侧栏 / 首页按表生成。
// 内置扩展与插件扩展共用本表；registryVersion 让读取方的 computed 在插件动态启停时自动重算。

import { ref } from 'vue'
import type {
  HomeWidgetManifest,
  PageManifest,
  SettingsSectionManifest,
  WorkTabManifest,
} from './types'

/** 注册表版本号：任何增删都会 +1，供 computed 追踪 */
export const registryVersion = ref(0)

const pages = new Map<string, PageManifest>()
const homeWidgets = new Map<string, HomeWidgetManifest>()
const workTabs = new Map<string, WorkTabManifest>()
const settingsSections = new Map<string, SettingsSectionManifest>()

function touch(): void {
  registryVersion.value += 1
}

function assertFree(table: Map<string, unknown>, id: string, kind: string) {
  if (table.has(id)) throw new Error(`${kind}「${id}」重复注册`)
}

/** 注册一个页面（路由 + 侧栏条目） */
export function registerPage(manifest: PageManifest): void {
  assertFree(pages, manifest.id, '页面')
  pages.set(manifest.id, manifest)
  touch()
}

/** 注册一个首页组件卡片 */
export function registerHomeWidget(manifest: HomeWidgetManifest): void {
  assertFree(homeWidgets, manifest.id, '首页组件')
  homeWidgets.set(manifest.id, manifest)
  touch()
}

/** 注册一个作品详情 tab */
export function registerWorkTab(manifest: WorkTabManifest): void {
  assertFree(workTabs, manifest.id, '作品 tab')
  workTabs.set(manifest.id, manifest)
  touch()
}

/** 注册一个设置页分组 */
export function registerSettingsSection(manifest: SettingsSectionManifest): void {
  assertFree(settingsSections, manifest.id, '设置分组')
  settingsSections.set(manifest.id, manifest)
  touch()
}

/** 注销一个页面（插件停用 / 卸载时使用） */
export function unregisterPage(id: string): void {
  if (pages.delete(id)) touch()
}

/** 注销一个首页组件 */
export function unregisterHomeWidget(id: string): void {
  if (homeWidgets.delete(id)) touch()
}

/** 注销一个作品 tab */
export function unregisterWorkTab(id: string): void {
  if (workTabs.delete(id)) touch()
}

/** 注销一个设置分组 */
export function unregisterSettingsSection(id: string): void {
  if (settingsSections.delete(id)) touch()
}

/** 删除表里所有带前缀的键，返回是否有改动 */
function deleteByPrefix<T>(table: Map<string, T>, prefix: string): boolean {
  let changed = false
  for (const id of [...table.keys()]) {
    if (id.startsWith(prefix)) {
      table.delete(id)
      changed = true
    }
  }
  return changed
}

/**
 * 回收某个插件的全部贡献项（id 统一为 `${pluginId}:` 前缀）。
 * 插件停用 / 卸载 / 激活失败回滚时调用。
 */
export function unregisterPluginContributions(pluginId: string): void {
  const prefix = `${pluginId}:`
  const results = [
    deleteByPrefix(pages, prefix),
    deleteByPrefix(homeWidgets, prefix),
    deleteByPrefix(workTabs, prefix),
    deleteByPrefix(settingsSections, prefix),
  ]
  if (results.some(Boolean)) touch()
}

function sorted<T extends { order: number }>(table: Map<string, T>): T[] {
  return [...table.values()].sort((a, b) => a.order - b.order)
}

/** 全部页面（按默认顺序） */
export function getPages(): PageManifest[] {
  void registryVersion.value
  return sorted(pages)
}

/** 全部首页组件（按默认顺序） */
export function getHomeWidgets(): HomeWidgetManifest[] {
  void registryVersion.value
  return sorted(homeWidgets)
}

/** 全部作品详情 tab（按默认顺序） */
export function getWorkTabs(): WorkTabManifest[] {
  void registryVersion.value
  return sorted(workTabs)
}

/** 全部设置页分组（按默认顺序） */
export function getSettingsSections(): SettingsSectionManifest[] {
  void registryVersion.value
  return sorted(settingsSections)
}

/** 按 id 取页面声明 */
export function getPageById(id: string): PageManifest | undefined {
  void registryVersion.value
  return pages.get(id)
}

/** 按 id 取首页组件声明 */
export function getHomeWidgetById(id: string): HomeWidgetManifest | undefined {
  void registryVersion.value
  return homeWidgets.get(id)
}

/** 按 id 取作品 tab 声明 */
export function getWorkTabById(id: string): WorkTabManifest | undefined {
  void registryVersion.value
  return workTabs.get(id)
}

/** 按 id 取设置分组声明 */
export function getSettingsSectionById(id: string): SettingsSectionManifest | undefined {
  void registryVersion.value
  return settingsSections.get(id)
}
