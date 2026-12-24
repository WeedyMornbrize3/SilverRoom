# 插件接口（v1 定稿）

> 状态：v1 已确认口径，后续只增不改（新增可选字段、新增动作、新增事件；不改名、不删除已有项）。实现排期见 `PROJECT_CONTEXT.md` 待办；调研与现有实现参考见 `doc/plugin-architecture.md`。

## 1. 插件包结构

```
<当前数据目录>/plugins/<plugin-id>/
├── manifest.json        清单（唯一契约入口）
├── dist/index.js        前端入口（ESM，Vite 库模式构建）
├── dist/style.css       可选样式
└── assets/...           可选静态资源
```

- 当前数据目录 = 可执行文件所在目录（`SilverRoomDB.db`、`covers/` 同级）；只从这一个 `plugins/` 目录加载，不设开发目录。
- 插件数据：`<当前数据目录>/plugin-data/<plugin-id>.json`（单个 JSON 对象；由宿主 `ctx.storage` 读写，原子落盘；卸载时清理）。
- 插件 id：`^[a-z0-9][a-z0-9._-]{2,47}$`，建议 `作者.功能`（如 `example.clock`）。
- 扩展点局部 id 由宿主统一加前缀 `${pluginId}:${localId}`；插件页面 `path` 必须以 `/plugins/` 开头，避免覆盖内置页面。

## 2. manifest.json（schemaVersion 1）

```json
{
  "schemaVersion": 1,
  "id": "example.clock",
  "name": "示例时钟",
  "version": "1.0.0",
  "description": "首页时钟组件",
  "author": "example",
  "icon": "assets/icon.png",
  "entry": "dist/index.js",
  "style": "dist/style.css",
  "engines": { "silverroom": "^0.2.0" },
  "permissions": ["storage", "events", "host.todo.read"],
  "network": { "hosts": ["api.example.com"] },
  "contributes": {
    "pages": [
      { "id": "clock", "path": "/plugins/example-clock", "title": "时钟", "icon": "i-lucide-clock", "nav": "main", "order": 40, "component": "ClockPage" }
    ],
    "homeWidgets": [
      { "id": "clock", "title": "时钟", "icon": "i-lucide-clock", "defaultSize": { "w": 1, "h": 2 }, "component": "ClockWidget" }
    ],
    "workTabs": [
      { "id": "notes", "label": "笔记", "order": 60, "component": "WorkNotesTab" }
    ],
    "settingsSections": [
      { "id": "clock", "title": "示例时钟", "icon": "i-lucide-puzzle", "component": "ClockSettings" }
    ],
    "themes": [
      { "id": "example-midnight", "name": "示例夜蓝", "description": "……", "light": { "bgPrimary": "", "bgSecondary": "", "bgTertiary": "", "brand": "" }, "dark": { "bgPrimary": "", "bgSecondary": "", "bgTertiary": "", "brand": "" } }
    ]
  }
}
```

- `component` 是入口模块的**具名导出名**；宿主按名取组件（`module[componentName]`），组件必须是宿主 Vue 能渲染的组件（见 §4）。
- 贡献项默认顺序取 `order`；用户可在设置页「界面与导航」排序 / 显隐（与内置扩展共用 `layoutStore`）；布局里用带前缀的 id（`<pluginId>:<localId>`）。
- `nav` 取值 `main | bottom | hidden`；`fullBleed?` 可选；`defaultSize.w` 只能 1 或 2，`h` 为 1–4。
- 未知字段与未知贡献键忽略（向前兼容）；v1 不支持 `contributes.sources`（外部插件不贡献数据源）。
- `schemaVersion` 大于宿主支持值、或 `engines.silverroom` 不满足当前宿主版本时拒绝加载并提示原因。

## 3. 入口模块

```ts
// dist/index.js（ESM；构建时 external：vue、vue-router、pinia、naive-ui、@wailsio/runtime、silverroom-plugin-api、silverroom-ui）
import { definePlugin } from 'silverroom-plugin-api'

export const ClockWidget = /* Vue 组件 */
export const ClockPage = /* Vue 组件 */
export const ClockSettings = /* Vue 组件 */

export default definePlugin({
  async activate(ctx) {
    ctx.events.on('todo.changed', () => { /* ... */ })
  },
  deactivate() {},
})
```

```ts
// silverroom-plugin-api
export interface SilverRoomPlugin {
  activate?(ctx: PluginContext): void | Promise<void>
  deactivate?(): void | Promise<void>
}
export function definePlugin<T extends SilverRoomPlugin>(plugin: T): T
export function getPluginContext(): PluginContext

export interface PluginContext {
  readonly pluginId: string
  readonly apiVersion: string   // 宿主注入，如 "1.0.0"
  readonly appVersion: string
  readonly ui: {
    navigate(path: string): void
    toast: {
      success(message: string, opts?: { description?: string }): void
      error(message: string, opts?: { description?: string }): void
      warning(message: string, opts?: { description?: string }): void
      info(message: string, opts?: { description?: string }): void
    }
    openExternal(url: string): void
  }
  readonly storage: {
    get<T = unknown>(key: string): Promise<T | undefined>
    set(key: string, value: unknown): Promise<void>
    remove(key: string): Promise<void>
  }
  readonly events: {
    on<T = unknown>(name: string, handler: (payload: T) => void): () => void
  }
  readonly host: {
    invoke<T = unknown>(action: string, payload?: unknown): Promise<T>
  }
  readonly log: {
    info(message: string, detail?: unknown): void
    warn(message: string, detail?: unknown): void
    error(message: string, detail?: unknown): void
  }
}
```

生命周期：

- 启动时加载所有已启用插件、执行 `activate(ctx)`（可异步；10 秒超时或抛错视为失败：记日志并禁用该插件，其贡献项不生效）。
- 禁用 / 重载 / 卸载时调用 `deactivate()`；重载 = 停用 + 启用。
- 贡献组件首次渲染时才加载（入口模块在启用时已加载并执行 `activate`）。
- 插件应在 `deactivate` 自行清理定时器 / 监听；`ctx.events.on` 返回的取消函数与 `ctx.storage` 由宿主兜底回收。

## 4. 前端共享与样式

- 宿主用 **import map** 把 `vue`、`vue-router`、`pinia`、`naive-ui`、`@wailsio/runtime`、`silverroom-plugin-api`、`silverroom-ui` 映射到宿主同一份实例；插件不得打包自己的 Vue。
- `silverroom-ui`（插件 UI SDK）v1 导出宿主常用控件：`SegmentedControl`（分段滑块）。后续只追加常用控件，不改已有组件 props。
- 插件样式走 `dist/style.css`（manifest `style` 声明），宿主按 `<link>` 注入；类名统一带插件前缀；颜色用宿主 `--color-*` / `--motion-*` / `--ease-*` token，不硬编码主题色。
- 组件 props：页面 / 作品 tab / 设置分组组件无必填 props；首页组件只读宿主尺寸；通过 `getPluginContext()` 取当前插件上下文。

## 5. 宿主扩展点（插件可贡献）

| 贡献项 | manifest 键 | 对应宿主类型 | 说明 |
| --- | --- | --- | --- |
| 页面 | `contributes.pages` | `PageManifest` | 新增路由与侧栏条目；`path` 必须以 `/plugins/` 开头 |
| 首页组件 | `contributes.homeWidgets` | `HomeWidgetManifest` | 卡片；`defaultSize: { w: 1 \| 2, h: 1..4 }` |
| 作品 tab | `contributes.workTabs` | `WorkTabManifest` | 作品详情页新增 tab |
| 设置分组 | `contributes.settingsSections` | `SettingsSectionManifest` | 设置页新增分组 |
| 主题 | `contributes.themes` | `ThemePreset` | 四色主题（明暗各一套） |

内置扩展与插件扩展共用 `frontend/src/extensions/registry.ts` 与 `layoutStore`；禁用 / 未加载插件的贡献项不进入路由、侧栏、首页、作品 tab 与设置页，已保存的布局偏好保留，重新启用后恢复。

## 6. 宿主动作 `ctx.host.invoke(action, payload)`（v1）

动作名固定为 `域.方法`；v1 只开放以下动作，后续只追加。每个动作需要对应权限（§7），无权限时报错。

| 动作 | 权限 | payload | 返回 |
| --- | --- | --- | --- |
| `host.info` | 无 | —— | `{ pluginId, apiVersion, appVersion }` |
| `library.list` | `host.library.read` | `{ source?, keyword? }` | `LibraryWorkSummary[]`：`{ source, workId, name, maker?, coverUrl?, playStatus?, metrics? }` |
| `library.get` | `host.library.read` | `{ source, workId }` | 作品详情（与宿主 `/works` 的 WorkMeta 同结构，只增不改） |
| `todo.list` | `host.todo.read` | —— | `Todo[]`：`{ id, title, description, completed, createdAt, updatedAt, sortOrder }` |
| `todo.add` | `host.todo.write` | `{ title, description? }` | `Todo` |
| `todo.update` | `host.todo.write` | `{ id, title?, description?, completed? }` | `Todo` |
| `todo.remove` | `host.todo.write` | `{ id }` | `{ ok: true }` |
| `stats.overview` | `host.stats.read` | `{ from?, to?, source? }` | `PlayOverview`（宿主统计总览结构，只增不改） |
| `stats.dayTotals` | `host.stats.read` | `{ from?, to?, source? }` | `PlayDayTotal[]`：`{ day, seconds }` |
| `http.request` | `network` | `{ url, method?, headers?, body?, timeoutMs? }` | `{ status, headers, body }`（只允许 http/https，经宿主代理与系统代理发出，超时上限 30 秒） |

v1 不开放：游戏启动/状态、剪贴板、系统通知、文件系统访问（后续需要时追加动作与权限）。

## 7. 权限

- `manifest.permissions` 声明；宿主在每次 `ctx.host.invoke`、`ctx.storage.*`、`ctx.events.on` 时校验；未知权限名拒绝加载插件。
- v1 权限全集：`storage`、`events`、`host.library.read`、`host.todo.read`、`host.todo.write`、`host.stats.read`、`network`。
- `network` 需同时在 manifest 里声明 `network.hosts` 域名白名单（如 `api.example.com`、`*.example.com` 允许子域）；请求其它域名直接拒绝。
- 设置页可对每个插件逐项撤销 / 恢复已声明权限，撤销后对应调用立即报错（无需卸载插件）。

## 8. 宿主事件（v1，`ctx.events.on(name, handler)`）

| 事件名 | payload |
| --- | --- |
| `app.ready` | `{ appVersion }` |
| `theme.changed` | `{ themeId, isDark }` |
| `todo.changed` | `{ ids?: number[] }` |
| `library.updated` | `{ source, workId }` |
| `game.launched` | `{ source, workId }` |
| `game.exited` | `{ source, workId, seconds }` |
| `screenshot.saved` | `{ source, workId, path, name }` |

事件名与 payload 只增不改；订阅需要 `events` 权限。

## 9. 版本、安全与信任

- `manifest.schemaVersion` 固定 1；兼容性由 `engines.silverroom` 语义化范围判断（不满足拒绝加载）；宿主通过 `ctx.apiVersion` 告知接口版本；契约只增不改。
- 外部插件默认与宿主在**同一页面**运行（同进程 JS，安装即信任）；设置页启用前给出信任提示；禁用 / 卸载后回收其贡献项与事件订阅。
- 插件代码不注入宿主游戏进程、不共享宿主凭据；需要强隔离的第三方插件形态（iframe / 子进程）留待后续，不改变本接口。
