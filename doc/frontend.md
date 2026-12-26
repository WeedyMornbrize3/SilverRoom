# 前端 (Vue 3 + Pinia + UnoCSS + naive-ui)

> 项目现状与交互口径见 [`PROJECT_CONTEXT.md`](../PROJECT_CONTEXT.md)。

## 启动 `src/main.ts`

- `createPinia()` 注册 Pinia；`themeStore.restoreState()` / `sidebarStore.restoreState()` / `appStore.restoreState()` 恢复 localStorage；`themeStore.setupSystemListener()` 跟随系统明暗，启动后 `themeStore.syncFromDb()` 从 SQLite `app_settings` 同步主题配置。
- `syncNaiveTheme(themeStore.isDark)` 首帧前把设计 token 喂给 naive-ui；`App.vue` 里 watch `themeSignature` 换肤后同步。
- 全站指令与全局行为：`app.directive('scroll-fade', vScrollFade)`（滚动边缘渐隐）、`installButtonRipple()`（n-button / 下拉触发器波纹）、`installExternalLinkHandler()`（http(s) 外链交给系统默认浏览器）。
- `echartsSetup` 按需注册 ECharts（`main.ts` 与图表组件都会 import，幂等）。

`src/App.vue` 是 `n-config-provider`（主题 / 覆盖 / 中文 locale）+ `<router-view />`，并监听 `screenshot-saved` / `screenshot-error` / `library-auto-supplement` 事件（toast 提示、当前作品页同步后台补源字段）；全局 `user-select: none`（输入类元素放开）。

## 路由 `src/router/index.ts`（hash 模式，父级 `/` → `MainLayout`，由扩展点注册表生成）

| path | name | 组件 | 备注 |
| --- | --- | --- | --- |
| `/` | Home | `views/HomePage.vue` | 首页固定两列（左上最近游玩 hero / 左下应用启动时长热力图 / 右侧 TODO） |
| `/library` | Library | `views/LibraryPage.vue` | 游戏库 |
| `/stats` | Stats | `views/StatsPage.vue` | 数据分析 |
| `/works` | Works | `views/WorksPage.vue` | 作品详情（`meta.fullBleed: true`，不进侧栏） |
| `/settings` | Settings | `views/SettingPage.vue` | 设置（分组来自注册表） |

页面 / 作品 tab / 设置分组在 `frontend/src/extensions/builtins.ts` 注册；路由、侧栏菜单、作品 tab 条与设置分组按注册表顺序生成。首页不注册组件，`HomePage.vue` 固定三块（`LibraryHeroCarousel` 不带封面 / `HomeHeatmap` / `TodoList`）；布局自定义（`layoutStore` 与「界面与导航」设置分组）已移除。`/todo` 路由与 `TodoPage.vue` 已移除，TODO 复用 `TodoList`。

## Stores（`src/stores/`，Pinia setup store）

| Store | 负责 |
| --- | --- |
| `App.ts` (`useAppStore`) | 关闭行为 `close-action`、标签显示数 `tag-limit`、历史 `works-split` 兼容字段；偏好走 `utils/storage.ts` |
| `Sidebar.ts` (`useSidebarStore`) | 折叠状态（`sidebar-collapsed`）、宽度常量 72 / 250 |
| `Theme.ts` (`useThemeStore`) | 主题模式 `theme-mode`、四色主题 `theme-id`、自定义四色 `theme-custom` / 命名自定义主题 `theme-custom-themes`；`applyTheme` 写 CSS 变量；SQLite `app_settings` 的 `ui.theme` 为权威存储、localStorage 做启动缓存；`themeSignature` 供图表/naive 响应换肤 |
| `todoStore.ts` | TODO 列表/统计/筛选/创建/更新/删除/批量删除/拖拽排序（`sort_order`）、草稿由 TodoInput 自己读写 `todo-draft` |
| `metaStore.ts` | 元数据抓取/搜索（流式多源）/入库/启动/启动配置/评分/游玩状态/图片替换/hero、封面、Steam 动态；状态唯一来源 |
| `libraryStore.ts` | 游戏库列表 / 封面与 hero data URL 缓存 `coverFor` / `heroFor` / 刷新 / 删除 / 批量移除 / 封面回填 |
| `scanStore.ts` | 目录/Steam 扫描、层级 depth、拖入 exe 列表、扫描结果入库 |
| `statsStore.ts` | /stats 区间（本周/本月/今年/全部/自定义）、来源过滤、总览/日桶/小时桶/标签计数/作品排名 |
| `workPlayStatsStore.ts` | /works 单作品统计（与 statsStore 分开，避免互相污染筛选条件） |
| `autoHeightStore.ts` | 高度自适应展开/收起过渡辅助（读 `--motion-slow`，提供 `<Transition>` 钩子） |

## Services（`src/services/`，唯一 Wails 入口）

每个域拆成**声明文件**（`xxxService.ts`：导出类型与 `<domain>Api` 接口）和**实现文件**（`xxxService.impl.ts`：Wails 绑定调用）；调用方只从声明文件 import。`sources.ts` 是数据源元数据表，保持单文件。

| 域 | 声明文件 | 覆盖内容 |
| --- | --- | --- |
| 待办 | `todoService.ts` | 列表 / 增删改 / 完成切换 / 排序 / 统计 |
| 元数据 | `metaService.ts` | 抓取 / 搜索 / 多源匹配 / Steam / VNDB / Bangumi / Hikarinagi / 封面缓存 |
| 游戏库 | `libraryService.ts` | 库列表 / 入库 / 更新元数据 / 图片 / 评分 / 游玩状态 / 标签 / 补源 / 收藏占位、来源与游玩状态常量 |
| 扫描 | `scanService.ts` | 目录 / Steam 扫描、层级扫描、选择目录 |
| 游戏 | `gameService.ts` | 启动 / 状态 / 监视程序 / 文件夹 / 启动方式 / 启动配置（`updateLaunchConfig`）/ 选择 exe / 启动文件 / 脚本 |
| 统计 | `statsService.ts` | 区间统计 |
| 存档 | `saveService.ts` | 存档路径列出 / 重新搜索 / 增删 / 默认项 / 打开目录 |
| 截图 | `screenshotService.ts` | 截图列表 / 读取 / 删除 / 打开目录 / 事件类型 |
| 应用运行时长 | `appRuntimeService.ts` | 首页热力图 `dayTotals(from, to)`（SilverRoom 自身每日运行秒数） |
| 设置 | `settingsService.ts` | 设置项读写 / 数据源配置 / OAuth 授权状态与操作 |
| 窗口 | `windowService.ts` | 最小化 / 最大化 / 关闭 / 隐藏与显示 / 可见性 / 指针移动 |
| 数据源元数据 | `sources.ts`（单文件） | `LIBRARY_SOURCES`、`sourceMeta` / `sourceLabelOf` / `sourceIconOf` |

## Composables（`src/composables/`）

| 文件 | 职责 |
| --- | --- |
| `useChartReplay.ts` | 图表重播入场动画的 provide/inject 信号（StatsPage 提供加载版本号，StatsChart 监听） |
| `useLibraryFilter.ts` | 筛选/排序状态（applied / draft / 抽屉）、纯函数 `applyLibraryFilter` / `buildTagOptions` / `activeFilterCount`、localStorage 持久化 |
| `useLibrarySearch.ts` | 库内搜索框：实时输入值、停手 1.5s 防抖、回车/清空立即、与已应用条件双向同步 |
| `useGameStatusPolling.ts` | 5s 游戏运行状态轮询 + 窗口聚焦刷新 + `recheckAfterLaunch` |
| `useResizeObserver.ts` | 监听元素尺寸（自动卸载清理），替代手写 ResizeObserver |
| `useStatsSplit.ts` | /stats 两处可拖 split 的宽度计算与测量（px 口径、默认一半、窄窗 15%~85% 兜底） |
| `useWorkPalette.ts` | /works 动态配色：hero 平均色 → `--work-dyn-base/bg/card/border` |
| `useWorkHeroImage.ts` | /works hero 右键菜单、换图确认、裁剪（原图备份源） |
| `useWorkInfo.ts` | /works 信息栏与作品信息 tab 的派生数据、评分/日期/时长格式化、同社团/关联跳转 |

## 组件（`src/components/`）

### `layout/`
`MainLayout.vue`（`layouts/`）组合 `TitleBar` + `Sidebar` + `router-view`；`SidebarBrand` 读 `config/brand.ts`。

> 侧栏折叠动画：`.content-viewport`（可见视口，`overflow-hidden`）宽度随侧栏槽位 300ms 过渡；`.content-sizer`（排布画布）宽度立刻取「窗口宽 − 目标侧栏宽」，页面内 `@container` 断点/网格/分栏在点击瞬间按目标宽度排好，动画期间不变——折叠时右侧被裁切、展开时右侧留白逐渐收窄，条目位置与宽高不再逐帧重排。

### `ui/`
- `SegmentedControl.vue`：分段滑块（互斥 2~5 项；键盘可达、滑块指示条），供 stats/todo/library 工具条使用。
- `SourceIcon.vue`：数据源本地图标；Steam / DLsite / VNDB 用 CSS mask + currentColor，Bangumi / Hikarinagi 用官网原色图标 `<img>`（`assets/sources/officialIcons.ts` 内联的 48×48 PNG，不改色）。
- `AppSelect.vue` / `AppDatePicker.vue`：统一 `to="body"`、默认 `size="large"`；`AppDatePicker` 的 `capsule` 提供 999px 胶囊圆角。
- `SourceSelect.vue`：数据源下拉（LIBRARY_SOURCES + SourceIcon，`include-all` 加「全部来源」）。

### `meta/`（跨页元数据积木）
`MetaSection`（卡片壳：icon/title/#actions/bodyClass）、`MetaSubsection`、`MetaKeyValueList`（plain / bordered）、`MetaEmptyState`、`MetaPager`、`MetaRatingStars`（只读/可点半星）、`MetaTags`、`MetaTagEditor`、`MetaTextBlock`、`MetaSearchBar`、`MetaCandidateList`、`MetaCover`、`MetaRawJson`、`MetaSampleChips`、`MetaCoversPath`。

### `works/`（WorksPage 专用）
| 文件 | 说明 |
| --- | --- |
| `WorkHero.vue` | 全幅 hero：背景图 + 遮罩、左侧信息/评分/标签、右侧 2:3 封面、#actions 插槽、返回/状态/右键 |
| `WorkTopBar.vue` | 动作栏：入库/启动 + 启动方式下拉 + 状态统计 + 图标按钮（重抓/打开原页/文件夹） |
| `WorkActions.vue`、`WorkDownloadButton.vue` | 动作按钮与启动/入库分体按钮 |
| `WorkStatus.vue` | 游玩状态胶囊（想玩/在玩/玩过/搁置/弃坑） |
| `WorkPlayStats.vue` | 游戏统计 tab（总览 4 格 + 时间运行分析 + 单日运行时长 split） |
| `WorkEditorForm.vue`、`MetaTagEditor.vue` | 编辑 tab：元数据表单（打补丁保存）、标签编辑 |
| `WorkVndbDetails.vue` | VNDB 发行版本 / 制作人员 / 关联作品 / 出场角色 |
| `WorkSubnav.vue` | 吸顶 tab 条（作品信息/游戏统计/启动设置/编辑/截图） |
| `WorkScreenshots.vue` | 截图 tab：缩略图网格 + 图片灯箱（FLIP 放大/左右切换/删除/Esc）+ 打开文件夹（`services/screenshotService.ts`） |
| `WorkInfoSidebar.vue` | 左窄栏：作品信息 / 库与游玩 / 标签 / 同社团 / 制作信息 |
| `WorkInfoPanel.vue` | 作品信息 tab 右主栏：简介评分 / 信息表 / 短评 / 出场角色 |
| `WorkImageConfirmModal.vue` / `WorkImageCropModal.vue` | 换图确认 / 裁剪弹窗（封面 2:3 或 hero 自由+快捷比例） |
| `WorkDataSourceCard.vue` | 数据源与补源操作卡片 |
| `SaveManagerModal.vue` | 存档路径管理弹窗 |
| `WorkHikarinagiDetails.vue` | Hikarinagi 附加区块（角色+声优 / 制作人员 / 开发发行 / 关联作品，样式对齐 `WorkVndbDetails.vue`）；`WorkInfoPanel` 主栏放角色，`WorkInfoSidebar` 左栏放制作信息 |
| `WorkDetails.vue` / `WorkOverview.vue` / `WorkSteamStats.vue` / `WorkSavedNotice.vue` / `WorkCoverFigure.vue` | 旧调试页遗留的可复用积木，当前无页面直接引用，保留待复用 |

### `library/`
`LibraryHeroCarousel`（最近游玩 hero 轮播）、`LibraryToolbar`（搜索/数量/操作/添加游戏）、`LibraryGrid`（骨架屏/卡片/空态）、`LibraryCard`（单卡 + 水纹）、`LibraryBatchBar`（批量胶囊，Teleport body）、`LibraryAddGameModal`（扫描/手动搜索）、`LibraryContextMenu`（右键菜单）、`LibraryFilterDrawer`（筛选抽屉）、`ScanPanel`（扫描面板）、`TagFilterInput`（标签多选输入）、`FilterChipMultiGroup`（多选 chip 组）。

### `stats/`
`StatsChart`（唯一图表出口，主题重置 + base/tooltip 合并）、`StatsCard`（MetaSection + fill）、`StatsStatCell`（总览数字格）、`RollingNumber`（逐位数字滚动，460ms / cubic-bezier(.2,.8,.25,1) / 闪品牌色 + 2px 回弹，reduced-motion 直接落定）、`StatsTimeAnalysisCard`（时间运行分析卡片）、`StatsDayDurationCard`（单日运行时长卡片）、`DayDurationChart`、`DayHeatmapChart`、`HourDistributionChart`、`WeekdayDurationChart`、`TagSharePieChart`、`WorkSharePieChart`、`TagWordCloud`、`WorkRankList`（刷新时 30ms/行 stagger 淡入上移）、`StatsSplitBar`（1px 可拖分割条）。

### `todo/`
`TodoList`（列表容器/筛选/拖拽/批量）、`TodoInput`（标题+描述+草稿）、`TodoItem`（卡片）、`TodoStats`、`FilterBar`、`FilterChipGroup`（单选 chip 组，UnoCSS shortcut 提供 `.filter-label`）。

### `home/`
`HomeHeatmap`（首页左下应用启动时长热力图：最近一年每天 SilverRoom 自身运行时长，数据来自 `appRuntimeService.dayTotals`；按容器尺寸自动把周块分段铺满区域，砖块配色用 `--color-primary`）。

### `settings/`
`SettingsPage`（页面外壳）、`SettingsSection` / `SettingsItem`、`ThemePalettePicker`（四色圆盘 + 自定义）、`ThemeModeSelector` / `ThemeToggle`、`CloseActionSelect` / `LanguageSelect`（占位）/ `TagLimitInput` / `CacheCleanup` / `VersionInfo`、`SourceSettingsPanel`（数据源开关/顺序 + Bangumi / Hikarinagi 用户级 OAuth 授权区：只显示授权状态+授权登录/重新授权/退出登录，不提供开发者配置（凭据/回调/scope））、`settingsCollapseSpacer.ts`。

## Utils（`src/utils/`）

| 文件 | 职责 |
| --- | --- |
| `storage.ts` | localStorage 封装：字符串/布尔/JSON 读写（异常静默、validate 收敛、坏数据回落 fallback） |
| `ripple.ts` | 全站按钮/下拉触发器/日期框点击波纹（指针位置扩散，respect reduced-motion） |
| `scrollFade.ts` | `v-scroll-fade` 指令（滚动边缘渐隐，ResizeObserver + MutationObserver） |
| `dropdownMenu.ts` | `richOption`（标题+描述+图标）与 `renderRichDropdownRow` |
| `toast.ts` | 基于 naive discrete message 的 toastSuccess/Warning/Error/Info/Loading（带进度条与淡出） |
| `metaFormat.ts` | `toMessage` / `formatBytes` / `fileUrl` / `looksLikeWorkId` / `buildSummaryRows` |
| `statsChart.ts` | `formatDuration` / `formatAxisDuration` / `shortDay` / `chartPalette` / `baseChartOption` / `chartTooltip` / `verticalAreaGradient` / `hexToRgba` |
| `chartColors.ts` | 图表 10 色（明暗两套）、`mergeToSlices` |
| `chartOptions.ts` | `buildDonutOption`（环图工厂）、`axisTooltip` / `axisLabel` / `valueAxis` |
| `statsFormat.ts` | `splitHoursMinutes`、零值文案常量、`StatsOverviewItem` 类型 |
| `echartsSetup.ts` | ECharts 模块注册与 `StatsChartOption` 类型 |
| `externalLink.ts` | `installExternalLinkHandler`：全站 http(s) 外链交给系统浏览器打开 |
| `motion.ts` | `prefersReducedMotion`：减弱动态效果偏好判断 |
| `color.ts` | 颜色换算/校验/palette 推导 |
| `clipboard.ts` | `copyText`（带降级） |

## 布局与样式约定

- 响应式用容器查询（`@container`，命名容器 `home-page` / `lib-body` / `workpage` / `stats-body` 等），不用 `@media`（DPR 1.25 + 侧栏折叠改宽度）。
- 页面根常被 MainLayout 合并 `flex-1 min-w-0 ... p-6` 类；fullBleed 页（/works）`p-0`。
- 跨组件共享样式放 `global.css`（`.multi-chip*`、`.work-pick-option*`、`.work-card`、`.source-select`、`.app-date-picker--capsule` 等）；其余放各自 scoped。
- 点击反馈只用颜色/缩放(.97)/波纹，不改布局宽度；数字 tabular-nums；加载文字固定。

## 测试口径

- 类型检查：`./node_modules/.bin/vue-tsc --noEmit`；构建：`./node_modules/.bin/vite build --mode production`。
- 实机自测：`WAILS_MCP=1 wails3 dev -config ./build/config.yml -port 9245`（MCP `http://127.0.0.1:9099/mcp`，工具 `js_eval` / `dom_query` / `mouse_click` / `keyboard_type` / `call_bound_method`）；
  9245 被占且 9099 未监听时，可构建 `go build -tags mcp -o "$TEMP/SilverRoom-mcp.exe" .` 另起实例（main.go embed `frontend/dist`）。
- 测试脚本放 `%TEMP%` 或 `scripts/dev/`（gitignore）；改过用户数据要还原。
