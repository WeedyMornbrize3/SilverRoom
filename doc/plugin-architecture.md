# 插件化调研与学习资料

> 调研快照：面向 SilverRoom（Wails v3 + Vue 3 + Go）的插件化可行性。先看现有实现怎么做的，再看能用的技术和学习路径，最后是本项目的分阶段落地方案。
> 当前状态：v1 插件框架已按 [`plugin-interface.md`](./plugin-interface.md) 落地；插件开发、构建、示例与调试见 [`plugin-development.md`](./plugin-development.md)。

## 1. 结论先行

- Wails v3.1.0 没有运行时插件加载 API。PR #3570 用 service 体系取代了早期插件架构，Go 侧「插件」只能编译期注册（`application.NewService`）或自己实现。
- Go 标准库 `plugin` 包只支持 Linux / FreeBSD / macOS，Windows 不可用；官方建议复杂场景改用进程间通信（IPC）。
- 桌面应用的成熟做法分两类：
  - **声明式扩展点 + 宿主 API**（VS Code、Obsidian、Figma、Chrome 扩展）：`manifest` 声明「贡献了什么」，加载器按需激活，插件通过宿主 API 做事。
  - **微内核 + 进程隔离**（qisheng、QuickDock 的 native 插件）：插件跑在子进程里，用 gRPC / JSON-RPC 与宿主通信，权限由清单声明、宿主运行期校验。
- 前端运行时加载有成熟路线：manifest + `import map` / `dynamic import` + `defineAsyncComponent`；或 `vue3-sfc-loader` 直接加载 `.vue` 源文件。
- SilverRoom 建议先做「内部模块化 + 扩展点注册表」（无第三方代码加载），接口、清单、权限模型按外部插件标准设计，再视需要开第二阶段的本地插件目录。

## 2. 现有实现（按参考价值排序）

### 2.1 Wails 生态内

| 项目 | 技术栈 | 插件机制 | 可借鉴点 |
| --- | --- | --- | --- |
| [lian-yang/ltools](https://github.com/lian-yang/ltools) | Wails v3 + React + Vite | Go 接口 `Plugin`：`Metadata()` / `Init` / `ServiceStartup` / `ServiceShutdown` / `Enabled` / `SetEnabled`；`PluginMetadata` 含 `id/name/version/type/state/permissions/showInMenu/hasPage/pinned/usageCount` 等；内置插件 21 个，全部编译期注册；插件各自是 Wails service | 插件清单字段、启停开关、是否显示在侧栏（`ShowInMenu`）、页面生命周期（`OnViewEnter`/`OnViewLeave`）、权限枚举 |
| [parieses/quickdock](https://github.com/parieses/quickdock) · 插件仓库 [quickdock-plugins](https://github.com/parieses/quickdock-plugins) | Wails v3 + Vue 3 | 三种运行时：`none` 纯前端、`goja` 内嵌 JS 沙箱、`native` 独立子进程；通信 JSON-RPC 2.0；34 个 Host API / 14 组能力；权限声明式校验（文件 scope、网络白名单、剪贴板、进程等）；插件目录 `~/.quickdock/plugins/<id>/`；插件市场在线安装 | 最接近 SilverRoom 的形态：Vue 前端 + 本地插件目录 + 三种隔离等级 + 权限能力组 + 插件市场；首页总览卡片可自定义显隐与排序 |
| [Mr-zj388/qisheng](https://github.com/Mr-zj388/qisheng) · [架构说明](https://raw.githubusercontent.com/Mr-zj388/qisheng/main/docs/architecture.md) | Wails v3 + React + Vite | 「一切皆插件」微内核：清单声明服务、依赖、权限、配置 schema、钩子、前端包；进程内 `inprocgrpc` 与进程外 HashiCorp `go-plugin`（双向 TLS）共用 gRPC 契约；每个插件前端独立 Vite 构建 + `//go:embed`，外壳按清单 + **import map** 动态加载，React Router 首访补路由；扩展点（多提供方）、事件、钩子、依赖环检查、退避重启 | 前端微插件（import map + 按需加载）、清单静态声明路由与前端包、依赖/扩展点模型、外部插件只能进程外运行 |

### 2.2 桌面与编辑器标杆

| 项目 | 插件机制 | 关键文档 |
| --- | --- | --- |
| VS Code | `package.json` 作为清单，`contributes` 声明扩展点（commands / views / viewsContainers / menus / configuration / languages / themes…），`activationEvents` 控制按需激活，入口导出 `activate` / `deactivate`；扩展运行在独立 Extension Host 进程，通过 `vscode.*` API 操作界面 | [Extension Anatomy](https://code.visualstudio.com/api/get-started/extension-anatomy)、[Contribution Points](https://code.visualstudio.com/api/references/contribution-points)、[Extension Manifest](https://code.visualstudio.com/api/references/extension-manifest)、[Extension Host](https://code.visualstudio.com/api/advanced-topics/extension-host) |
| Obsidian | 插件目录 `VaultFolder/.obsidian/plugins/<id>/`，放 `manifest.json` + `main.js`（TS 编译产物）+ `styles.css`；`Plugin` 子类在 `onload` 里 `addRibbonIcon` / `addCommand` / `registerView` / `addSettingTab`；社区插件列表与审核 | [obsidian-sample-plugin](https://github.com/obsidianmd/obsidian-sample-plugin)、[obsidian-api](https://github.com/obsidianmd/obsidian-api)、[Build a plugin](https://docs.obsidian.md/Plugins/Getting+started/Build+a+plugin) |
| Figma | `manifest.json` 声明插件；主代码运行在无 DOM 的 JS 沙箱（无 `fetch`/DOM），需要界面时 `figma.showUI()` 开 iframe，两边用 `postMessage` 通信；清单里声明 `networkAccess` 域名白名单 | [How Plugins Run](https://developers.figma.com/docs/plugins/how-plugins-run/)、[Plugin Manifest](https://developers.figma.com/docs/plugins/manifest/) |
| Chrome 扩展 | `manifest.json` 声明 `background` service worker、`content_scripts`、权限；content script 运行在隔离世界，通过消息与扩展通信 | [Content scripts](https://developer.chrome.com/docs/extensions/develop/concepts/content-scripts) |
| Home Assistant | 前端自定义卡片：页面运行时加载一个自定义元素（Web Component）脚本，卡片向 `window.customCards` 注册自己即可出现在卡片选择器 | [Custom card](https://developers.home-assistant.io/docs/frontend/custom-ui/custom-card/) |

### 2.3 前端运行时加载技术

| 技术 | 作用 | 文档 / 仓库 |
| --- | --- | --- |
| `defineAsyncComponent` | 按需异步加载组件（配合动态 `import()`） | [Vue API](https://vuejs.org/api/general.html#defineAsyncComponent) |
| 渲染函数 `h()` | 插件只提供 render 函数、不依赖模板编译，组件交给宿主 Vue 渲染 | [Render Functions](https://vuejs.org/guide/extras/render-function.html) |
| `vue3-sfc-loader` | 浏览器端直接加载 `.vue` 源文件（运行时编译 SFC，无需构建） | [FranckFreiburger/vue3-sfc-loader](https://github.com/FranckFreiburger/vue3-sfc-loader) |
| Module Federation | 多个独立构建的前端应用共享模块、运行时组合 | [originjs/vite-plugin-federation](https://github.com/originjs/vite-plugin-federation) |
| import map | 用浏览器原生机制把 `vue` 等共享模块映射到宿主同一份实例；qisheng 即用此法 | 见 qisheng 架构文档；[import map](https://developer.mozilla.org/docs/Web/HTML/Element/script/type/importmap) |

### 2.4 Go 后端隔离技术

| 技术 | 隔离度 | 依赖 | 适用 |
| --- | --- | --- | --- |
| 编译期 Go 接口（ltools 模式） | 无（同进程） | 无 | 内部模块化、内置功能拆成插件 |
| `goja` 内嵌 JS 沙箱（QuickDock 模式） | 中（同进程，靠 Host API 收口） | [dop251/goja](https://github.com/dop251/goja) | 轻量脚本插件、声明式数据源脚本 |
| 独立子进程 + JSON-RPC / gRPC（QuickDock native / qisheng） | 高（崩溃、权限、语言都能隔离） | [hashicorp/go-plugin](https://github.com/hashicorp/go-plugin) 或自己写 JSON-RPC | 外部数据源、复杂业务插件 |
| WASM（wazero） | 高（沙箱内） | [tetratelabs/wazero](https://github.com/tetratelabs/wazero) | 跨语言插件、强隔离，但生态与调试成本高 |
| Go `plugin`（.so） | 无（同进程共享内存） | 标准库 | **Windows 不可用**，不选；见 [pkg.go.dev/plugin](https://pkg.go.dev/plugin) |

## 3. 学习路径

1. **先读概念**：VS Code [Extension Anatomy](https://code.visualstudio.com/api/get-started/extension-anatomy)（manifest / activation / API 三件套）→ [Contribution Points](https://code.visualstudio.com/api/references/contribution-points)（如何用声明式 JSON 扩展视图、命令、菜单、设置）。
2. **看一个最小运行时插件**：[obsidian-sample-plugin](https://github.com/obsidianmd/obsidian-sample-plugin)，理解 `manifest.json` + 单 JS 入口 + `onload` 注册视图/命令/设置页。
3. **看 Wails v3 同类实现**：QuickDock 的「插件生态」章节（三种运行时、权限、Host API、插件目录），再翻 [quickdock-plugins](https://github.com/parieses/quickdock-plugins) 的 `plugin.json` 与开发文档。
4. **看微内核与前端微插件**：qisheng 的 [architecture.md](https://raw.githubusercontent.com/Mr-zj388/qisheng/main/docs/architecture.md)（重点：清单声明、import map 加载前端包、扩展点与依赖、进程外插件）。
5. **前端加载实验**：Vue 的 `defineAsyncComponent` + `h()`；需要直接跑 `.vue` 时看 `vue3-sfc-loader`；复杂场景看 Module Federation。
6. **后端扩展选型**：`hashicorp/go-plugin` 的 README 与 examples（gRPC + TLS 子进程）；`goja` 的 README（Go 值 ↔ JS 值、中断与超时）；WASM 先了解 `wazero`。
7. **自己动手**：用本文 §4 的清单结构在 SilverRoom 里注册一个小页面 / 首页组件 / 数据源，跑通再考虑外部插件。

## 4. SilverRoom 落地方案

### 4.1 第一阶段：内部模块化 + 扩展点（本轮）

- 统一清单类型 `ExtensionManifest`：
  - `id`、`kind`（`page` / `home-widget` / `work-tab` / `settings-section` / `theme` / `source`）、`title`、`icon`、`order`、`enabled`、`component`（前端）/ `handler`（后端）。
  - 用户偏好（顺序、显隐、尺寸）存 `app_settings`，只存 id 列表；代码里的清单是唯一事实源，新增扩展自动出现。
- 前端注册表（`frontend/src/extensions/`）：`registerPage` / `registerHomeWidget` / `registerWorkTab` / `registerSettingsSection` / `registerTheme`，内置页面、首页组件、作品 tab、设置分组全部改为注册；路由与侧栏菜单由注册表生成。
- 后端注册表：数据源 `SourceAdapter` 已按来源注册（`internal/service/getMeta/sources.go`），本轮把前端 `LIBRARY_SOURCES` 改成从后端状态接口读取，顺序/启用仍走 `sources.config`；预留外部数据源适配接口。
- 对外只暴露声明文件（`extension.ts` 类型 + 空实现按 code-standards §3 注明「暂未实现」）。

### 4.2 第二阶段：本地插件目录（后续）

- 目录：`<当前数据目录>/plugins/<id>/`（`manifest.json` + `dist/index.js` + 可选 `dist/style.css` / `assets/`）；插件数据独立 JSON `<当前数据目录>/plugin-data/<id>.json`。
- 清单元数据 + 贡献项声明，入口默认导出 `definePlugin({ activate, deactivate })`，组件用具名 export；宿主用 **import map** 共享 `vue` / `vue-router` / `pinia` / `naive-ui` / `@wailsio/runtime` / `silverroom-plugin-api` / `silverroom-ui`，首次渲染时懒加载组件。
- 插件能力走 `ctx.host.invoke('域.方法', payload)`：v1 只开放游戏库只读、待办读写、统计只读、宿主代理 HTTP；权限在 `manifest.permissions` 声明并由宿主强校验、可逐项撤销；事件经 `ctx.events.on` 订阅。
- 完整契约（manifest 字段、`PluginContext`、动作表、事件、权限、版本与信任策略）以 [`plugin-interface.md`](./plugin-interface.md) 为准；外部数据源插件不在 v1 范围，后续单独定协议。
- 信任边界：插件与宿主同进程 / 同页面时不做强隔离，安装即信任；需要强隔离才上 iframe 或子进程。

### 4.3 插件可以控制什么

| 区域 | 第一阶段（注册表） | 第二阶段（外部插件） |
| --- | --- | --- |
| 侧栏导航 / 页面 | 排序、显隐、新增内置页面 | 新增页面与路由（含参数段）、图标、排序显隐 |
| 首页组件 | 排序、增删、宽高持久化 | 插件提供首页组件卡片 |
| 作品详情 tab | 排序、显隐 | 插件新增 tab 与内容 |
| 设置页分组 | 排序、显隐 | 插件新增设置分组，值存插件命名空间 |
| 数据源 | 注册表驱动 + 排序/启用 | v1 不开放外部插件数据源，后续单独定协议 |
| 主题 | 内置四色主题可扩展 | 插件贡献主题（CSS 变量 + token） |
| 组件排版 | 首页宽高、各页容器布局由注册表/用户偏好控制 | 插件页面自行排版，遵循宿主 token |

## 5. 风险与边界

- 同进程 JS 插件没有安全隔离：能访问 DOM 与宿主状态，只能靠审核与权限约定。
- 运行时加载的插件不能各带一份 Vue：composition API 依赖宿主实例，必须共享宿主 Vue（import map / 全局注入）。
- 外部插件进程的崩溃、超时、清理需要 Job Object 绑定进程树（qisheng 的做法）。
- 数据源涉及 OAuth / 凭据时，第三方插件不应直接拿到宿主凭据；先只开放无凭据源或由宿主代理授权。
