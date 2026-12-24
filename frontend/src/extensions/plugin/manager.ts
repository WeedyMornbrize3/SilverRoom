// frontend/src/extensions/plugin/manager.ts
// 插件宿主管理器：扫描插件目录、加载入口模块与样式、注册/回收贡献项、activate/deactivate 生命周期、
// 启停 / 重载 / 卸载 / 权限撤销，以及把 Wails 事件转发到插件事件总线。
//
// 加载方式：入口脚本用 Blob URL 动态 import；入口里的裸模块名（vue / naive-ui / silverroom-plugin-api ...）
// 由 index.html 里的 import map 指向宿主共享模块（见 frontend/src/plugin-shared.ts 与 vite.config.ts）。

import { watch } from 'vue'
import { Events } from '@wailsio/runtime'
import router from '../../router'
import { pluginServiceApi } from '../../services/pluginService'
import type {
  Descriptor as BackendDescriptor,
  Manifest as BackendManifest,
} from '../../../bindings/SilverRoom/internal/service/plugin/models.js'
import {
  registerHomeWidget,
  registerPage,
  registerSettingsSection,
  registerWorkTab,
  unregisterPluginContributions,
} from '../registry'
import { registerThemePreset, unregisterThemePresetsByPrefix } from '../../styles/themePresets'
import { useLayoutStore } from '../../stores/layoutStore'
import { useThemeStore } from '../../stores/Theme'
import { logError, logInfo } from '../../utils/log'
import {
  getActivePluginContext,
  setActivePluginContext,
  wrapPluginComponent,
} from './sdk'
import { createPluginContext } from './context'
import {
  clearPluginEventSubscriptions,
  emitHostEvent,
  setPluginEventGuard,
} from './events'
import { ensureRuntimeIcons } from './icons'
import {
  findPluginItem,
  isPermissionGranted,
  pluginHost,
} from './state'
import type {
  PluginContext,
  PluginControlItem,
  PluginDescriptor,
  PluginManifest,
  PluginPageContribution,
  SilverRoomPlugin,
} from './types'

/** 插件 activate 的超时上限（契约：10 秒） */
const ACTIVATE_TIMEOUT_MS = 10_000
/** 插件 deactivate 的超时上限（避免一个卡死的插件阻塞禁用/关闭） */
const DEACTIVATE_TIMEOUT_MS = 5_000
/** 图标默认值：插件未填 icon 时使用 */
const DEFAULT_ICON = 'i-lucide-puzzle'

/** 已加载的插件运行时记录（非响应式） */
interface LoadedPlugin {
  id: string
  context: PluginContext
  module: Record<string, unknown>
  definition: SilverRoomPlugin
  moduleUrl: string
  styleUrl: string
  styleLink: HTMLLinkElement | null
  routeNames: string[]
}

const loaded = new Map<string, LoadedPlugin>()
let bridgeInstalled = false

/** 带超时的 Promise */
function withTimeout<T>(promise: Promise<T>, ms: number, message: string): Promise<T> {
  return new Promise<T>((resolve, reject) => {
    let settled = false
    const timer = setTimeout(() => {
      if (settled) return
      settled = true
      reject(new Error(message))
    }, ms)
    promise.then(
      (value) => {
        if (settled) return
        settled = true
        clearTimeout(timer)
        resolve(value)
      },
      (err) => {
        if (settled) return
        settled = true
        clearTimeout(timer)
        reject(err instanceof Error ? err : new Error(String(err)))
      },
    )
  })
}

function errorMessage(err: unknown): string {
  return err instanceof Error ? err.message : String(err)
}

// ===== 后端 Descriptor → 前端形状 =====

function normalizeManifest(raw: BackendManifest): PluginManifest {
  const contributes = raw.contributes ?? ({} as BackendManifest['contributes'])
  return {
    schemaVersion: raw.schemaVersion ?? 1,
    id: raw.id ?? '',
    name: raw.name ?? '',
    version: raw.version ?? '',
    description: raw.description ?? '',
    author: raw.author ?? '',
    icon: raw.icon ?? '',
    entry: raw.entry ?? '',
    style: raw.style ?? '',
    engines: { silverroom: raw.engines?.silverroom ?? '' },
    permissions: (raw.permissions ?? []) as PluginManifest['permissions'],
    network: { hosts: raw.network?.hosts ?? [] },
    contributes: {
      pages: (contributes.pages ?? []) as PluginPageContribution[],
      homeWidgets: (contributes.homeWidgets ?? []).map((item) => ({
        ...item,
        description: item.description ?? '',
        defaultSize: {
          w: item.defaultSize.w === 2 ? 2 : 1,
          h: item.defaultSize.h,
        } as PluginManifest['contributes']['homeWidgets'][number]['defaultSize'],
      })),
      workTabs: contributes.workTabs ?? [],
      settingsSections: contributes.settingsSections ?? [],
      themes: (contributes.themes ?? []).map((item) => ({
        ...item,
        description: item.description ?? '',
      })),
    },
  }
}

function normalizeDescriptor(raw: BackendDescriptor): PluginDescriptor {
  return {
    id: raw.id ?? '',
    dir: raw.dir ?? '',
    manifest: raw.manifest ? normalizeManifest(raw.manifest) : undefined,
    iconDataUrl: raw.iconDataUrl ?? '',
    enabled: Boolean(raw.enabled),
    revokedPermissions: raw.revokedPermissions ?? [],
    error: raw.error ?? '',
  }
}

// ===== 布局同步 =====

/** 注册表变化后让 layoutStore 重新对齐（保留已保存的插件布局偏好） */
function syncLayout(): void {
  try {
    useLayoutStore().syncFromRegistry()
  } catch (err) {
    logError('plugin', err, '同步界面布局失败')
  }
}

// ===== 事件桥 =====

/** 安装 Wails 事件桥与主题监听（只装一次） */
function installBridges(): void {
  if (bridgeInstalled) return
  bridgeInstalled = true

  Events.On('screenshot-saved', (event) => {
    const data = event?.data
    emitHostEvent('screenshot.saved', {
      source: data?.source,
      workId: data?.workId,
      path: data?.path,
      name: data?.name,
    })
  })
  Events.On('game-launched', (event) => {
    const data = event?.data
    emitHostEvent('game.launched', { source: data?.source, workId: data?.workId })
  })
  Events.On('game-exited', (event) => {
    const data = event?.data
    emitHostEvent('game.exited', {
      source: data?.source,
      workId: data?.workId,
      seconds: Number(data?.seconds ?? 0),
    })
  })

  const themeStore = useThemeStore()
  watch(
    () => themeStore.themeSignature,
    () => {
      emitHostEvent('theme.changed', {
        themeId: themeStore.themeId,
        isDark: themeStore.isDark,
      })
    },
    { flush: 'post' },
  )
}

// ===== 发现列表 =====

/** 重新扫描后端插件目录，合并到响应式列表（不自动激活） */
async function refreshDescriptorList(): Promise<void> {
  const rawList = await pluginServiceApi.list()
  const existing = new Map(pluginHost.plugins.map((item) => [item.id, item]))
  const next: PluginControlItem[] = []
  const seen = new Set<string>()
  for (const raw of rawList) {
    const descriptor = normalizeDescriptor(raw)
    if (!descriptor.id || seen.has(descriptor.id)) continue
    seen.add(descriptor.id)
    const old = existing.get(descriptor.id)
    if (old) {
      old.descriptor = descriptor
      if (descriptor.error) {
        // 插件文件在运行期损坏 / 被改坏：先卸载再标记错误
        if (loaded.has(descriptor.id)) await unloadLoadedPlugin(descriptor.id)
        old.status = 'error'
        old.error = descriptor.error
      }
      next.push(old)
    } else {
      next.push({
        id: descriptor.id,
        descriptor,
        status: descriptor.error ? 'error' : 'disabled',
        error: descriptor.error,
      })
    }
  }
  // 磁盘上已消失的插件：回收运行时
  for (const item of pluginHost.plugins) {
    if (seen.has(item.id)) continue
    if (loaded.has(item.id)) await unloadLoadedPlugin(item.id)
  }
  pluginHost.plugins = next
}

// ===== 贡献项注册 =====

/** 取入口模块里的具名导出组件 */
function pickComponent(
  module: Record<string, unknown>,
  name: string,
  kind: string,
  localId: string,
  pluginId: string,
): NonNullable<unknown> {
  const component = module[name]
  if (!component || (typeof component !== 'object' && typeof component !== 'function')) {
    throw new Error(`插件 ${pluginId} 的${kind} ${localId} 缺少组件导出 ${name}`)
  }
  return component
}

/** 收集插件贡献项里用到的图标类名（含缺省兜底图标） */
function collectIcons(manifest: PluginManifest): string[] {
  const icons: string[] = []
  for (const page of manifest.contributes.pages) icons.push(page.icon || DEFAULT_ICON)
  for (const widget of manifest.contributes.homeWidgets) icons.push(widget.icon || DEFAULT_ICON)
  for (const section of manifest.contributes.settingsSections) icons.push(section.icon || DEFAULT_ICON)
  return icons
}

/** 注册一个插件的全部贡献项；注册失败会抛出（由 activate 统一回滚） */
function registerContributions(
  pluginId: string,
  manifest: PluginManifest,
  module: Record<string, unknown>,
  context: PluginContext,
  routeNames: string[],
): void {
  const wrap = (name: string, kind: string, localId: string) =>
    wrapPluginComponent(pickComponent(module, name, kind, localId, pluginId) as never, context)

  // 页面：注册表 + 路由 + 侧栏
  for (const page of manifest.contributes.pages) {
    const globalId = `${pluginId}:${page.id}`
    const wrapped = wrap(page.component, '页面', page.id)
    const lazy = () => Promise.resolve(wrapped)
    registerPage({
      id: globalId,
      path: page.path,
      name: globalId,
      title: page.title,
      icon: page.icon || DEFAULT_ICON,
      component: lazy,
      nav: page.nav,
      order: page.order ?? 0,
      fullBleed: Boolean(page.fullBleed),
    })
    if (router.getRoutes().some((route) => route.path === page.path)) {
      throw new Error(`插件 ${pluginId} 的页面路径 ${page.path} 与已有路由冲突`)
    }
    router.addRoute('MainLayout', {
      path: page.path,
      name: globalId,
      component: lazy,
      meta: { title: page.title, fullBleed: Boolean(page.fullBleed) },
    })
    routeNames.push(globalId)
  }

  // 首页组件
  for (const widget of manifest.contributes.homeWidgets) {
    const globalId = `${pluginId}:${widget.id}`
    registerHomeWidget({
      id: globalId,
      title: widget.title,
      icon: widget.icon || DEFAULT_ICON,
      description: widget.description ?? '',
      component: wrap(widget.component, '首页组件', widget.id),
      defaultSize: widget.defaultSize,
      order: widget.order ?? 0,
    })
  }

  // 作品详情 tab
  for (const tab of manifest.contributes.workTabs) {
    const globalId = `${pluginId}:${tab.id}`
    registerWorkTab({
      id: globalId,
      label: tab.label,
      order: tab.order ?? 0,
      component: wrap(tab.component, '作品 tab', tab.id),
    })
  }

  // 设置页分组
  for (const section of manifest.contributes.settingsSections) {
    const globalId = `${pluginId}:${section.id}`
    registerSettingsSection({
      id: globalId,
      title: section.title,
      icon: section.icon || DEFAULT_ICON,
      component: wrap(section.component, '设置分组', section.id),
      order: section.order ?? 0,
    })
  }

  // 主题：id 统一加插件前缀，避免与内置 / 用户自定义主题冲突
  for (const theme of manifest.contributes.themes) {
    registerThemePreset({
      id: `${pluginId}:${theme.id}`,
      name: theme.name,
      description: theme.description ?? '',
      light: { ...theme.light },
      dark: { ...theme.dark },
    })
  }
}

// ===== 加载 / 卸载 =====

/**
 * 加载并激活一个插件条目。
 * 覆盖：读 bundle → 注入样式 → 动态 import → 注册贡献项 → activate（10 秒超时）。
 * 任一步失败会回滚贡献项/样式/路由、禁用该插件（写回后端的 enabled=false）并抛错。
 */
async function activatePluginItem(item: PluginControlItem): Promise<void> {
  const manifest = item.descriptor.manifest
  if (!manifest) throw new Error(item.descriptor.error || `插件 ${item.id} 的 manifest 无效`)
  if (loaded.has(item.id)) return
  const pluginId = item.id

  item.status = 'loading'
  item.error = ''

  const context = createPluginContext(pluginId)
  let moduleUrl = ''
  let styleUrl = ''
  let styleLink: HTMLLinkElement | null = null
  const routeNames: string[] = []

  try {
    const bundle = await pluginServiceApi.getBundle(pluginId)
    if (!bundle.entry.trim()) throw new Error('插件入口脚本为空')

    // 1) 样式：Blob URL + <link> 注入
    if (bundle.style.trim()) {
      styleUrl = URL.createObjectURL(new Blob([bundle.style], { type: 'text/css' }))
      styleLink = document.createElement('link')
      styleLink.rel = 'stylesheet'
      styleLink.href = styleUrl
      styleLink.dataset.silverroomPluginStyle = pluginId
      const link = styleLink
      await new Promise<void>((resolve, reject) => {
        link.onload = () => resolve()
        link.onerror = () => reject(new Error('插件样式加载失败'))
        document.head.appendChild(link)
      })
    }

    // 2) 图标：插件贡献项里的 i-lucide-* 类名运行时生成 CSS
    await ensureRuntimeIcons(collectIcons(manifest))

    // 3) 入口模块：Blob URL 动态 import；裸模块名由 import map 指向宿主共享模块
    moduleUrl = URL.createObjectURL(new Blob([bundle.entry], { type: 'text/javascript' }))
    const module = (await import(/* @vite-ignore */ moduleUrl)) as Record<string, unknown>
    const definition = module.default as SilverRoomPlugin | undefined
    if (!definition || typeof definition !== 'object') {
      throw new Error('入口模块缺少默认导出的 definePlugin 结果')
    }

    // 4) 注册贡献项（页面 / 首页组件 / 作品 tab / 设置分组 / 主题）
    registerContributions(pluginId, manifest, module, context, routeNames)

    // 5) activate（10 秒超时；期间 getPluginContext() 可用）
    if (typeof definition.activate === 'function') {
      const activate = definition.activate
      const previous = getActiveContext()
      setActiveContext(context)
      try {
        await withTimeout(
          Promise.resolve().then(() => activate.call(definition, context)),
          ACTIVATE_TIMEOUT_MS,
          `插件 ${pluginId} 激活超时（10 秒）`,
        )
      } finally {
        setActiveContext(previous)
      }
    }

    loaded.set(pluginId, {
      id: pluginId,
      context,
      module,
      definition,
      moduleUrl,
      styleUrl,
      styleLink,
      routeNames,
    })
    item.status = 'active'
    item.error = ''
    syncLayout()
    logInfo('plugin', `已激活插件 ${pluginId}`)
  } catch (err) {
    // 回滚：贡献项、主题、事件订阅、样式、路由、Blob URL
    clearPluginEventSubscriptions(pluginId)
    try {
      unregisterPluginContributions(pluginId)
      unregisterThemePresetsByPrefix(`${pluginId}:`)
    } catch (cleanupErr) {
      logError('plugin', cleanupErr, `回滚插件 ${pluginId} 贡献项失败`)
    }
    for (const name of routeNames) {
      if (router.hasRoute(name)) router.removeRoute(name)
    }
    styleLink?.remove()
    if (styleUrl) URL.revokeObjectURL(styleUrl)
    if (moduleUrl) URL.revokeObjectURL(moduleUrl)
    syncLayout()

    item.status = 'error'
    item.error = errorMessage(err)
    logError('plugin', err, `插件 ${pluginId} 激活失败`)
    // 契约：激活失败记日志并禁用该插件（写回后端）
    try {
      await pluginServiceApi.setEnabled(pluginId, false)
      item.descriptor.enabled = false
    } catch (disableErr) {
      logError('plugin', disableErr, `禁用失败插件 ${pluginId} 时出错`)
    }
    throw err instanceof Error ? err : new Error(String(err))
  }
}

/** 卸载已加载的插件运行时（deactivate → 回收贡献项 / 订阅 / 样式 / 路由） */
async function unloadLoadedPlugin(pluginId: string): Promise<void> {
  const record = loaded.get(pluginId)
  if (!record) {
    // 可能处于半加载/半回滚状态：兜底清理
    clearPluginEventSubscriptions(pluginId)
    unregisterPluginContributions(pluginId)
    unregisterThemePresetsByPrefix(`${pluginId}:`)
    syncLayout()
    return
  }
  loaded.delete(pluginId)

  if (typeof record.definition.deactivate === 'function') {
    const deactivate = record.definition.deactivate
    const previous = getActiveContext()
    setActiveContext(record.context)
    try {
      await withTimeout(
        Promise.resolve().then(() => deactivate.call(record.definition)),
        DEACTIVATE_TIMEOUT_MS,
        `插件 ${pluginId} 停用超时`,
      )
    } catch (err) {
      logError('plugin', err, `插件 ${pluginId} deactivate 失败`)
    } finally {
      setActiveContext(previous)
    }
  }

  clearPluginEventSubscriptions(pluginId)
  unregisterPluginContributions(pluginId)
  unregisterThemePresetsByPrefix(`${pluginId}:`)
  for (const name of record.routeNames) {
    if (router.hasRoute(name)) router.removeRoute(name)
  }
  record.styleLink?.remove()
  if (record.styleUrl) URL.revokeObjectURL(record.styleUrl)
  if (record.moduleUrl) URL.revokeObjectURL(record.moduleUrl)

  const currentName = String(router.currentRoute.value.name ?? '')
  if (record.routeNames.includes(currentName)) void router.push('/')
  syncLayout()
  logInfo('plugin', `已停用插件 ${pluginId}`)
}

function getActiveContext(): PluginContext | null {
  return getActivePluginContext()
}
function setActiveContext(context: PluginContext | null): void {
  setActivePluginContext(context)
}

// ===== 对外控制 API =====

/** 初始化插件宿主：读取宿主信息、扫描目录、激活所有已启用插件、广播 app.ready */
export async function initPluginHost(): Promise<void> {
  if (pluginHost.initialized) return
  pluginHost.initialized = true
  try {
    pluginHost.hostInfo = await pluginServiceApi.hostInfo()
  } catch (err) {
    pluginHost.initialized = false
    logError('plugin', err, '读取插件宿主信息失败')
    return
  }
  setPluginEventGuard((pluginId) => isPermissionGranted(pluginId, 'events'))
  installBridges()

  try {
    await refreshDescriptorList()
  } catch (err) {
    logError('plugin', err, '扫描插件目录失败')
  }

  for (const item of [...pluginHost.plugins]) {
    if (!item.descriptor.enabled || item.descriptor.error) continue
    try {
      await activatePluginItem(item)
    } catch (err) {
      // activatePluginItem 已记录错误并禁用；这里只继续加载其它插件
      logError('plugin', err, `插件 ${item.id} 启动失败`)
    }
  }

  pluginHost.ready = true
  emitHostEvent('app.ready', { appVersion: pluginHost.hostInfo.appVersion })
  logInfo('plugin', `插件宿主已初始化：${[...loaded.keys()].length} 个已激活`)
}

/** 启用插件（设置页确认信任后调用）。启用失败会抛错，条目 status/error 已更新。 */
export async function enablePlugin(id: string): Promise<void> {
  const item = findPluginItem(id)
  if (!item) throw new Error(`插件 ${id} 不存在`)
  if (!item.descriptor.manifest) throw new Error(item.descriptor.error || 'manifest 无效')
  if (item.status === 'active') return
  item.status = 'loading'
  item.error = ''
  try {
    await pluginServiceApi.setEnabled(id, true)
    item.descriptor.enabled = true
    await activatePluginItem(item)
  } catch (err) {
    item.status = 'error'
    item.error = item.error || errorMessage(err)
    throw err instanceof Error ? err : new Error(String(err))
  }
}

/** 禁用插件：deactivate → 回收贡献项 → 写回 enabled=false */
export async function disablePlugin(id: string): Promise<void> {
  const item = findPluginItem(id)
  if (!item) throw new Error(`插件 ${id} 不存在`)
  await unloadLoadedPlugin(id)
  await pluginServiceApi.setEnabled(id, false)
  item.descriptor.enabled = false
  if (item.status !== 'error') {
    item.status = 'disabled'
    item.error = ''
  }
}

/** 重新加载插件 = 停用 + 重新扫描 + 启用（用于插件文件更新或加载失败重试） */
export async function reloadPlugin(id: string): Promise<void> {
  const item = findPluginItem(id)
  if (!item) throw new Error(`插件 ${id} 不存在`)
  await unloadLoadedPlugin(id)
  item.status = 'disabled'
  item.error = ''
  await refreshDescriptorList()
  const fresh = findPluginItem(id)
  if (!fresh) throw new Error(`插件 ${id} 已不存在`)
  if (fresh.descriptor.error) {
    fresh.status = 'error'
    fresh.error = fresh.descriptor.error
    throw new Error(fresh.descriptor.error)
  }
  if (!fresh.descriptor.enabled) {
    await pluginServiceApi.setEnabled(id, true)
    fresh.descriptor.enabled = true
  }
  fresh.status = 'loading'
  fresh.error = ''
  try {
    await activatePluginItem(fresh)
  } catch (err) {
    fresh.status = 'error'
    fresh.error = fresh.error || errorMessage(err)
    throw err instanceof Error ? err : new Error(String(err))
  }
}

/** 卸载插件：先停用运行时，再删除插件目录 / 数据文件 / 状态 */
export async function uninstallPlugin(id: string): Promise<void> {
  const item = findPluginItem(id)
  if (!item) throw new Error(`插件 ${id} 不存在`)
  await unloadLoadedPlugin(id)
  await pluginServiceApi.uninstall(id)
  pluginHost.plugins = pluginHost.plugins.filter((entry) => entry.id !== id)
}

/** 撤销 / 恢复插件权限（立即生效；撤销 events 后后续事件派发会跳过该插件） */
export async function setPluginPermission(
  id: string,
  permission: string,
  granted: boolean,
): Promise<void> {
  const item = findPluginItem(id)
  if (!item) throw new Error(`插件 ${id} 不存在`)
  await pluginServiceApi.setPermission(id, permission, granted)
  const revoked = new Set(item.descriptor.revokedPermissions)
  if (granted) revoked.delete(permission)
  else revoked.add(permission)
  item.descriptor.revokedPermissions = [...revoked]
}

/** 重新扫描插件目录（设置页「刷新」按钮）：新发现的已启用插件会自动激活 */
export async function refreshPlugins(): Promise<void> {
  await refreshDescriptorList()
  for (const item of [...pluginHost.plugins]) {
    if (item.descriptor.error || !item.descriptor.enabled) continue
    if (item.status === 'active' || loaded.has(item.id)) continue
    try {
      await activatePluginItem(item)
    } catch (err) {
      logError('plugin', err, `插件 ${item.id} 启动失败`)
    }
  }
}

/** 在系统文件管理器中打开插件目录 */
export async function openPluginsDir(): Promise<void> {
  await pluginServiceApi.openPluginsDir()
}
