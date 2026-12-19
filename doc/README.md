# SilverRoom 源码文档索引

Wails v3 (Go) + Vue 3 + Pinia + UnoCSS + naive-ui 桌面应用。`doc/` 存放模块速查；**现状与关键口径以根目录 [`PROJECT_CONTEXT.md`](../PROJECT_CONTEXT.md) 为准**（2026-12-19 重写）。

| 文档 | 内容 |
| --- | --- |
| [backend.md](./backend.md) | Go 后端：数据库层、服务层、数据模型（部分行号可能滞后，以源码为准） |
| [frontend.md](./frontend.md) | 前端：路由、Pinia store、组件、composable、API 封装（2026-12-19 更新） |
| [styles.md](./styles.md) | 主题（四色主题推导）、UnoCSS 规则 / shortcuts、global.css 约定（2026-12-19 更新） |
| [conventions.md](./conventions.md) | 构建命令、依赖版本锁、目录约定、注意事项 |
| [steam-api.md](./steam-api.md) | Steam 公开接口清单（2026-11-22 实测） |

## 目录速查（2026-12-19 整理后）

```
main.go                        应用入口 / 依赖注入 / 窗口创建（embed frontend/dist）
internal/model/                数据结构（Todo / Library / PlayStats）
internal/database/             SQLite 执行层与仓储（todo、library_works、play_time、stats）
internal/service/              业务服务（Todo / Window / Library / MetaApi / Scan / Dialog / Game / Stats）
frontend/src/router/           路由表（hash）
frontend/src/stores/           Pinia 状态（App / Sidebar / Theme / todo / meta / library / scan / stats / workPlayStats）
frontend/src/services/         Wails 绑定封装 + sources.ts 数据源元数据表
frontend/src/views/            页面（Home / Todo / Setting / Library / Works / Stats）
frontend/src/composables/      可复用逻辑（useLibraryFilter / useLibrarySearch / useGameStatusPolling / useResizeObserver /
                               useStatsSplit / useWorkPalette / useWorkHeroImage / useWorkInfo）
frontend/src/components/       组件（layout / ui / meta / works / library / stats / todo / settings）
frontend/src/utils/            工具（storage / ripple / scrollFade / dropdownMenu / toast / metaFormat / statsChart / chartColors / chartOptions / statsFormat / echartsSetup / color / clipboard）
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
- 大页面（Library / Works / Stats）已拆成子组件 + composable，views 只负责排布与编排。
- 元数据多源：`getMeta/sources.go` 注册表（DLsite / Steam / VNDB），主源优先、只补空值。
