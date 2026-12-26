<div align="center">

# SilverRoom

**Wails v3 + Vue 3 + UnoCSS + naive-ui + SQLite 桌面应用**

本地优先的个人游戏库 / 游玩时长分析 / 待办工具（练手与学习项目）。

</div>

---

## 项目简介

SilverRoom 是一个基于 **Wails v3** 的 Windows 桌面应用（原名 WeedyBox）。
后端 Go 直连本地 SQLite（`SilverRoomDB.db`，位于可执行文件同目录；纯 Go、无需 CGO），
前端 Vue 3 + Pinia + UnoCSS + naive-ui + ECharts，界面为无边框窗口 + 自绘标题栏。

## 功能

- **首页 `/`**：固定两列布局（左 3 : 右 2）——左上最近游玩 hero（复用游戏库 hero，不带封面）、
  左下应用启动时长热力图（最近一年 SilverRoom 自身运行时长）、右侧 TODO；铺满内容区、页面不滚动，
  TODO 内部滚动；内容区宽度 ≤720px 时按 hero → 热力图 → TODO 单列堆叠；不提供组件添加 / 隐藏 / 拖拽 / 缩放。
- **游戏库 `/library`**：封面网格 + hero 最近游玩队列；搜索 / 筛选（数据源、游玩状态、标签 AND/OR、添加时间、排序）；批量选择与删除；
  添加游戏（手动搜索 DLsite/Steam/VNDB、扫描本地文件夹 / Steam 库、拖入 exe）；封面右键菜单（启动 / 状态 / 换图 / 裁剪封面 / 删除）；
  封面裁剪（2:3）与本地缓存。
- **作品详情 `/works`**：全幅 hero（动态配色 + 用户/网络评分）、吸顶 tab（作品信息 / 游戏统计 / 启动设置 / 编辑 / 截图）；
  左栏作品信息 / 库与游玩 / 标签 / 同社团 / VNDB 制作信息；简介与短评；游戏启动（Steam 或 exe）、运行状态 5 秒轮询、启动后自动记录游玩时长；
  hero 更换与裁剪（原图自动备份）、VNDB 补缺。
- **数据分析 `/stats`**：本周 / 本月 / 今年 / 全部 / 自定义区间 + 来源过滤；总览五格；单日运行时长（柱状 / 热力图）；
  标签分布（饼图 / 词云）| 时长占比；时间运行分析（24 小时 / 周一至周日）| 最长游戏时长排名（可拖 split）。
- **待办（首页右侧）**：新增 / 完成 / 删除、描述、整卡拖拽排序、筛选（完成状态 / 时间）、草稿保留、统计；无独立 `/todo` 路由。
- **设置 `/settings`**：外观（明暗模式 / 主题模式 / 四色主题与自定义配色）、通用（关闭行为、语言（占位）、标签显示数量、版本）、
  网络（代理）、数据源（启停 / 补源顺序 / Bangumi 与 Hikarinagi 授权状态）、存储（缓存清理）、日志。
- **通用交互**：全站按钮 / 下拉点击波纹与按压缩放、滚动边缘渐隐、容器查询响应式、naive-ui 统一主题。

## 技术栈

| 层 | 技术 |
| --- | --- |
| 桌面框架 | Wails v3（`v3.1.0`） |
| 后端 | Go 1.26+、SQLite（Wails 内置 sqlite 服务） |
| 前端 | Vue 3.5 + Vue Router 4 + Pinia + naive-ui 2.45 + echarts 6 / vue-echarts 8 + vue-advanced-cropper |
| 样式 | UnoCSS 66（presetUno / presetAttributify / presetIcons） |
| 构建 | Vite 8（锁 `~8.2.2`）+ vue-tsc |

## 环境要求

| 依赖 | 版本 | 说明 |
| --- | --- | --- |
| [Go](https://go.dev/dl/) | **1.26+** | `go.mod` 要求 `go 1.26.0`（Wails v3.1.0 强制） |
| [Node.js](https://nodejs.org/en/download/) | 20+（开发用 v24） | 需带 npm |
| [Wails3 CLI](https://v3.wails.io/quick-start/installation/) | `v3.1.0` | 见下方安装步骤 |
| [WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/) | — | **仅 Windows 需要**；Win11 通常已内置，可用 `wails3 doctor` 检查 |

> 确保 `%USERPROFILE%\go\bin` 已加入 `PATH`（Wails3 CLI 会安装到那里）。

## 安装

```powershell
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
# 重开终端后
wails3 doctor
```

```powershell
git clone https://github.com/WeedyMornbrize3/WeedyBox.git
cd WeedyBox
cd frontend
npm install
cd ..
```

> Go 侧依赖（含 Wails 模块）会在首次构建时由 `go mod tidy` 自动拉取。

## 运行

| 命令 | 说明 |
| --- | --- |
| `wails3 dev` | 开发模式（前后端热重载，Vite 端口 9245） |
| `wails3 build` | 生产构建 → `bin/SilverRoom.exe` |
| `wails3 package` | 打包 Windows 安装程序 → `bin/SilverRoom-amd64-installer.exe` |
| `cd frontend; npm run dev` | 只跑前端 Vite（无后端，只能调样式） |
| `cd frontend; npm run build` | 前端构建（含 `vue-tsc` 类型检查） |
| `go test ./internal/...` | Go 单测 |

> 本项目内置 task 运行器，若本机没装独立 `task` CLI，用 `wails3 task <name>` 即可。

### 测试（MCP 实机自测）

```powershell
$env:WAILS_MCP=1; wails3 dev -config ./build/config.yml -port 9245
# MCP 端点：http://127.0.0.1:9099/mcp（工具：js_eval / dom_query / mouse_click / keyboard_type / call_bound_method）
```

改完前端默认用这条命令做实机自测；脚本放 `%TEMP%` 或 `scripts/dev/`（已 gitignore）。若 9245 被占且 9099 未监听，
可先 `cd frontend && npx vite build --mode production`，再 `go build -tags mcp -o "$env:TEMP\SilverRoom-mcp.exe" .` 另起 MCP 实例（`main.go` 已 embed `frontend/dist`）。

## 项目结构

```
SilverRoom/
├── main.go                  应用入口：注册服务、创建窗口、embed frontend/dist
├── Taskfile.yml / build/    构建任务与资源（只保留 Windows）
├── internal/
│   ├── model/               数据结构（Todo / Library / PlayStats）
│   ├── database/            SQLite（todo、library_works、work_play_time、work_play_sessions、tags…）
│   └── service/             业务服务：Todo / Window / Library / MetaApi(getMeta) / Scan / Dialog / Game / Stats
├── frontend/
│   ├── src/
│   │   ├── views/           页面（Home / Library / Works / Stats / Setting）
│   │   ├── extensions/      扩展点注册表（页面 / 作品 tab / 设置分组）
│   │   ├── components/      组件（layout / ui / meta / works / library / stats / todo / settings / home）
│   │   ├── composables/     复用逻辑（useLibraryFilter / useLibrarySearch / useResizeObserver / useWork* / useGameStatusPolling）
│   │   ├── stores/          Pinia 状态（唯一状态层）
│   │   ├── services/        Wails 绑定封装 + sources.ts
│   │   ├── utils/           工具（storage / ripple / scrollFade / toast / statsChart / chartOptions…）
│   │   ├── styles/          四色主题 + 推导 + naiveTheme + global.css
│   │   ├── layouts/ router/ 布局骨架与路由
│   │   └── assets/sources/  数据源本地图标
│   ├── bindings/            ⚠️ 自动生成，勿手改
│   └── uno.config.ts        UnoCSS 规则与 shortcuts
├── doc/                     模块速查文档（索引见 doc/README.md）
├── PROJECT_CONTEXT.md       给跨会话 agent 的项目现状速览（接手前先读）
├── SilverRoomDB.db          运行时数据（不提交）
└── covers/                  本地封面缓存（不提交）
```

## 文档

> **[`PROJECT_CONTEXT.md`](PROJECT_CONTEXT.md)** —— 跨会话上下文速览：现状 + 目录结构 + API 契约 + 前端口径 + 工程坑 + 待办。

| 文件 | 内容 |
| --- | --- |
| [`doc/README.md`](doc/README.md) | 索引、目录速查、数据流 |
| [`doc/code-standards.md`](doc/code-standards.md) | 代码规范唯一入口：注释 / 分层 / 命名 / 声明与实现 |
| [`doc/backend.md`](doc/backend.md) | Go 后端：模型 / 数据库 / 服务 |
| [`doc/frontend.md`](doc/frontend.md) | 前端：路由 / store / 组件 / composable / API 封装 |
| [`doc/styles.md`](doc/styles.md) | 主题系统、UnoCSS 规则与 shortcuts、全局共享类、容器查询 |
| [`doc/conventions.md`](doc/conventions.md) | 构建约定、依赖版本锁、已知问题 |
| [`doc/steam-api.md`](doc/steam-api.md) | Steam 公开接口清单 |

## 已知问题

| 位置 | 说明 |
| --- | --- |
| 收藏功能 | 后端 `LibraryService.GetFavorite` / `SetFavorite` 为空接口，前端 service 已封装但暂无界面入口（收藏库 / 陈列架走 collection 相关接口） |
| `components/settings/LanguageSelect.vue` | 语言选择仅占位，未接 i18n |
| `components/meta/` 部分积木 | `MetaRawJson` / `MetaSampleChips` / `MetaCoversPath` 等仅旧调试页引用，当前无入口（保留待复用） |

## 排错

**`open build/darwin/icon.icns: The system cannot find the path specified`**

`wails3 generate icons` 没有「只生成 Windows」的开关，总会写 mac 图标（默认落到 `build/darwin/icon.icns`）。
本项目已处理：图标任务显式传 `-macfilename darwin/icons.icns` 并用 `build/darwin/.gitkeep` 保留目录。
若目录被删，恢复 `build/darwin/.gitkeep` 即可。

**`wails3: command not found`**

Wails3 CLI 装在 `%USERPROFILE%\go\bin`，确认该目录在 `PATH` 中，并**重开终端**。

**前端样式在动态路由页丢失**

核对 `frontend/node_modules/vite/package.json` 是否为 **8.2.x**：vite 8.3.0 有 UnoCSS HMR 回归
（动态导入的路由页样式不生效），`frontend/package-lock.json` 必须入库。详见 `doc/conventions.md`。
