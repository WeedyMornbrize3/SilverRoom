# SilverRoom i18n 迁移可行性报告

> 调研日期：2026-12-22（快照约 13:48）。只读调研，未改任何业务代码。
> 口径：`frontend/src` 下 `.vue/.ts` 去掉注释后统计「中文文案处数」= 模板文本节点 + 模板属性 + 脚本字符串字面量；
> 后端 `internal/**` 下 `.go` 去注释后统计含中文的字符串字面量，测试文件单列；纯中文注释、`//` 注释不计。
> 行号以本快照为准；调研过程中仓库有新功能（截图相关）在并行落地，数字会有小幅增长。

## 0. 结论先行

1. **技术可行，没有架构性障碍**。naive-ui 的全局 locale 已经接好（`frontend/src/styles/naive.ts` 导出了 `zhCN`/`dateZhCN`，`App.vue` 的 `n-config-provider` 已经传了 `locale`/`date-locale`），只差把静态常量变成响应式并落一个语言状态。不需要引入 `@vicons`、`date-fns` 或 SSR/路由语言前缀。
2. **工作量主要在「文案抽取」，不在框架**：前端 145 个源文件里 101 个含中文，共 **1247 处**（模板文本 315 + 模板属性 220 + 脚本字面量 712）；去重后约 1010 条不同字符串（扣除解析字典/日志后约 900+ 条可翻 key）。后端生产代码另有 **724 处**中文串，其中 **508 处（70%）是返回给前端的 error 文案**。
3. **推荐路线**：`vue-i18n@11.5.3`（`legacy: false`）+ naive-ui 自带 locale（`zhCN`/`enUS`/`jaJP` 与对应 `dateLocale`）。语言包用 TS 模块，不引入 `@intlify/unplugin-vue-i18n`（暂不需要改 `vite.config.ts`，避免碰当前锁定的 Vite 8.2.2 / UnoCSS 组合）。
4. **后端文案不要逐条翻译**。Wails 绑定只把 Go `error` 的 `Error()` 字符串抛到前端（`toMessage` 有 40 个调用点），建议保留中文作为兜底/日志，仅对高频用户可见错误改成「错误码 + 前端映射」；注意 `internal/database/library_repo.go:359-360` 用中文字符串做了 `strings.Contains(err.Error(), "没有找到记录")` 逻辑判断，必须先改成 sentinel error。
5. **是否值得做**：若近期没有英文/日文用户，全量迁移（预计 **21~33 人日**、不含数据源语言）性价比低；若计划发布给非中文用户，建议**先做 Phase 0 + Phase 1（约 3~5 人日）锁定 key 规范与基础设施**，再按页面分批迁移，不要和功能迭代混在一个 PR。拖延的代价是文案量随功能增长（本次快照间隔内计数已增加约 5%）。

## 1. 现状盘点

### 1.1 前端硬编码中文（`frontend/src`）

共扫描 145 个文件（95 `.vue` + 50 `.ts`），**101 个文件含中文文案**，合计 1247 处；文案中文字符约 8481 个（不含注释）。

| 目录 | 文件数（有中文） | 模板文本 | 模板属性 | 脚本字面量 | 合计 |
| --- | ---: | ---: | ---: | ---: | ---: |
| `components/works` | 21 (20) | 170 | 71 | 207 | **448** |
| `components/library` | 11 (11) | 67 | 49 | 101 | **217** |
| `stores` | 10 (8) | 0 | 0 | 103 | **103** |
| `views` | 6 (5) | 19 | 31 | 43 | **93** |
| `composables` | 8 (3) | 0 | 0 | 71 | **71** |
| `components/todo` | 6 (5) | 14 | 21 | 24 | **59** |
| `components/settings` | 12 (9) | 14 | 19 | 22 | **55** |
| `services` | 10 (8) | 0 | 0 | 44 | **44** |
| `components/stats` | 14 (10) | 9 | 4 | 28 | **41** |
| `components/meta` | 15 (9) | 16 | 14 | 8 | **38** |
| `components/layout` | 3 (2) | 6 | 11 | 14 | **31** |
| `utils` | 14 (6) | 0 | 0 | 25 | **25** |
| `styles` | 4 (1) | 0 | 0 | 12 | **12** |
| `router` / 根目录 / `components/ui` | 1 / 3 / 5 | 0 | 0 | 5 / 3 / 2 | **10** |
| **合计** | **145 (101)** | **315** | **220** | **712** | **1247** |

重点拆解：

- **分布高度集中**：`components/works` + `components/library` 占 53%（665 处）；单文件最多：`WorkVndbDetails.vue`、`WorkEditorForm.vue`、`ScanPanel.vue`、`WorkDataSourceCard.vue`、`stores/metaStore.ts`（55 处脚本字面量）、`composables/useWorkInfo.ts`（48 处，多为字段标签）。
- **属性/无障碍文案量大**：`aria-label` 103、`title` 47、`placeholder` 28、`label` 13、`description` 11、`positive-text`/`negative-text` 各 5、`alt` 4、`hint`/`empty-text` 各 2。只翻可见正文会留下大量中文悬浮提示和读屏名称。
- **动态拼接多**：**154** 个模板字符串含 `${}` 插值（如 `ScanPanel.vue` 的「严格取第 ${n} 层文件夹…」「${n} 款入库失败」、`TodoItem.vue` 的「${n} 分钟前」、`LibraryContextMenu.vue` 的「选择「${name}」的游戏程序」）；约 61 行三元/条件文案；需改成命名插值。
- **toast 集中**：72 处 `toastSuccess/Warning/Error/Info/Loading` 调用含中文，分布在 17 个文件；全部经 `utils/toast.ts`（统一入口，改造成本可控）。另有 store 里直接拼 `失败：${toMessage(err)}` 的 40 处调用。
- **格式化集中度中等**：时长在 `utils/statsChart.ts:14` 的 `formatDuration`（「0 分 / 不到 1 分 / x 分 / x 小时 / x 小时 y 分」），`formatAxisDuration` 已用 `2h/30m`（天然无语言）；`utils/statsFormat.ts` 有 `EMPTY_PLAY_TEXT`/`SUB_MINUTE_TEXT`；`composables/useWorkInfo.ts` 还有一处「不到 1 分钟」；`TodoItem.vue` 自写相对时间「分钟前/小时前/天前/月日」；`WeekdayDurationChart.vue` 有 `WEEKDAY_LABELS` 7 项；**12 处**硬编码 `toLocaleString('zh-CN')`/`toLocaleDateString('zh-CN')`（`useWorkInfo.ts`、`WorkSteamStats.vue`、`TodoItem.vue`、`metaFormat.ts`）。ECharts tooltip 用 HTML 拼接，5 个图表文件含中文 `<br/>` 字符串。
- **测试缺口**：前端 `frontend/package.json` 无 vitest/playwright 等测试依赖，迁移验证只能靠 `vue-tsc` + `vite build` + 手工矩阵；建议补一个只读的「残留中文扫描」脚本作为验收门。

### 1.2 后端 Go 返回给前端的中文（`internal/**`）

95→当前 111 个 `.go` 文件（生产 69 / 测试 42）。含中文字符串字面量 2291 处：**生产 724、测试 1567**。生产 724 按语句上下文粗分：

| 类型 | 数量 | 说明 / 典型位置 |
| --- | ---: | --- |
| error 返回 | **508 (70%)** | `database/library_repo.go`（84 处，如「数据库未就绪」「查询游戏库失败: %w」）、`service/library_service.go`（34）、`game/game_service.go`（28） |
| 其它（数据标签/Message/字典） | 185 | `getMeta/vndb.go` 的字段标签、`getFromSteam.go` 的 `addOutline("开发商"…)`、`game_service.go` 的 `result.Message`（13 处用户提示，如「还没有记录这个游戏的启动位置」）、DLsite 解析字典 |
| 日志（`fmt.Printf`/`log`） | 24 | 仅内部日志，不必翻 |
| label（启发式归类） | 7 | 如 `getMeta/steam_browse.go` 的「%d%% 好评」、`stats_service.go` 的「全部时间」 |

生产侧分布：`getMeta` 244、`service` 163、`database` 127、`screenshot` 68（调研期间新功能）、`save` 47、`game` 37、`scan` 33、`stats` 5；**48/69** 个生产文件含中文串。

处理建议：

- **错误文案是用户可见的**：Wails JS 绑定 `$Call.ByID` 把 Go error 的 message 直接 reject，前端 `toMessage()` 再展示到 toast/错误态。508 处中大部分是「读取 xxx 失败: %w」这类技术前缀，逐条翻译收益低；建议保留中文兜底，把高频用户动作（启动游戏、存档、扫描、换源、校验）抽成错误码。
- **逻辑耦合必须先拆**：`internal/database/library_repo.go:359-360` 用 `strings.Contains(err.Error(), "没有找到记录")` 判断缓存未命中，是全仓唯一一处按中文错误文本做分支的地方；改文案前要换成哨兵错误/`errors.Is`。
- **元数据标签也在后端生成**：`getMeta/vndb.go`（`add("平台"… "语言"… "游玩时长" "开发状态" "VNDB 评分")`，以及 `已完成/制作中/已取消`）、`getFromSteam.go`（开发商/发行商/平台/类型/评测数/成就/官网、作品类型「游戏/试玩版/工具/原声音乐…」）。这些会随 `raw_json` 缓存留在库里，切换界面语言不会自动变；要么约定只翻「展示层标签」、旧数据保持原样，要么做一次数据清洗/映射。
- **不要翻的**：`getFromDlsite.go` 的 `社团名/发售日/文件容量…` 等中日字段匹配字典、`steam_tag_filter.go` 的标签过滤字典——它们是解析逻辑，不是 UI。
- **数据源返回语言**：Steam 请求固定 `l=schinese&cc=CN`（`getFromSteam.go:32`、`steam_browse.go:104/156/331`）且 `Accept-Language: zh-CN`，简介、类型、Steam 标签、评价标签都会以中文入库。界面切英文后作品数据仍是中文；这是数据层决策，不在纯前端 i18n 范围内。

### 1.3 数据层：内置字典 vs 用户数据

| 应翻译（内置字典，前端可集中收口） | 不应翻译（用户/来源数据） |
| --- | --- |
| `services/sources.ts`：3 条数据源 `description`、「未知来源」 | 作品标题、DLsite/Steam/VNDB 原始简介与字段值 |
| `services/libraryService.ts`：5 个游玩状态 label（想玩/在玩/玩过/搁置/弃坑）+ 5 条 description（键是英文，已是好设计） | 用户标签、自定义标签、存档路径、游戏路径 |
| `styles/themePresets.ts`：主题名/描述（「默认」「难道你们不觉得这很神圣吗」是产品彩蛋，需拍板）、「自定义」名称与描述 | 用户创建/输入的一切文本、TODO 内容 |
| `WorkHero.vue` / `WorkVndbDetails.vue` 的 `LANG_LABELS`（各 10 项） | `work.outline` 原始 label/value、社团名、系列名 |
| `WeekdayDurationChart.vue` 的 `WEEKDAY_LABELS`、图表 tooltip/图例 | Steam 中文数据（受后端 `l=schinese` 影响） |
| 后端生成的非错误标签：VNDB/Steam 字段名、作品类型、对话框过滤器（「可执行程序」「图片」） | 数据库文件路径、日志 |

原则：**翻译 key 只覆盖「界面文案 + 内置字典」；作品元数据保持原样显示**。注意 `useWorkInfo.ts` 的 `coveredLabels` 列表（社团名/发售日等）是过滤已有字段用的解析式比较，不应纳入翻译。

### 1.4 naive-ui locale 与系统层

- **已配置但为静态**：`frontend/src/App.vue:49-53` 的 `n-config-provider` 已传 `:locale="naiveLocale"`、`:date-locale="naiveDateLocale"`，来源 `styles/naive.ts:17-18` 是 `export const naiveLocale = zhCN` / `zhCN = dateZhCN` 常量——**切语言时不会响应**。需要改成 `computed`/`reactive`（建议把 `locale`/`dateLocale` 一并放进响应式 `naiveConfig`）。
- **`createDiscreteApi` 需要同步**：`styles/naive.ts:38` 的 `discrete = createDiscreteApi(['message','notification'], { configProviderProps: naiveConfig })` 目前只传 theme/themeOverrides；如切换语言，toast 等脱离组件树的实例也要拿到 locale（否则 naive 内置日程/日期提示不一致）。
- **naive-ui 2.45.3 自带 locale**：`node_modules/naive-ui/es/locales` 含 `zhCN`/`enUS`/`jaJP` 及 `dateZhCN`/`dateEnUS`/`dateJaJP`；`n-popconfirm` 默认按钮「确认/取消」读 locale（4 个文件使用），`n-date-picker` 读 `dateLocale`（项目通过 `AppDatePicker.vue` 用于 `StatsPage.vue`、`WorkEditorForm.vue`）。**无需额外安装 date-fns/@vicons**。
- **系统层**：`main.go:131` 窗口 `Title: "SilverRoom"`（品牌名，不翻）；`main.go:120` `Description: "SilverRoom 桌面客户端"`；托盘菜单 `main.go:187`「显示主窗口」、`:192`「退出程序」；托盘 tooltip 是品牌名；没有其它 Wails 应用菜单。系统层中文要么接受 v1 不翻，要么由后端按 `app_settings` 的 `ui.language` 重建托盘菜单（需在主线程操作并实机验证）。文件对话框过滤器 `internal/service/dialog_service.go` 的「可执行程序」、`work_image.go` 的「图片」也属于系统层。
- **DateFormat 性能**：naive 的 `date-picker` 自带 date-fns locale；`toLocaleString('zh-CN')` 12 处需随语言切换；`Intl.RelativeTimeFormat` 可替掉 TodoItem 的相对时间。

### 1.5 设置页与语言占位组件

- `frontend/src/components/settings/LanguageSelect.vue`：已存在但 `disabled`，只有一个选项「简体中文」，`aria-label="界面语言（暂未支持切换）"`，宽度硬编码 `132px`；注释明确「前后端均未接入 i18n」。
- `frontend/src/views/SettingPage.vue:33` 在「通用」里挂了 `<LanguageSelect v-model="language" />`，`:106` 的 `const language = ref('zh-CN')` 只是局部状态，未持久化。
- `frontend/package.json` 与 `frontend/package-lock.json` 均无 `vue-i18n`；`frontend/src` 下没有 `i18n/` 或 `locales/`。项目文档 `doc/conventions.md`、`README.md`、`PROJECT_CONTEXT.md` 均记录 LanguageSelect「仅占位，未接 i18n」。

## 2. 方案对比

| 方案 | 能力/事实（已核实） | 成本与限制 |
| --- | --- | --- |
| **vue-i18n 11.5.3** | 2026-12-21 发布的最新稳定版，peer `vue ^3.0.0`（当前 vue 3.5.45）；Composition API 模式 `createI18n({ legacy: false })`（v11 弃用 Legacy API，v12 移除）；支持命名插值、plural `|` 规则、fallback、懒加载、Intl 日期/数字格式化、TS 类型 | 需新增 1 个依赖（unpacked 1.45MB）；全量生产包 `vue-i18n.global.prod.js` 实测 63.7KB min / 21.3KB gzip，官方支持 feature flags 裁剪 legacy/full-install，或配合 unplugin 用 runtime-only；**仅用 runtime 编译时无需改 vite 配置**；桌面本地加载可接受 |
| **naive-ui NConfigProvider locale** | 已有 `zhCN`/`enUS`/`jaJP` + `dateZhCN`/`dateEnUS`/`dateJaJP`；`App.vue` 已接；无需新依赖、不改 Vite | 只覆盖 naive 组件自身文案（Popconfirm/DatePicker/Empty 等），不能翻业务文案；需改静态导出为响应式 |
| **自研轻量字典** | 零依赖，`t('key')` + 简单 `{n}` 替换即可起步 | 1247 处、154 个插值、72 个 toast、508 条后端错误没有现成 plural/回退/懒加载/类型约束；语言一多会重造 vue-i18n；维护成本转移给自己，不推荐 |

**补充**：`@intlify/unplugin-vue-i18n` 当前最新 11.2.10，可在 locale 文件变大后用于构建期预编译与按语言 chunk 懒加载；它属于 devDependency，只加 Vite 插件、不改 Vite 版本，但会动 `vite.config.ts`，建议 Phase 2 之后再评估。桌面端是单用户本地应用，**不需要** SSR、URL 前缀（项目用 hash 路由 `createWebHashHistory`）或 SEO 考虑。

**推荐**：vue-i18n 11 + naive-ui locale。语言包放 TS 模块（`src/i18n/locales/zh-CN.ts`、`en-US.ts`），避免 JSON import/JSON key 转义问题，也能用 `typeof zhCN` 做 key 类型约束。默认语言 `zh-CN`，`fallbackLocale: 'zh-CN'`，缺失 key 只开发期告警。

## 3. 推荐落地方案与分阶段步骤

> 估算按 1 人日 ≈ 6 小时有效工作 + 自测；包含改代码、翻译、手工验收，不含纯翻译外包。

**Phase 0 · 基建（1.5~2.5 人日）**
- 新增依赖 `vue-i18n@11.5.3`（lockfile 同步更新，遵守项目「版本锁定」约定）。
- 新增 `frontend/src/i18n/index.ts`（`createI18n`、`legacy:false`、`globalInjection:true`、`fallbackLocale`）与 `frontend/src/i18n/locales/{zh-CN,en-US}.ts`。
- 新增语言状态（建议 `frontend/src/stores/Locale.ts`，或扩展 `stores/App.ts`）：locale 持久化到 `app_settings` 的 `ui.language` + localStorage 快速恢复（照抄 `stores/Theme.ts` 的「DB 权威 + localStorage 缓存」模式）；同步 `document.documentElement.lang`。
- 改 `frontend/src/styles/naive.ts`：`naiveLocale`/`naiveDateLocale` 改为 computed（把 locale/dateLocale 放入响应式配置对象，discrete API 也共用）；改 `App.vue` 无需换结构；`main.ts` 在 `mount` 前恢复 locale 并 `app.use(i18n)`。
- 定义 key 规范：按领域分层，如 `common.action.cancel`、`settings.language.label`、`library.scan.depthTip`、`errors.launch.noPath`；禁止用中文/整句做 key；带变量用命名插值 `{count}/{name}`；同一文案在不同布局场合不复用 key 以便各自调整。

**Phase 1 · 试点（1~2 人日）**
- 选 `SettingPage.vue` + `components/settings/*`（55 处）+ `components/layout/TitleBar.vue`（退出确认弹层、窗口控制 `aria-label`/`title`）做试点，不选 works/library 这类高密度页面。
- 启用 `LanguageSelect`（至少先能切换 `zh-CN/en-US`），验证 naive Popconfirm、AppDatePicker、Toast 的文案/日期随语言变化；在 `900×556`（最小窗口）与默认 `1200×741` 下检查设置项、确认弹层是否溢出/换行抖动。
- 产出验收：切换后无残留中文（可用临时 grep 脚本检查），刷新/重启后语言保持；`vue-tsc` + `vite build` 通过。

**Phase 2 · 全量抽取（12~18 人日）**
- 推荐顺序（按依赖从底到上）：`utils`（toast/format/metaFormat）→ `services`（sources/playStatus 字典）→ `composables` → `stores`（metaStore/libraryStore 的 toast 与错误前缀）→ `views` → `components/{layout,meta,stats,todo}` → `components/{works,library}`（最大头）。
- 动态文案：`t('key', { n, name })` 替换 154 个模板字符串与 61 处三元文案；toast 调用统一 `t(...)`；`toMessage` 的兜底句也翻。
- 格式化：`formatDuration`/`statsFormat` 常量为「接收 t 的函数或 computed」；相对时间用 `Intl.RelativeTimeFormat`；日期/数字统一 `Intl.DateTimeFormat(locale)` 或 vue-i18n datetime；清理 12 处 `'zh-CN'`；ECharts tooltip 保持 `<br/>` 外壳在代码里，只翻文本片段（不要整段 HTML 塞进语言包）。
- 模块级常量（`LIBRARY_PLAY_STATUSES`、`THEME_PRESETS`、`LANG_LABELS`）不要在模块加载时固化 `t()`，改成 `computed`/带 `t` 参数的函数。
- 工作节奏建议每页「抽 key → 填 en-US → 人工过稿 → 截图比对」为一个闭环；工作量粗估 80~120 处/人日（含检查）。

**Phase 3 · 切换、持久化与系统层（2~3 人日）**
- `LanguageSelect` 打开选项（`zh-CN` 简体中文 / `en-US` English / 若拍板则 `ja-JP` 日本語）；状态存 `ui.language`；与 naive locale 联动；不改变 hash 路由。
- 系统层二选一：**(A) 首版接受托盘菜单中文**；**(B)** 前端切换时通知后端（可在 `app_settings` 写 `ui.language` 后由设置服务读取），主线程重建托盘菜单/应用 `Description`/文件对话框过滤器。B 需实机验证 Wails 托盘重建。
- 首次启动默认语言建议固定 `zh-CN`（或读取系统语言，需拍板）；`LanguageSelect` 在迁移完成前保持禁用诚实占位，避免半成品入口。

**Phase 4 · 后端文案（5~8 人日，可选）**
- 推荐「错误码 + 前端映射」：高频用户动作先做（启动游戏、存档探测、扫描深度、换源、入库校验、数据库未就绪），Go 侧错误带稳定 code（如 `E_LAUNCH_NO_PATH`），前端映射到 `errors.*`；中文原文继续作 fallback/日志。**先实测 Wails v3 自定义 error 经绑定传递时是否只剩 message**，必要时用 message 前缀编码。
- 过渡方案：后端读取 `ui.language`，对高频错误按语言返回；缺点是 Go 侧维护第二份文案表。
- 前置：把 `library_repo.go:360` 的字符串匹配改掉；改完跑 `go test ./...`（项目有 42 个测试文件，含中文断言/字典要回归）；`result.Message`（game/save/meta）与 VNDB/Steam 展示标签另行归类，不要被 508 条错误裹进去。

## 4. 风险与成本

| 风险 | 影响 | 缓解 |
| --- | --- | --- |
| **key 命名与重构面** | 1247 处抽 key 是一次大 diff，组件名/结构变化会让旧 key 难找 | 用领域语义 key（非组件文件名）；TS `typeof zhCN` 类型检查 + CI/脚本查未用与缺失 key；按页分 PR，方便回滚与 review |
| **英文/日文长度导致布局抖动** | 中文 2~4 字按钮的英文可能长 50%+；模板已有 4 处内联固定 px 宽、13 处 `w-[Npx]`、14 处 `min-width`；侧栏展开固定 250px（`stores/Sidebar.ts`），`WorkSubnav` 4 个 tab、`SettingsItem`、`LibraryToolbar`、图表图例、toast 标题、`LanguageSelect` 132px 宽均可能换行/溢出 | 文案切换控件使用固定槽位（如语言下拉 `min-width` 而非 `width`），文本容器允许 `min-width:0` + `truncate`+`title`；`toast.ts` 的 120 字符截断按语言评估；验收矩阵加入最小窗 `900×556` 与 1.3~1.5 倍伪本地化文案；注意 `WorkRankList.vue` 有 `transition: width`（进度条，不随文案，但别把文案宽度塞进动画） |
| **无障碍/悬浮提示遗漏** | 103 处 aria-label + 47 title + 28 placeholder 若漏翻，英文界面仍有中文读屏/悬浮提示 | 抽取清单把属性单列；验收时开 DevTools/读屏抽检；动态绑定（如 TitleBar 的最大化/还原）两个分支都要翻 |
| **富文本与图表 tooltip** | 无 `v-html`/`innerHTML`（0 处），但 5 个 ECharts tooltip 用 `<br/>` 拼 HTML，`MetaTextBlock` 等展示原始富文本 | 语言包只放纯文本 + 插值；HTML 壳留在组件；原始作品简介不翻 |
| **数据层与用户数据边界** | 误翻标签/标题会把用户数据污染进 locale；Steam/旧 `raw_json` 的中文标签切语言不变 | 见 1.3 清单；后端标签展示层映射；Steam 语言参数单独立项 |
| **后端错误文案耦合** | 唯一字符串匹配点在 `library_repo.go:360`；Wails error 只传 message，结构化信息丢失 | 先改哨兵/错误码；保留中文兜底；跑 `go test ./...`；Phase 4 单独排期 |
| **测试口径与回归** | 前端无单测/E2E；文案改动面大，易漏 aria、工具栏、弹窗按钮 | 交付「残留中文扫描脚本」作为静态门禁 + 手工 smoke 清单（语言切换持久化、日期选择器、Popconfirm、toast、最小窗口布局、设置页重启保持）；后端 `go test` |
| **语言包维护** | 两语言约 1800~2000 条（含后端映射），后续每个新功能需同步更新 | 仅保留 zh-CN 为源语言；en-US 缺 key 回退 zh-CN；要求 PR 同时更新语言包；语言数量控制在 2~3 个 |
| **依赖与打包** | 新增 vue-i18n 与可能的 Vite 插件；项目当前 Vite 8.2.2/UnoCSS 66.8.1 有历史 HMR 回归教训 | 先不装 unplugin；锁 lockfile；构建验证 `vue-tsc && vite build`；不升 Vite |

**成本汇总（估算）**：Phase 0 1.5~2.5 + Phase 1 1~2 + Phase 2 12~18 + Phase 3 2~3 + Phase 4 5~8 = **约 21~33 人日**（zh-CN + en-US，不含 Steam/DLsite 数据语言）。若只做 Phase 0~3（后端错误保留中文兜底）：**约 16~25 人日**。新增日语约在抽取/翻译/QA 上再加 30~50%。

**是否值得做 / 何时做**：

- 只服务中文个人用户：**不值得全量做**；保持现状或只把 LanguageSelect 继续禁用即可。
- 计划做英文/日文发行（DLsite/VNDB 用户跨语言）：**值得做**，但分两批：先 Phase 0+1（约 3~5 人日，趁组件已拆分、结构稳定时把规范和基建定下来，**避免以后新文案继续硬编码**）；再单独排期 Phase 2（至少 12 人日，按页面提交，不混功能迭代）；Phase 3 放发布前；后端错误文案首批仅做高频错误，其余中文兜底。
- 不建议现在就把 508 条后端错误 + Steam/VNDB 数据语言全量纳入；这些属于跨层数据语言问题，会显著拉长首版周期且收益有限。

## 5. 需要用户拍板的决策点

1. **默认语言**：固定 `zh-CN`，还是首次启动跟随系统语言？建议默认 `zh-CN`（当前用户与现有数据均为中文）。
2. **目标语言列表**：v1 只做 `zh-CN + en-US`，是否同时上 `ja-JP`？（ja 会显著增加翻译/验收成本；若面向 DLsite 用户可后补。）
3. **key 风格**：领域分层点号 key（如 `settings.language.label`）是否符合口味？是否接受 TS 模块语言包 + `typeof` 类型检查（vs JSON 文件）。
4. **后端错误文案策略**：错误码 + 前端映射（推荐）、后端按语言返回、还是首版不翻仅中文兜底？是否允许把高频错误单独抽码？
5. **数据层/内置字典范围**：主题预设名与彩蛋描述（「难道你们不觉得这很神圣吗」）、数据源描述、VNDB 语言标签、作品类型名要翻吗？Steam/DLsite 抓取的数据语言是否跟随界面（需要后端改 `l=` 参数与旧数据刷新，建议另立需求）？
6. **系统层**：窗口/托盘菜单、应用 Description、文件对话框过滤器是否纳入 v1？还是首版接受中文系统层？
7. **LanguageSelect 占位**：迁移完成前保持「禁用 + 暂未支持」的诚实占位，还是直接从设置页移除？
8. **验收口径与门禁**：是否接受「无前端自动化测试，仅静态扫描脚本 + 手工 smoke 清单」作为 Phase 2 验收？是否需要补 Playwright/单测（会另增工作量）？
9. **持久化键名与迁移**：使用 `app_settings` 的 `ui.language` + localStorage 缓存（与 `ui.theme` 一致）；老用户升级默认 `zh-CN` 是否可接受？
10. **是否引入构建插件**：是否同意 Phase 2 前不引入 `@intlify/unplugin-vue-i18n`（不改 Vite 配置），待语言包明显变大后再评估懒加载？

## 附：统计方法与复现说明

- 前端：Node 只读脚本遍历 `frontend/src/**/*.{vue,ts}`；SFC 取 `<template>`（到最后一个 `</template>`）与 `<script>`；模板去 HTML 注释后，分别统计「去掉标签后的中文文本节点」「属性值含中文的写法」「脚本去 `//`/`/* */` 注释后字符串字面量含中文的个数」；插值按是否含 `${` 判断；去重按字面量原文。数字包含少量解析用字典/正则字符串（如 `useWorkInfo.ts` 的 `coveredLabels`），所以「可翻 key」略小于 1010。
- 后端：Node 只读脚本遍历 `internal/**/*.go`，去注释并提取 `"..."` / `` `...` `` 字面量，按所在行是否含 `fmt.Errorf/errors.New`、打印语句、`label/description/Message` 等做启发式归类；测试文件（`_test.go`）单列。
- 版本核实：`frontend/node_modules/naive-ui/package.json` = 2.45.3，`vue` = 3.5.45；`npm view vue-i18n` = 11.5.3；`@intlify/unplugin-vue-i18n` = 11.2.10；vue-i18n 官方文档（Optimization / Getting Started / Pluralization / Breaking Changes v11）与 npm tarball 内 `vue-i18n.global.prod.js` 体积实测（63,731 B min / 21,307 B gzip）。
- 相关文件：`frontend/src/App.vue`、`frontend/src/styles/naive.ts`、`frontend/src/utils/statsChart.ts`、`frontend/src/utils/statsFormat.ts`、`frontend/src/utils/toast.ts`、`frontend/src/utils/metaFormat.ts`、`frontend/src/components/settings/LanguageSelect.vue`、`frontend/src/views/SettingPage.vue`、`frontend/src/services/sources.ts`、`frontend/src/services/libraryService.ts`、`frontend/src/styles/themePresets.ts`、`main.go`、`internal/database/library_repo.go`、`internal/service/getMeta/vndb.go`、`internal/service/getMeta/getFromSteam.go`、`internal/service/dialog_service.go`。
