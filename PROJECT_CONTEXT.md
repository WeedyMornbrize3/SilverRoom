# SilverRoom — 项目现状速览（2026-12-19 整理）

> 用途：给**另一个工作区 / 另一个 agent 会话**快速加载本项目现状，避免重新通读源码。
> 只记「现在是什么样 + 关键口径 + 踩过的坑」；逐函数行号速查见 `doc/`（部分旧文档可能略滞后，以源码为准）。
> `doc/` 其他文件：`backend.md`、`frontend.md`、`styles.md`、`conventions.md`、`steam-api.md`、`code-standards.md`。
> 代码规范（注释 / 结构 / 命名 / 声明与实现）以 `doc/code-standards.md` 为准。
> 本文件在 2026-12-19 做了一轮大整理后重写（旧的长版 §0.x 决策日志已合并精炼）。

---

## 1. 一句话

**SilverRoom**（原名 WeedyBox，远程仓库 `WeedyMornbrize3/WeedyBox`）：
Wails v3 (Go) + Vue 3 + Pinia + UnoCSS + naive-ui + 本地 SQLite 的 Windows 桌面应用，
功能域：`/` 首页（组件网格：最近游玩 / 日历时钟 / 应用启动时长热力图 / TODO）、`/library` 游戏库、`/works` 作品详情、`/stats` 数据分析、`/settings` 设置。
TODO 不再有独立路由与侧栏入口，完整 TodoList 作为首页组件；页面路由由扩展点注册表（`frontend/src/extensions/`）生成。

- Go 1.26+（`go.mod` 要求 1.26.0），Wails CLI `v3.1.0`
- 前端 Vue 3.5 + Vue Router 4 + Pinia + UnoCSS 66 + naive-ui 2.45 + echarts 6 / vue-echarts 8 + vue-advanced-cropper 2.8
- 数据库 `SilverRoomDB.db` 在**可执行文件同目录**；SQLite 实际走 Wails 内置 sqlite 服务（纯 Go，无 CGO）
- 项目根：`F:\Code\SilverRoom`；当前只构建 Windows（`Taskfile.yml` 只 include common + windows）

### 常用命令（在仓库根 / frontend 下）

| 命令 | 说明 |
| --- | --- |
| `wails3 dev -config ./build/config.yml -port 9245` | 开发模式（前后端热重载）；带 `WAILS_MCP=1` 可起 MCP 测试（`http://127.0.0.1:9099/mcp`，需 `-tags mcp`，`wails3 dev` 会自动加） |
| `wails3 build` / `wails3 package` | 构建 `bin/SilverRoom.exe` / NSIS 安装包 |
| `cd frontend && ./node_modules/.bin/vue-tsc --noEmit` | 前端类型检查（提交前必跑） |
| `cd frontend && ./node_modules/.bin/vite build --mode production` | 前端生产构建（`main.go` 用 `//go:embed all:frontend/dist`） |
| `go test ./internal/...` | Go 单测（后端改动后跑） |
| `wails3 generate bindings -f '-tags production' -clean=true -ts -i` | 改了 Go 导出方法后重新生成 `frontend/bindings`（产物文件用完删） |

---

## 2. 目录结构（2026-12-19 整理后）

```
SilverRoom/
├── main.go                  入口：注册 Window/Todo/SQLite/MetaApi/Library/Scan/Dialog/Game/Screenshot/Stats/Save/Settings 服务、embed frontend/dist
├── Taskfile.yml / build/    构建任务与资源（只保留 Windows；build/darwin 仅 .gitkeep 占位）
├── internal/
│   ├── model/               todo.go、library.go、play_stats.go、save_path.go
│   ├── database/            sql_service.go（Todo/统计/通用 SQLite）、library_repo.go、stats_repo.go、save_repo.go、settings_repo.go（含各自测试）
│   └── service/
│       ├── *_api.go         各 Wails 服务的对外接口声明 + 编译期断言（如 library_api.go、todo_api.go）
│       ├── errors.go        ErrNotImplemented 等 sentinel error
│       ├── todo_service.go / window_service.go / dialog_service.go
│       ├── library_service.go（Fetch 只读缓存优先 / Store 唯一写库 / UpdateMeta 补丁 / Supplements 多源补缺 / EnsureWorkImages 自动补封面 / GetFavorite·SetFavorite 占位）
│       ├── cover_backfill.go / cover_fallback.go / hero_image.go / work_image.go / image_file_names.go
│       ├── getMeta/         sources.go（SourceAdapter 注册表）+ getFromDlsite.go / getFromSteam.go / vndb.go / bangumi.go / hikarinagi.go / steam_browse.go / cover_store.go / source_auth.go + http_proxy*.go
│       ├── scan/            scan.go / scan_depth.go（一级/按层 N/无限递归）/ steam*.go
│       ├── game/            game_service.go / play_time.go / launch* / process* / open_folder*
│       ├── plugin/          service.go / manifest.go（manifest 校验与引擎版本）/ storage.go / http.go
│       ├── stats/           stats_service.go（日桶 + 会话统计）
│       ├── save/            detect.go / save_service.go
│       └── screenshot/      service.go / capture_logic.go / files.go / hotkey_windows.go / thumb.go / tracking.go
├── frontend/
│   ├── src/                 见下
│   ├── bindings/            Wails 自动生成，勿手改（gitignore）
│   ├── scripts/             check-unocss-tokens.mjs / check-build-css.mjs
│   ├── uno.config.ts        布局工具类 + 语义色彩映射 + shortcuts（filter-label 等）
│   └── package.json / package-lock.json（lock 必须入库，见 §6）
├── doc/                     模块速查文档（README 为索引）
├── scripts/dev/             本机自测脚本（gitignore；mcp.mjs / wb-test.mjs 等）
├── PROJECT_CONTEXT.md       本文件
├── SilverRoomDB.db / covers/ 运行时用户数据（gitignore）
└── .gocache / bin / frontend/dist 等构建产物（不提交）
```

### frontend/src 结构

```
main.ts / App.vue / router/index.ts
layouts/MainLayout.vue          壳层（TitleBar + Sidebar + router-view；fullBleed 页 p-0）
views/                          页面只排布：
  HomePage / SettingPage / LibraryPage / WorksPage / StatsPage
stores/                         Pinia 唯一状态层：App / Sidebar / Theme / layoutStore / autoHeightStore /
                                todoStore / metaStore / libraryStore / scanStore / statsStore / workPlayStatsStore
extensions/                     扩展点注册表：types / registry / builtins（页面 / 首页组件 / 作品 tab / 设置分组）/
                                pluginApi（内置注册入口）/ plugin/（外部插件宿主：manager / sdk / context /
                                hostActions / events / state / icons / types；import map 共享入口在 src/plugin-shared.ts）
plugin-samples/                 示例插件源码（example.clock；npm run build:example-plugin 输出到 plugins/example.clock/）
services/                       唯一 Wails 入口：<domain>Service.ts 声明（类型 + XxxApi 接口 + 再导出）
                                + <domain>Service.impl.ts 实现（todo / meta / library / scan / game / stats / save /
                                screenshot / settings / window / appRuntime）；sources.ts = LIBRARY_SOURCES + sourceMeta/sourceLabelOf
composables/                    useLibraryFilter（筛选状态+算法+localStorage）、useLibrarySearch（1.5s 防抖/回车/清空同步）、
                                useGameStatusPolling（5s 轮询）、useResizeObserver、useWorkPalette、useWorkHeroImage、useWorkInfo
components/
  layout/                       Sidebar / SidebarBrand / TitleBar
  ui/                           通用控件：SegmentedControl、SourceIcon、AppSelect、AppDatePicker、SourceSelect
  meta/                         元数据通用积木：MetaSection / MetaSubsection / MetaKeyValueList / MetaEmptyState / MetaPager /
                                MetaRatingStars / MetaTags / MetaTagEditor / MetaTextBlock / MetaSearchBar / MetaCandidateList /
                                MetaCover / MetaRawJson / MetaSampleChips / MetaCoversPath
  home/                         HomeWidgetCard（卡片壳：拖拽手柄/菜单/缩放手柄）/ HomeClockCalendar / HomeHeatmap /
                                HomeLibraryHeroWidget / HomeTodoWidget
  works/                        WorksPage 专用：WorkHero / WorkTopBar / WorkActions / WorkStatus / WorkPlayStats / WorkLaunchSettings / WorkEditorForm /
                                WorkDetails / WorkOverview / WorkVndbDetails / WorkSteamStats / WorkDownloadButton / WorkSavedNotice /
                                WorkCoverFigure / WorkImageConfirmModal / WorkImageCropModal / WorkSubnav / WorkInfoSidebar / WorkInfoPanel
  library/                      LibraryHeroCarousel / LibraryToolbar / LibraryGrid / LibraryCard / LibraryBatchBar /
                                LibraryAddGameModal / LibraryContextMenu / LibraryFilterDrawer / ScanPanel / TagFilterInput / FilterChipMultiGroup
  stats/                        StatsChart（唯一图表出口）/ StatsCard / StatsStatCell / StatsTimeAnalysisCard / StatsDayDurationCard /
                                DayDurationChart / HourDistributionChart / WeekdayDurationChart /
                                TagSharePieChart / WorkSharePieChart / TagWordCloud / WorkRankList / StatsSplitBar
  todo/                         TodoList / TodoInput / TodoItem / TodoStats / FilterBar / FilterChipGroup
  settings/                     SettingsPage(壳) / SettingsSection / SettingsItem / LayoutSettingsPanel / sections/（按分组拆出的组件）/ ThemePalettePicker / ThemeModeSelector /
                                ThemeToggle / CloseActionSelect / LanguageSelect(占位) / TagLimitInput / CacheCleanup / VersionInfo
utils/                          storage（localStorage 封装）、ripple（全站按钮波纹）、scrollFade（v-scroll-fade）、
                                dropdownMenu（richOption + 富行渲染）、toast、color、clipboard、metaFormat、
                                statsChart（时长格式/主题取色/tooltip 底座）、chartColors（10 色图表调色）、
                                chartOptions（环图/坐标轴 option 工厂）、statsFormat（时长拆分/零值口径/总览格子类型）、echartsSetup
styles/                         global.css（全局规则/动画/naive 覆盖）、naiveTheme.ts（naive 主题 override 唯一来源）、
                                naive.ts（ConfigProvider 响应式配置 + discrete message）、themePresets.ts（四色主题）、theme.ts（四色推导）
```

---

## 3. 后端 API 契约（主要服务）

- **TodoService**：list / add / update / delete / toggle / reorder / stats（优先级已彻底删除，改为 sort_order 排序；序号 = 当前显示顺序）。
- **LibraryService**：List（附封面 data URL）/ Fetch（缓存优先）/ Store（唯一写库）/ UpdateMeta（打补丁）/ Remove / RemoveMany /
  SetMonitorPath / SetLaunchMode / SetUserRating / SetPlayStatus / GetFavorite·SetFavorite（空接口占位）/
  SetWorkImage·SetWorkImageData·RemoveWorkImage（换图/裁剪写 covers/、原图备份 `.orig`）/ WorkImageCropSource /
  PickImageFile / UpdateTags 等。
- **MetaApiService**：fetch / search / multiSearch（流式：谁先返回先显示）/ fetchSteamStats / fetchVndb 等；
  `getMeta/sources.go` 用 `SourceAdapter{ID,Label,NormalizeID,LooksLikeID,Fetch,Search,Match}` 注册 DLsite / Steam / VNDB / Bangumi / Hikarinagi。
  - Bangumi（`getMeta/bangumi.go`，api.bgm.tv v0）：匿名可读公开条目（NSFW 受限）；OAuth 授权码登录后带 Bearer（`settings_source_auth.go`，回调 `http://127.0.0.1:47820/callback`，令牌自动 refresh 且刷新时带 redirect_uri，登录后 GET /v0/me 取昵称+头像）；编号纯数字 subject id；字段映射 name/name_cn、infobox 开发/发行、tags、rating/2。
  - Hikarinagi（`getMeta/hikarinagi.go`，api.hikarinagi.org v3）：用户级 OAuth 授权码 + PKCE（公共客户端，scope `openid profile offline_access catalog:full`，令牌 1h、refresh 每次轮换，401 失效重试）；编号纯数字 galgame id；封面 covers[0]、截图 images[]、tags 按 likes、rating/2；除详情 `/galgames/{id}` 外还会抓 `/characters /staff /relations /developers /producers` 五个附加端点（各自容错），存 raw_json 的 `hikarinagiCharacters / hikarinagiStaff / hikarinagiRelations / hikarinagiDevelopers / hikarinagiProducers`；统一表补 maker/makerId/price/currency 与 outline（原名/别名/平台/游戏类型/引擎/发售状态/开发状态）；补源逻辑与 VNDB 附加区块同口径（`sourceExtraFields`）。
  - 授权配置/令牌存 app_settings（`sources.auth.bangumi` / `sources.auth.hikarinagi`），敏感字段用 Windows DPAPI 加密（`dpapi:` 前缀）；`SettingsService.GetSourceAuth/SaveSourceAuth/AuthorizeSource/LogoutSource` 供设置页授权表单调用（不回传 secret/token）。

### OAuth 与数据源授权（2026-12-22）

- 两个来源都是**用户级**授权码流程：打开系统浏览器 → 用户在官方页面登录授权 → 浏览器跳回控制台登记的回调地址：
  - **Bangumi**：回环 `http://127.0.0.1:47820/callback`（等待时临时监听 `/callback` 并返回中文结果页）；
  - **Hikarinagi**：自定义协议 `silverroom://callback`（`internal/service/oauth_protocol_windows.go` 写 `HKCU\Software\Classes\silverroom`；浏览器唤起的第二个进程在 `main.go` 识别参数并 POST 到 `127.0.0.1:47820/oauth/relay` 后退出；**不启用 Wails 全局单实例**，保留多窗口 / MCP 双实例测试）。
- 取消/重试：等待授权期间前端有「取消授权」按钮（`SettingsService.CancelAuthorizeSource`），取消或超时/拿到回调后立即关闭 `127.0.0.1:47820` 监听并清空 pending，再换令牌；下次 `AuthorizeSource` 也会先取消上一次残留流程，保证端口不被长时间占用。
- 后端 HTTP 客户端（`getMeta/http_proxy*.go`）自动跟随代理：先看 `HTTP(S)_PROXY` 环境变量，否则读 Windows 系统代理（注册表 `Internet Settings` 的 `ProxyEnable/ProxyServer/ProxyOverride`），回环地址永远直连；解决浏览器走系统代理而 Go 后端直连导致令牌接口超时的问题。
- **更换 Hikarinagi 应用时改这些位置**（都在 `internal/service/getMeta/source_auth.go` 顶部常量 + 对应控制台登记）：
  - `HikarinagiPublicClientID = "hkn_GgvUt6hQBr82ubbi"`：公共客户端 client_id（当前为测试应用；client_id 不是密钥）。
  - `HikarinagiRedirectURI = "silverroom://callback"` / `BangumiRedirectURI = "http://127.0.0.1:47820/callback"`：各自的回调地址（与对应控制台登记逐字符一致；`RedirectURIForSource()` 按来源取）。
  - `HikarinagiDefaultScope = "openid profile offline_access catalog:full"`：用户级 scope（控制台要先勾同样的 scope；带 offline_access 时授权 URL 会带 `prompt=consent`）。
- Hikarinagi 控制台：创建应用 → 客户端类型选**公共客户端** → 回调地址填 `silverroom://callback` → 勾选 `openid / profile / offline_access / catalog:full` → 先配回调再开授权码流程。Bangumi：回调地址填 `http://127.0.0.1:47820/callback`，应用凭据已内置（见下）。
- **应用凭据全部内置在隐藏文件**（用户 2026-12-22 决定）：`getMeta.BangumiBuiltinAppID / BangumiBuiltinAppSecret / HikarinagiBuiltinClientID` 由被 `.gitignore` 忽略的本地文件 `internal/service/getMeta/oauth_credentials.local.go` 的 `init()` 填充（模板 `oauth_credentials.local.go.example` 在仓库里；也可用 `-ldflags -X` 注入）；设置页已隐藏所有开发者配置（App ID/Secret 输入、回调地址、scope、Client ID 展示），只保留授权状态 + 授权登录 / 重新授权 / 退出登录。修改凭据只改这个本地文件（或重建时注入）；注意二进制可被反编译，公开分发风险由项目自行承担。
- 账号展示：Bangumi 用 `/v0/me`，Hikarinagi 解析 ID token 的 `profile` 声明（nickname/name/preferred_username/picture），校验 `nonce`；用户名/头像存 `SourceAuthConfig.AccountName / AccountAvatar`。
- 图标：Hikarinagi 官方 `https://www.hikarinagi.org/brand/hikarinagi-icon.webp`、Bangumi 官网 favicon，缩到 48×48 PNG 内联在 `frontend/src/assets/sources/officialIcons.ts`；`SourceIcon.vue` 的 `iconMode: 'image'` 原色 `<img>` 显示（品牌规范禁止改色）。作品信息栏按 Hikarinagi 品牌要求显示「数据来源 Hikarinagi」并链接条目页。
- 参考资料：Hikarinagi `https://www.hikarinagi.org/developers/guide/user-flow`、`/guide/scopes`、`/guide/tokens`、`/guide/brand`；Bangumi `https://github.com/bangumi/api/blob/master/docs-raw/How-to-Auth.md` 与 `user agent.md`。
- **ScanService**：扫描目录/Steam 库（层级 depth：默认 1 不记住，超深返回 err）/ 拖入 exe。
- **GameService**：launch（steam://rungameid 或 exe）/ status / running 检测（Toolhelp+QueryFullProcessImageName）/ openGameFolder / pickExecutable。
- **StatsService**：按区间统计（总览 / 日桶 / 小时桶 / 标签计数 / 作品时长排名）；区间补洞在后端做；
  会话表记录次数与时段（老数据只有日桶时次数/时段为 0，用 `legacyDayCount` 说明）。
- **WindowService / DialogService**：窗口控制（最小化/最大化/关闭/隐藏/置顶拖拽）与系统文件选择框。

### 数据库要点（SQLite）

- `library_works`（`UNIQUE(source, work_id)`，加列走 `ensureLibraryWorkColumns`：CREATE / 列清单 / rowToLibraryWork / Upsert 四处同步）
- `work_play_time`（日桶：按本地日归属，秒数权威来源）、`work_play_sessions`（单次会话：次数/时段来源，按起点归属）
- `library_cover_files`（封面文件记账）、`work_tags` / `work_tag_edits`（标签口径：有编辑行只认 work_tags，否则 raw_json.tags ∪ work_tags）
- `todos`（sort_order；优先级列已删除）、应用偏好主要在 localStorage

---

## 4. 前端关键口径（用户明确要求过的）

### 通用 UI

- **响应式用容器查询 `@container`，不用 `@media`**：本机 DPR 1.25，@media 量的是视口；侧栏折叠 72↔250 改内容区 178px，@media 看不到。
  命名容器：`lib-body`（library，断点 1080/720/620 等）、`workpage`（works，900/640）、`stats-body`（stats，720/480/900）。
- **互斥 ≤3 项用分段滑块（SegmentedControl），否则用下拉**；不互斥用胶囊 chip（左侧圆孔 + 品牌色填充）。
- **点击反馈只允许颜色/缩放(scale .97)/波纹**，不能改变按钮布局宽度；加载态文字固定、数字用 tabular-nums；
  装饰层（`.sr-ripple`/遮罩/伪元素）不参与布局。
- 全站下拉触发器（n-select / n-date-picker / n-dropdown 触发按钮 / n-popselect）：hover 不变底色不改描边，
  按下 scale .97 + 指针扩散波纹（130ms/320ms）。统一走 global.css 的 `.n-base-selection` / `[data-dropdown-trigger]` / `.n-date-picker .n-input`。
- 选择器封装：`components/ui/AppSelect.vue`（默认 `to="body"`、`size="large"`）、`AppDatePicker.vue`（`capsule` 用 999px 圆角）、
  `SourceSelect.vue`（LIBRARY_SOURCES + SourceIcon，`include-all` 首项「全部来源」）。
- 字体栈前置 `"Noto Sans SC"`（不打包）；圆角：卡片 16px（work/library 卡片、naive Card）、按钮/下拉 999px 胶囊、输入 8px。
- 主题：四色主题（themePresets：nightfall / ember / … + 自定义）；所有 `--color-*` 由 theme.ts 推导；`naiveTheme.ts` 是 naive override 唯一来源。
- 主题色/动画时长变量：`--motion-fast 240ms / --motion-base 320ms / --motion-slow 400ms`（2026-12-19 放慢约 1.5 倍）；
  按下 130ms、回弹 320ms、波纹 600ms、水纹 800ms。
- 局部持久化统一走 `utils/storage.ts`（readStorageString/Bool/Json + writeStorageString/Json + removeStorage；异常静默、坏数据回落 fallback）。
- 监听元素尺寸统一用 `composables/useResizeObserver.ts`（自动在 onBeforeUnmount disconnect）。

### /library

- 页面：`max-width 1280px` 整页滚动（`v-scroll-fade + scroll-fade + overflow-y-auto + scrollbar-theme`），`.lib-body` 容器查询宿主。
- 自上而下：`LibraryHeroCarousel`（最近游玩队列，高度 clamp(320px,46vh,460px)、标题 clamp(28-46px)、右侧 2:3 封面 16px 圆角、遮罩用主题色 bg-primary 渐变）
  → `LibraryToolbar`（胶囊搜索框：回车/清空立即生效、停手 1.5s 自动生效；数量小字；浅底图标按钮 刷新/批量/筛选+徽标；添加游戏按钮+▾）
  → `gridRowEl` 行内 `LibraryGrid`（`.lib-card` 16px 圆角、hover 上浮 4px+scale 1.03、高光斜扫、点击 `.lib-ripple`；批量模式勾选框/压暗/品牌色边框遮罩；骨架屏；两种空态）
  → `LibraryBatchBar`（Teleport body 的 56px 胶囊批量条，毛玻璃，自己量 right/top：内容区外侧留白够就贴外、否则距窗口右 12px；在网格区域纵向居中；不挤压网格）
  → `LibraryAddGameModal`（添加游戏 n-modal：手动搜索 = SourceSelect + MetaSearchBar + MetaCandidateList + MetaPager；扫描 = ScanPanel；toast 走 store）
  → `LibraryContextMenu`（封面右键：开始游戏/状态/裁剪封面/重新获取封面/删除等；x/y 视口坐标）
  → `LibraryFilterDrawer`（筛选抽屉：数据源/状态 chip、标签 AND/OR、添加时间、排序；应用才生效；localStorage `library-filter-v1`）。
- 搜索/筛选：`useLibraryFilter`（applied / draft / 抽屉开关 / 持久化），`useLibrarySearch`（1.5s 防抖、回车/清空立即、抽屉变更反向同步）；
  `activeFilterCount` 把搜索词也算 1 项。
- 批量模式：选择集按 visibleWorks 过滤；全选只看可见项；删除后 visibleWorks 为空则自动退出批量。

### /works

- `fullBleed` 页面，`max-width` 无；整页滚动 `.work-scroll`（隐藏滚动条，`workpage` 容器）。
- 布局：`WorkHero`（全幅 hero，平均色 → `--work-dyn-base/bg/card/border` 动态配色；左叠层信息 + 右 2:3 封面 260px；#actions 插槽放 `WorkTopBar` + 收藏占位按钮；右键菜单换/裁剪 hero）
  → `WorkSubnav`（sticky 58px 下划线 tab：作品信息/游戏统计/启动设置/编辑/截图；顺序与显隐由布局偏好控制；无迷你封面/无状态徽章）
  → 截图 tab = `WorkScreenshots`（缩略图网格 + 灯箱：FLIP 放大 300ms / 关闭 240ms / 切图 180ms 淡入、← → 切换、Esc、删除二次确认、打开文件夹；数据来自 `screenshotService.ts`）
  → `.work-below`（info tab 为 300px 左栏 + 右主栏；其它 tab 单栏）：
    - `WorkInfoSidebar`（作品信息表 / 库与游玩 / 标签 / 同社团作品 / 制作信息 VNDB；sticky，超长内部滚）
    - `WorkInfoPanel`（简介 + 我的评价/网上评分 + 展开收起 / 信息表 / 短评 / 出场角色）
    - `WorkPlayStats`（游戏统计：总览四格 + 时间运行分析 + 单日运行时长 split；复用 stats 图表组件与口径）
    - 编辑 tab：WorkEditorForm + MetaTagEditor（n-card 套动态配色；日期用 AppDatePicker；裁剪/确认弹窗共用）
- 切 tab 保持滚动位置（记 scrollTop → nextTick + rAF 写回）；换作品时清动态配色/菜单状态并回顶。
- 评分口径：`ratingStars` 0.5 粒度向上取整（Steam 好评率 /20 向上取整，或 webRating/raw rating）；hero 大评分优先用户评分（`userRating>0`，文案「我的评分」），否则网络评分。
- 收藏：后端空接口 + 前端 service 封装 + hero 占位按钮（toast「收藏功能开发中」）。
- 启动设置 tab（`WorkLaunchSettings`）：启动方式（Steam / 本地程序）、启动程序（exe/bat/cmd/lnk，空=跟随监视程序）、启动参数、监视程序（.exe，用于运行状态/计时/截图提醒）、以管理员身份运行、启动前/退出后脚本（.bat/.cmd/.ps1），整份保存走 `GameService.UpdateLaunchConfig`；顶部动作栏保留「选择/更换监视程序」快捷按钮。
- 启动/监视字段：`launch_mode: steam | exe`、`launch_path`、`launch_args`、`monitor_path`（旧 `game_path` 迁移而来）、`run_as_admin`、`pre_launch_script`、`post_exit_script`；运行状态 5s 轮询（`useGameStatusPolling`，enabled = meta.stored）。
- hero 抓图：后端 VNDB/Steam 只留第 1 张截图、DLsite 留封面+第一张预览图；hero 用后端的单张图，不轮播。

### /stats

- 页面 `max-width 1280px` 整页滚动；`stats-body` 容器查询。卡片顺序：
  ① 游玩统计（工具条：SegmentedControl 本周/本月/今年/全部 + AppDatePicker(capsule) 区间 + SourceSelect(include-all) 来源 + 刷新）
  ② 单日运行时长（StatsDayDurationCard：只有柱状图；热力图改到首页「应用启动时长」组件，数据来自 AppRuntimeService 统计的 SilverRoom 自身运行时长）
  ③ 标签分布 | 时长占比（左右 n-split，中间 StatsSplitBar；标签分布饼图/词云切换）
  ④ 时间运行分析 | 最长游戏时长排名（左右 n-split；左栏上下两张图同一张卡；排名每行 40×60 2:3 小封面、点击进 /works）
- 总览格子：`StatsStatCell` + `utils/statsFormat.ts`（零值口径：全零「暂时没有游玩记录」、hour=0 只画 min、不足 1 分钟「不到 1 分」）；
  `StatsPage` 5 格 / `WorkPlayStats` 4 格共用。
- 卡片/图表复用：`StatsCard.vue`（MetaSection + fill 撑满 pane）、`StatsTimeAnalysisCard.vue`、`StatsDayDurationCard.vue`、
  `utils/chartOptions.ts`（`buildDonutOption` 环图工厂、`axisTooltip/axisLabel/valueAxis` 坐标轴外观）、`StatsChart.vue`（主题变化重算 + 底座 + tooltip）。
- 图表数据口径：日桶给时长（权威）、会话表给次数/时段；区间补洞后端做；split 用 px 默认 (hostWidth-1)/2、min/max 写死并夹 15%~85%。
- 排名/标签分布为空时显示文字空态，不画空环图。

### 首页 / TODO

- 首页 2 列组件网格（`grid-auto-rows: 156px`，宽窗两列、窄窗 `@container home-page (max-width: 720px)` 回落单列但保留尺寸设置）：默认最近游玩（`LibraryHeroCarousel` 不带封面）/ 日历与时间 / 应用启动时长热力图 / TODO；卡片左上手柄拖拽换位、右下角按网格吸附改宽（1/2 列）高（1–4 行），布局存 `app_settings` 的 `ui.layout`。
- TODO 组件复用完整 `TodoList`（hide-header），/todo 路由与 `TodoPage.vue` 已删除；数据仍在 todoStore / todos 表。
- 应用启动时长：`AppRuntimeService`（`internal/service/appruntime`）在启动时开一条 `app_runtime_sessions`（unix 秒），每 30 秒心跳，关闭时结算；上次未结算记录用心跳时间收尾；`DayTotals(from,to)` 按本地日切分汇总。

---

## 5. 2026-12-19 整理记录（本次改动）

- **根目录清理**：删 `.gocache/`（旧 Go 缓存）、`frontend/dist/`、`frontend/.bindings-tmp-*`、`.task/`、空 `cache/`、`scripts/__pycache__/`、
  `.mcp-smoke*.log`、`bin/SilverRoom.exe~`；保留 `bin/SilverRoom.exe` 与 installer、`SilverRoomDB.db`、`covers/`、`scripts/dev/`、`.dsh-meow/`。
  `.gitignore`：`frontend/.bindings-tmp-1008763502/` → `frontend/.bindings-tmp-*/`。
- **组件目录按功能域重组**：`components/layout/`（Sidebar/SidebarBrand/TitleBar）；`components/works/`（原 meta 里 works 专用组件，统一 `Work*` 命名）；
  `components/meta/` 只留跨页元数据积木；`components/ui/` 放通用控件；空目录 `components/home/` 删除。
- **封装**：
  - `utils/storage.ts`（替换 App/Sidebar/Theme/useLibraryFilter/TodoInput/TodoList 的裸 localStorage 读写）
  - `composables/useResizeObserver.ts`（替换 LibraryPage/StatsPage/SegmentedControl/TagWordCloud 手写 observer）
  - `components/ui/AppSelect.vue / AppDatePicker.vue / SourceSelect.vue`（统一 to=body / 尺寸 / 胶囊圆角 / 来源图标渲染）
  - `components/stats/StatsCard.vue / StatsStatCell.vue / StatsTimeAnalysisCard.vue / StatsDayDurationCard.vue` +
    `utils/statsFormat.ts` + `utils/chartOptions.ts`（替换 StatsPage 与 WorkPlayStats 的重复 Markup/样式/option）
  - 大页面拆分：
    - `LibraryPage` → `LibraryToolbar` / `LibraryGrid` / `LibraryCard` / `LibraryBatchBar` / `LibraryAddGameModal` + `useLibrarySearch`
    - `WorksPage` → `WorkSubnav` / `WorkInfoSidebar` / `WorkInfoPanel` + `useWorkPalette` / `useWorkHeroImage` / `useWorkInfo`
    - `StatsPage` 卡片/总览/工具条 → 上述 stats 组件 + `composables/useStatsSplit.ts`（页面只留布局与编排）
  - 重复 CSS 归并到 `global.css`：`.multi-chip*`（FilterChipMultiGroup + LibraryFilterDrawer）、`.work-pick-option*`（WorkEditorForm + WorkImageConfirmModal）、
    `.work-card`（WorksPage + WorkInfoPanel）、`.source-select` 选中态居中、`.app-date-picker--capsule` 胶囊圆角。
- **文档**：本文件重写；`doc/README.md` / `doc/frontend.md` / `doc/styles.md` / `doc/conventions.md` / `README.md` 同步更新；删除空的 `doc/need-change.md`、`doc/need-fix.md`。
- 验证：`vue-tsc --noEmit`、`vite build --mode production`、`go test ./internal/...` 全部通过；未改后端逻辑与用户 DB。

---

## 6. 工程约定 / 坑

- **不要用 @media 做响应式**（见 §4）；容器查询需要祖先元素有 `container-type: inline-size` + `container-name`。
- **scoped CSS 不命中子组件内部元素**：跨组件共用的类放 `global.css`；子组件插槽内容仍属父组件作用域；`:deep()` 用于穿透子组件。
- **点击抖动**：文字/宽度固定、数字 tabular-nums、加载图标只换不缩；装饰层不参与流式布局。
- **naive 控件主题**：`naiveTheme.ts` 是唯一 override 来源；naive 的 CSS-in-JS 优先级高，全局覆盖需 `!important`（如 `.n-base-selection .n-base-suffix__arrow` 的 transition）。
- **vite 版本锁**：vite 需 `~8.2.2`（8.3.0 有 UnoCSS HMR 回归）；`frontend/package-lock.json` 必须入库。
- **Wails 绑定**：改 Go 导出方法后重生成 `frontend/bindings`；`frontend/bindings/` 不入库。
- **Wails 图标任务**：`build/darwin/.gitkeep` 必须存在，否则 `wails3 build/dev` 失败（见 `doc/conventions.md`）。
- **本机沙箱**：目录 ACL 限制下 bash 追加重定向/工作区内 `.gocache` 可能被拒；`npm i`、`vite build`、`wails3 generate bindings`、
  `wails3 dev`、删除/重建工作区文件需要 danger-full-access；GOCACHE 指向 `$TEMP/sr-gocache`。
- **测试**：前端实机自测 `WAILS_MCP=1 wails3 dev -config ./build/config.yml -port 9245`（MCP 9099）；若 9245 被占且 9099 未监听，
  可 `cd frontend && vite build --mode production` 后 `go build -tags mcp -o "$TEMP/SilverRoom-mcp.exe" .` 另起实例（main.go embed dist），测完 kill 并删临时 exe。
  测试脚本放 `%TEMP%` 或 `scripts/dev/`（gitignore）；改动用户数据后要还原。
- **用户会自己改代码/提交**：每轮开工前先 `git log --oneline -3` + `git status --short`；用户说 retry 先对齐状态。
  用户偏好中文（代码注释/文档/提交说明）。需求有歧义先问，实质改动给推荐项；UI 细节碎片反馈直接改不要反问。

---

## 7. 已知问题 / 待办

- 收藏真正功能（后端 GetFavorite/SetFavorite 仍是空接口）；VNDB 补缺只对带 VNDB supplement 的入库生效（老 Steam/DLsite 作品未自动补）。
- `components/meta/` 里仍有几个仅被旧 /testing 调试页组合使用、当前无引用的积木（MetaRawJson / MetaSampleChips / MetaCoversPath 等），保留待重做浏览入口时复用。
- `LanguageSelect.vue` 仅占位（未接 i18n）。
- 插件化：已按 `doc/plugin-interface.md` 落地 v1 插件框架 —— 后端 `internal/service/plugin/`（扫描 / manifest 校验 / 启停与权限状态 / `plugin-data` 原子存储 / 代理 HTTP）、前端 `frontend/src/extensions/plugin/`（Blob 动态 import + import map 共享宿主模块、贡献项注册与路由、上下文 / 权限 / 事件 / `host.invoke`）、设置页「插件」分组（启用信任确认 / 禁用 / 重载 / 卸载 / 权限撤销）、示例插件 `frontend/plugin-samples/example.clock/` 与 `doc/plugin-development.md`。插件目录 `<数据目录>/plugins/<id>/`（数据目录 = 进程当前目录，与 DB / covers 同级），新插件默认禁用，应用版本 `0.2.0-beta`（`internal/service/plugin.AppVersion`，引擎匹配忽略预发布后缀）。外部数据源贡献仍不在 v1；强隔离（iframe / 子进程）留待后续。
- 图表/工具条宽度类断点较多，新增页面请复用现有容器查询口径。
