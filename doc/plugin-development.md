# SilverRoom 插件开发教程

> 契约以 [`plugin-interface.md`](./plugin-interface.md)（v1 定稿）为准；本文讲「怎么做一个插件、怎么构建与调试」。
> 宿主实现位置：`internal/service/plugin/`（扫描 / 校验 / 状态 / 存储 / 代理 HTTP）与
> `frontend/src/extensions/plugin/`（加载器 / 贡献项注册 / 上下文 / 权限 / 事件 / host.invoke）。
> 可运行示例：`frontend/plugin-samples/example.clock/`（构建后输出到 `plugins/example.clock/`）。

---

## 1. 五分钟跑通示例插件

示例插件 `example.clock` 演示了插件能做的全部扩展点：页面、首页组件、作品 tab、设置分组、主题，
以及 `ctx.storage` / `ctx.events` / `ctx.host.invoke` / `silverroom-ui` 的用法。

```bash
# 1) 构建示例插件（输出到 <仓库根>/plugins/example.clock/）
cd frontend
npm run build:example-plugin

# 2) 启动应用（开发时数据目录 = 进程当前目录，即仓库根）
#    或者直接启动已构建的 SilverRoom.exe（数据目录 = 它启动时的工作目录）
wails3 dev -config ./build/config.yml -port 9245

# 3) 打开 设置 → 插件 → 点「启用」，在信任确认弹窗里确认
#    成功后会看到：侧栏出现「时钟」、首页出现「示例时钟」卡片、设置页出现「示例时钟」分组、
#    「界面与导航」里出现「作品时钟」tab、主题配色里出现「示例夜蓝」
```

记住两条路径口径（与 `SilverRoomDB.db`、`covers/` 同级，即进程当前工作目录）：

```
<数据目录>/plugins/<plugin-id>/        插件包（manifest.json + dist/index.js + dist/style.css）
<数据目录>/plugin-data/<plugin-id>.json 插件数据（ctx.storage 读写，原子落盘）
```

**新发现的插件默认禁用**，必须在「设置 → 插件」里确认信任后才会加载（防止同页面 JS 在用户不知情时执行）。

---

## 2. 插件包结构

```
<数据目录>/plugins/<plugin-id>/
├── manifest.json        清单（唯一契约入口）
├── dist/index.js        前端入口（ESM，Vite 库模式构建）
├── dist/style.css       可选样式（manifest.style 指向它）
└── assets/...           可选静态资源（图标等；manifest.icon 可指向 png/jpg/webp/svg/ico）
```

- 目录名必须等于 `manifest.id`（`^[a-z0-9][a-z0-9._-]{2,47}$`，建议 `作者.功能`，如 `example.clock`）。
- `entry` / `style` / `icon` 必须是插件目录内的相对路径（禁止绝对路径与 `..`）。
- 入口必须是 **单文件 ESM**（Vite 库模式默认 output 即可）；入口里的裸模块名由宿主 import map 解析。

### manifest 最小示例

```json
{
  "schemaVersion": 1,
  "id": "example.hello",
  "name": "示例 Hello",
  "version": "1.0.0",
  "description": "最小插件",
  "author": "your-name",
  "entry": "dist/index.js",
  "style": "dist/style.css",
  "engines": { "silverroom": "^0.2.0" },
  "permissions": ["storage", "events", "host.todo.read"],
  "contributes": {
    "pages": [
      {
        "id": "hello",
        "path": "/plugins/example-hello",
        "title": "Hello",
        "icon": "i-lucide-sparkles",
        "nav": "main",
        "order": 45,
        "component": "HelloPage"
      }
    ],
    "homeWidgets": [
      {
        "id": "hello",
        "title": "Hello 卡片",
        "icon": "i-lucide-sparkles",
        "description": "首页卡片示例",
        "order": 55,
        "component": "HelloWidget",
        "defaultSize": { "w": 1, "h": 2 }
      }
    ],
    "workTabs": [{ "id": "hello", "label": "Hello", "order": 70, "component": "HelloWorkTab" }],
    "settingsSections": [
      { "id": "hello", "title": "Hello 插件", "icon": "i-lucide-sparkles", "order": 90, "component": "HelloSettings" }
    ],
    "themes": [
      {
        "id": "example-ocean",
        "name": "示例海蓝",
        "description": "示例主题",
        "light": { "bgPrimary": "#eef6fb", "bgSecondary": "#dfeef7", "bgTertiary": "#cfe4f1", "brand": "#1f5f8b" },
        "dark": { "bgPrimary": "#0a1620", "bgSecondary": "#132534", "bgTertiary": "#1c3347", "brand": "#5aa9e6" }
      }
    ]
  }
}
```

校验规则（宿主在 `internal/service/plugin/manifest.go` 中执行，不通过时设置页会显示「清单无效」及原因）：

- `schemaVersion` 必须为 `1`；`engines.silverroom` 必填，不支持的范围会拒绝加载。
- 当前宿主应用版本是 **`0.2.0-beta`**，引擎匹配会忽略 `-beta` 预发布后缀（`^0.2.0` 可匹配）。
- 权限只能是 v1 全集：`storage`、`events`、`host.library.read`、`host.todo.read`、
  `host.todo.write`、`host.stats.read`、`network`；未知权限名拒绝加载。
- 声明 `network` 时必须同时声明 `network.hosts`（如 `["api.example.com", "*.example.com"]`）。
- 页面 `path` 必须以 `/plugins/` 开头；`nav` 只能是 `main | bottom | hidden`；
  首页组件 `defaultSize.w` 只能 1 或 2、`h` 只能 1–4（未填默认 1×2）。
- 贡献项局部 `id` 不能含冒号或空白；同一类贡献项内不能重复。
- `component` 是入口模块的**具名导出名**（`export const HelloPage = ...` 或 `export { HelloPage }`）。
- 未知字段、未知贡献键会被忽略（向前兼容）；v1 不支持 `contributes.sources`。

---

## 3. 入口模块与构建

### 3.1 入口文件

```ts
// src/index.ts
import { definePlugin } from 'silverroom-plugin-api'
import HelloPage from './HelloPage.vue'
import HelloWidget from './HelloWidget.vue'
import HelloWorkTab from './HelloWorkTab.vue'
import HelloSettings from './HelloSettings.vue'

// 具名导出：名字必须与 manifest 里的 component 一致
export { HelloPage, HelloWidget, HelloWorkTab, HelloSettings }

export default definePlugin({
  activate(ctx) {
    ctx.log.info('hello 插件已激活', { appVersion: ctx.appVersion })
    // 订阅宿主事件（宿主停用时兜底回收；也可以保存返回值自行取消）
    ctx.events.on('theme.changed', (payload) => ctx.log.info('主题变了', payload))
  },
  deactivate() {
    // 清理插件自己创建的定时器 / 全局监听
  },
})
```

### 3.2 共享依赖（import map）——插件不能打包自己的 Vue

宿主在 `index.html` 里注入 import map，把下面这些裸模块名映射到 `plugin-shared.js`（开发模式是
`/src/plugin-shared.ts`），它 re-export 宿主的同一份实例：

```
vue  vue-router  pinia  naive-ui  @wailsio/runtime  silverroom-plugin-api  silverroom-ui
```

插件构建时必须把它们标成 `external`，产物里保留 `import { ref } from 'vue'` 这类裸导入：

```ts
// vite.config.ts（Vite 库模式，单文件 ESM；示例完整配置见 plugin-samples/example.clock/vite.config.ts）
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  plugins: [vue()],
  build: {
    cssCodeSplit: false,
    lib: { entry: 'src/index.ts', formats: ['es'], fileName: () => 'dist/index.js', cssFileName: 'style' },
    rollupOptions: {
      external: ['vue', 'vue-router', 'pinia', 'naive-ui', '@wailsio/runtime', 'silverroom-plugin-api', 'silverroom-ui'],
      output: { assetFileNames: 'dist/[name][extname]' }, // 让 CSS 落在 dist/style.css
    },
  },
})
```

- `silverroom-plugin-api` 导出 `definePlugin` / `getPluginContext` 及类型（`PluginContext`、`SilverRoomPlugin`、`PluginManifest` 等）；
- `silverroom-ui` v1 导出宿主控件 `SegmentedControl`（props：`modelValue`、`options: { value, label, icon?, disabled? }[]`、
  `ariaLabel?`、`size?: 'medium' | 'large'`、`block?`、`disabled?`；事件：`update:modelValue` / `change`）；
- `naive-ui` 是宿主共享的常用组件子集（`NButton`、`NCard`、`NSwitch`、`NInput`、`NSelect`、`NModal` 等，
  完整列表见 `frontend/src/plugin-shared.ts`）——不要依赖内部未列出的 API（如 props 等工具导出）。
- **不要**在插件里 `import 'vue/dist/...'` 或打包 `vue`；否则会得到两份实例，composition API 会报错。
- 入口模块只应包含静态 `import`（Vite 库模式单文件产物）；不要依赖运行期相对路径动态 import 其它 chunk。

### 3.3 样式

- 样式走 `manifest.style`（构建到 `dist/style.css`），宿主用 `<link>` 注入；类名统一带插件前缀（示例用 `exclock-*`）。
- 颜色用宿主 CSS token（`--color-bg-primary`、`--color-bg-secondary`、`--color-bg-tertiary`、`--color-bg-card`、
  `--color-text-primary/secondary/tertiary`、`--color-brand-text`、`--color-primary`、`--color-border-light`、
  `--color-danger`、`--motion-fast`、`--ease-enter` 等），不要硬编码主题色，否则深浅主题切换会不协调。
- 宿主组件按 `@container` 做响应式（设置页分组在 `settings-section` 容器里），插件样式也建议用容器查询。

### 3.4 图标

- manifest 贡献项里的 `icon` 使用 `i-lucide-*` 类名（如 `i-lucide-clock`）。这些类名不在宿主源码里，
  宿主会在注册插件时从本地 `@iconify/json` 的 lucide 集合按需生成样式规则，**运行时离线可用**。
- manifest 顶层 `icon` 是插件包内的图片文件路径（显示在设置页插件列表），不是类名。
- 插件组件模板里也可以自己用内联 SVG / 自己的 CSS；不要假设插件模板里的 `i-lucide-*` 类会被宿主生成。

---

## 4. PluginContext（`getPluginContext()` / `activate(ctx)`）

| API | 说明 | 需要权限 |
| --- | --- | --- |
| `ctx.pluginId` / `ctx.apiVersion` / `ctx.appVersion` | 插件 id、接口版本（`1.0.0`）、宿主版本（`0.2.0-beta`） | 无 |
| `ctx.ui.navigate(path)` | 用宿主路由跳转 | 无 |
| `ctx.ui.toast.success/error/warning/info(message, { description? })` | 宿主 toast | 无 |
| `ctx.ui.openExternal(url)` | 用系统默认浏览器打开 http/https 链接 | 无 |
| `ctx.storage.get/set/remove(key)` | 读写 `plugin-data/<id>.json` 里的一个键（值按 JSON 序列化） | `storage` |
| `ctx.events.on(name, handler)` | 订阅宿主事件，返回取消订阅函数 | `events` |
| `ctx.host.invoke(action, payload)` | 调用宿主能力（见 §5） | 见动作表 |
| `ctx.log.info/warn/error(message, detail?)` | 写入应用日志（`logs/YYYY-MM-DD.log`，`[plugin:<id>]` 分类） | 无 |

- 每次调用都会实时校验权限：**未声明**或**在设置页被撤销**的权限会让对应调用立刻报错（无需卸载插件）。
- 在插件组件 setup / 生命周期里调用 `getPluginContext()`（宿主通过 provide/inject 注入）；
  在 `activate` 与 `events.on` 回调里也能直接调用（宿主会维护当前活动上下文）。
  组件外自己起的 `setTimeout` 回调里不要依赖 `getPluginContext()`，请直接把 `ctx` 闭包进去。
- `deactivate` 里请清理自己创建的定时器 / 全局监听 / DOM；`events.on` 的取消函数与 `ctx.storage` 由宿主兜底回收。

### 组件 props 约定（只增不改）

- 页面 / 设置分组 / 作品 tab 没有**必填** props。
- 作品 tab 组件会收到可选 props `source`、`workId`（当前作品），可直接声明 `defineProps<{ source?: string; workId?: string }>()`；
  也可用 `ctx.host.invoke('library.get', { source, workId })` 读取完整作品详情。
- 首页组件会收到可选 props `w`（1 或 2 列）、`h`（1–4 行），代表宿主分配的只读尺寸（不要试图改它）。
- 页面 / 设置分组 / 作品 tab 组件不需要自己套页面外壳；设置分组由宿主统一加卡片壳（标题 / 图标 / 折叠），
  插件组件只渲染内容。

---

## 5. 宿主动作 `ctx.host.invoke(action, payload)`

| 动作 | 权限 | payload | 返回 |
| --- | --- | --- | --- |
| `host.info` | 无 | —— | `{ pluginId, apiVersion, appVersion }` |
| `library.list` | `host.library.read` | `{ source?, keyword? }` | `LibraryWorkSummary[]`：`{ source, workId, name, maker?, coverUrl?, playStatus?, metrics? }` |
| `library.get` | `host.library.read` | `{ source, workId }` | 作品详情（与 `/works` 的 WorkMeta 同结构） |
| `todo.list` | `host.todo.read` | —— | `Todo[]`：`{ id, title, description?, completed, sortOrder, createdAt, updatedAt }` |
| `todo.add` | `host.todo.write` | `{ title, description? }` | `Todo` |
| `todo.update` | `host.todo.write` | `{ id, title?, description?, completed? }` | `Todo` |
| `todo.remove` | `host.todo.write` | `{ id }` | `{ ok: true }` |
| `stats.overview` | `host.stats.read` | `{ from?, to?, source? }` | 统计总览（宿主 `PlayOverview` 结构） |
| `stats.dayTotals` | `host.stats.read` | `{ from?, to?, source? }` | `{ day, seconds }[]` |
| `http.request` | `network` | `{ url, method?, headers?, body?, timeoutMs? }` | `{ status, headers, body }` |

- 日期 `from` / `to` 是本地日期 `YYYY-MM-DD`（闭区间；空串 = 不限）。`source` 空串 = 所有来源。
- `http.request` 只允许 http/https，必须命中 manifest 的 `network.hosts` 白名单（精确主机或 `*.example.com` 子域）；
  走宿主的代理配置（设置 → 网络，跟随系统代理 / 手动 / 直连），超时上限 30 秒，响应体上限 10 MB；
  重定向目标也会二次校验白名单。`method` 支持 GET/POST/PUT/PATCH/DELETE/HEAD/OPTIONS。
- `library.list` 的 `coverUrl` 使用作品元数据里的来源封面 URL；`metrics` 目前提供
  `{ playSeconds, userRating, webRating }`。
- `todo.add/update/remove` 与宿主 UI 共用同一套服务，成功后宿主会广播 `todo.changed` 事件。

---

## 6. 宿主事件（`ctx.events.on(name, handler)`）

| 事件名 | payload |
| --- | --- |
| `app.ready` | `{ appVersion }`（所有已启用插件激活完成后广播一次） |
| `theme.changed` | `{ themeId, isDark }` |
| `todo.changed` | `{ ids?: number[] }` |
| `library.updated` | `{ source, workId }` |
| `game.launched` | `{ source, workId }` |
| `game.exited` | `{ source, workId, seconds }` |
| `screenshot.saved` | `{ source, workId, path, name }` |

- 事件名与 payload 只增不改；订阅需要 `events` 权限，运行期撤销 `events` 后后续事件派发会跳过该插件。
- 插件在 `activate` 里订阅时，`app.ready` 会在全部插件激活完成后才发出，不会漏。
- 事件回调抛错会被宿主捕获写入日志，不影响其它订阅者。

---

## 7. 权限、信任与安全边界

- 插件与宿主在**同一页面、同一进程**运行（同页面 JS，安装即信任）：插件能访问页面 DOM 与宿主状态；
  `manifest.permissions` 是运行期约定 + 宿主校验，**不是安全沙箱**。
- 所以：
  - 新插件默认禁用；设置页启用前弹出信任提示并列出它声明的权限；
  - 设置页可对每个已声明权限逐项开关（撤销 / 恢复立即生效）；
  - 只启用你信任来源的插件；不要从不可信来源下载插件。
- v1 不开放：游戏启动/状态、剪贴板、系统通知、文件系统访问、外部数据源贡献；
  强隔离形态（iframe / 子进程）留待后续，不改变本接口。
- 插件数据按 id 隔离（`plugin-data/<id>.json`），宿主使用临时文件 + rename 原子落盘；卸载时随插件目录一起清理。

---

## 8. 生命周期与调试

- 启动时宿主扫描 `<数据目录>/plugins/*/manifest.json`，校验通过且 `enabled=true` 的插件会被加载：
  读取入口与样式 → 注册贡献项 → 调用 `activate(ctx)`（**10 秒超时**；抛错或超时会被记日志并自动禁用该插件）。
- `deactivate()` 在禁用 / 重载 / 卸载时调用（5 秒超时）；宿主随后回收其贡献项、路由、事件订阅、样式与 Blob URL。
- 重载 = 停用 + 重新扫描 + 启用；卸载 = 停用 + 删除插件目录 / 数据文件 / 状态记录。
- 布局偏好（侧栏顺序显隐、首页组件位置尺寸、作品 tab、设置分组顺序）保存在 `app_settings` 的 `ui.layout`：
  插件禁用时其贡献项不渲染，但布局偏好**保留**，重新启用后恢复。
- 常见排错：
  - 设置页显示「清单无效」+ 原因：按提示改 `manifest.json`，点「重新检测」；
  - 启用后报「缺少组件导出 X」：检查入口模块是否 `export` 了 manifest 里 `component` 指定的名字；
  - 报 `Failed to resolve module specifier "vue"` 或 Vue 运行时警告：插件构建没有把 `vue` 等标成 `external`；
  - 样式不生效：确认 `manifest.style` 指向 `dist/style.css` 且构建产物里存在该文件；
  - 图标不显示：贡献项 `icon` 用 `i-lucide-*` 且拼写存在；插件组件内部图标请自带 SVG / 自己的 CSS；
  - 卡住：看 `logs/YYYY-MM-DD.log` 里 `[plugin]` / `[plugin:<id>]` 记录。
- 开发流程建议：改源码 → `npm run build:example-plugin`（或自己的构建脚本输出到 `plugins/<id>/`）→
  设置页点「重载」（或「重新检测」）→ 看效果。目前没有开发目录与自动热重载（目录口径只有 `<数据目录>/plugins/`）。

---

## 9. 版本与兼容

- `manifest.schemaVersion` 固定 `1`；兼容性由 `engines.silverroom` 语义化范围判断
  （支持 `^`、`~`、`>=`、`<=`、`>`、`<`、`=`、`*` 与空格分隔的 AND 组合；`-beta` 等预发布后缀忽略）。
- 宿主通过 `ctx.apiVersion` 暴露接口版本（当前 `1.0.0`）；契约只增不改。
- 当前 `ctx.appVersion` / `host.info.appVersion` 为 `0.2.0-beta`（应用长期为 beta 版本）。
- manifest 里的未知字段与未知贡献键会被忽略，旧宿主不会因为新字段拒绝加载（前提是引擎范围允许）。

---

## 10. 示例插件代码导览

源码：`frontend/plugin-samples/example.clock/`

| 文件 | 演示内容 |
| --- | --- |
| `manifest.json` | 页面 / 首页组件 / 作品 tab / 设置分组 / 主题 + 权限声明 |
| `src/index.ts` | `definePlugin`、具名导出组件、`activate` 里订阅 `theme.changed` |
| `src/ClockWidget.vue` | 首页组件：读可选 props `w` / `h`、`ctx.host.invoke('todo.list')`、`ctx.events.on('todo.changed')` |
| `src/ClockPage.vue` | 插件页面：`silverroom-ui` 的 `SegmentedControl`、`naive-ui` 的 `NSwitch`、`ctx.storage` 计数、事件订阅 |
| `src/WorkClockTab.vue` | 作品 tab：可选 props `source` / `workId`、`ctx.host.invoke('library.get')`、`library.updated` |
| `src/ClockSettings.vue` | 设置分组：读写 `ctx.storage` 的设置，改完即时影响其它组件 |
| `src/settings.ts` | 共享设置读写与时间格式化工具 |
| `src/plugin-api.d.ts` | 本地模块声明，让编辑器认识 `silverroom-plugin-api` / `silverroom-ui` |

### 进一步学习（外部资料）

- VS Code 扩展机制（声明式清单 + contribution points + activate/deactivate + Extension Host）：
  <https://code.visualstudio.com/api/get-started/extension-anatomy>、
  <https://code.visualstudio.com/api/references/contribution-points>、
  <https://code.visualstudio.com/api/advanced-topics/extension-host>
- Obsidian 最小插件（`manifest.json` + 单 JS 入口 + `onload`）：
  <https://github.com/obsidianmd/obsidian-sample-plugin>、
  <https://docs.obsidian.md/Plugins/Getting+started/Build+a+plugin>
- Wails v3 同类实现：<https://github.com/parieses/quickdock>（三种运行时 + 声明式权限，中文开发指南）、
  <https://github.com/Mr-zj388/qisheng>（微内核 + import map 前端微插件 + 进程外插件）、
  <https://github.com/lian-yang/ltools>（进程内插件接口最小骨架）
- 前端运行时加载：<https://runtime-module-composition.dev/>、<https://github.com/hllshiro/vue-plugin-architecture>
  （import map 共享 Vue 单实例 + 动态 import 插件）
- 后端隔离（后续演进）：<https://github.com/hashicorp/go-plugin>、<https://github.com/dop251/goja>、
  <https://github.com/tetratelabs/wazero>
