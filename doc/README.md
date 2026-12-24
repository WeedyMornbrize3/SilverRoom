# SilverRoom 源码文档索引

Wails v3 (Go) + Vue 3 + Pinia + UnoCSS + naive-ui 桌面应用。`doc/` 存放模块速查；**现状与关键口径以根目录 [`PROJECT_CONTEXT.md`](../PROJECT_CONTEXT.md) 为准**。

| 文档 | 内容 |
| --- | --- |
| [code-standards.md](./code-standards.md) | 代码规范唯一入口：注释规范、分层与依赖、命名、错误处理、组件与样式归属、声明与实现分离 |
| [backend.md](./backend.md) | Go 后端：数据库层、服务层、数据模型 |
| [frontend.md](./frontend.md) | 前端：路由、Pinia store、组件、composable、API 封装 |
| [styles.md](./styles.md) | 主题（四色主题推导）、UnoCSS 规则 / shortcuts、global.css 约定 |
| [conventions.md](./conventions.md) | 构建命令、依赖版本锁、目录约定、注意事项 |
| [steam-api.md](./steam-api.md) | Steam 公开接口清单（2026-11-22 实测） |
| [i18n-migration.md](./i18n-migration.md) | i18n 迁移调研（带日期的调研快照） |
| [plugin-architecture.md](./plugin-architecture.md) | 插件化调研与学习资料（现有实现、运行时加载技术、分阶段落地方案） |
| [plugin-interface.md](./plugin-interface.md) | 插件接口 v1 定稿（包结构、manifest、PluginContext、host.invoke、权限、事件、版本与信任策略） |
| [plugin-development.md](./plugin-development.md) | 插件开发教程：构建与加载、manifest、PluginContext / host.invoke / 事件、示例插件与调试 |

## 目录速查

```
main.go                        应用入口 / 依赖注入 / 窗口创建（embed frontend/dist）
internal/model/                数据结构（Todo / Library / PlayStats / SavePath）
internal/database/             SQLite 执行层与仓储（todo、library_works、play_time、save_paths、app_settings 等）
internal/service/              业务服务（Todo / Window / Library / MetaApi / Scan / Dialog / Game / Screenshot / Stats / Save / Settings）
frontend/src/router/           路由表（hash）
frontend/src/stores/           Pinia 状态（App / Sidebar / Theme / todo / meta / library / scan / stats / workPlayStats / autoHeight）
frontend/src/services/         Wails 绑定封装（xxxService.ts 声明 + xxxService.impl.ts 实现）+ sources.ts 数据源元数据表
frontend/src/views/            页面（Home / Setting / Library / Works / Stats；路由与侧栏由 extensions 注册表生成）
frontend/src/composables/      可复用逻辑（useLibraryFilter / useLibrarySearch / useGameStatusPolling / useResizeObserver /
                               useStatsSplit / useWorkPalette / useWorkHeroImage / useWorkInfo / useChartReplay）
frontend/src/components/       组件（layout / ui / meta / works / library / stats / todo / settings）
frontend/src/utils/            工具（storage / ripple / scrollFade / dropdownMenu / toast / metaFormat / statsChart / chartColors / chartOptions / statsFormat / echartsSetup / color / clipboard / externalLink / motion）
frontend/src/styles/           四色主题 + 推导 + naive 主题覆盖 + global.css
frontend/bindings/             自动生成，勿手改
frontend/uno.config.ts         UnoCSS 规则与 shortcuts
```

## 数据流

```
Vue 组件 → stores/*.ts → services/*.ts → bindings/…/*.ts
        → Go service（internal/service/…）→ database（internal/database/…）→ SQLite（SilverRoomDB.db）
```

- 唯一状态层：Pinia stores；唯一网络/Wails 入口：services。
- 大页面（Library / Works / Stats）由子组件 + composable 组成，views 只负责排布与编排。
- 元数据多源：`getMeta/sources.go` 注册表（DLsite / Steam / VNDB / Bangumi / Hikarinagi），主源优先、只补空值。
