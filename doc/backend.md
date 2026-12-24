# 后端 (Go)

## 入口 `main.go`

| 函数 / 代码 | 说明 |
| --- | --- |
| `main()` | 启动时先识别 `silverroom://` OAuth 回调参数并转发给等待中的实例后退出；随后注册服务 → `application.New` → 建窗口与托盘 → `app.Run()` |
| 服务注册段 | 依次注册 `WindowService`、`TodoService`、`database.SQLiteService`、`getmeta.MetaApiService`、`LibraryService`、`scan.ScanService`、`DialogService`、`game.GameService`、`screenshot.ScreenshotService`、`stats.StatsService`、`save.SaveService`、`SettingsService`、`LogService`、`appruntime.AppRuntimeService` |
| 窗口参数 | 1200×741，无边框，最小 900×556；标题 `SilverRoom`，`EnableFileDrop` 开启；`windowService.Window` 指向该窗口 |
| `assets` 变量 | `//go:embed all:frontend/dist` 嵌入前端产物，作为 `AssetOptions.Handler` 的资源来源 |
| 托盘与事件 | `trayIcon` 嵌入 `build/windows/icon.ico`；托盘图标唤回窗口、菜单提供「显示主窗口」「退出程序」；注册 `time`、`screenshot-saved`、`screenshot-error` 事件；系统文件拖放转发为 `files-dropped` 事件 |
| 退出钩子 | `app.OnShutdown` 调用 `getmeta.ClearCacheDir()` 清理搜索缩略图缓存 `cache/`（`covers/` 是入库存档，不动） |

SQLite 数据源为工作目录下的 `SilverRoomDB.db`。

## 数据模型 `internal/model/`

| 文件 | 类型 | 说明 |
| --- | --- | --- |
| `todo.go` | `Todo` | `ID, Title, Description, Completed, SortOrder, CreatedAt, UpdatedAt` |
| `todo.go` | `CreateTodoDTO` | `Title, Description` |
| `todo.go` | `UpdateTodoDTO` | `*Title, *Description, *Completed`（指针=可选字段） |
| `todo.go` | `TodoStats` | `Total, Completed, Pending` |
| `library.go` | `LibraryWork` | 作品冗余列 + 原始元数据 `RawJSON`；封面 / hero 落地记录 `CoverFile` / `HeroImageFile`；日桶 `PlayTimeDay`；标签集合 `TagSet` |
| `play_stats.go` | `PlayDayTotal` / `PlayWorkRank` / `PlayHourBucket` / `PlayTagCount` / `PlayOverview` | 数据分析的聚合行与总览 |
| `save_path.go` | `SavePath` | 存档路径候选（`Kind` 取 local / unity / godot / appdata / documents / mygames / manual，`Exists` 不入库、每次现场判断） |

## 数据库层 `internal/database/`

| 文件 | 说明 |
| --- | --- |
| `sql_service.go` | `SQLiteService`（Wails 内置 sqlite，纯 Go 无需 CGO）、通用执行方法、`todos` 表初始化与迁移 |
| `library_repo.go` | 游戏库表惰性创建与读写：`library_works`、`library_cover_files`、`work_play_time`、`work_play_sessions`、`work_save_paths`、`work_tags`、`work_tag_edits`；来源常量 `SourceDLsite` / `SourceSteam` / `SourceVNDB` / `SourceBangumi` / `SourceHikarinagi` |
| `settings_repo.go` | `app_settings` 表及 `GetSetting` / `SetSetting` / `GetAllSettings` |
| `stats_repo.go` | 统计查询：`ListPlayDayTotals`、`ListPlayWorkRanks`、`ListPlayTagCounts`、`ListPlaySessionSpans`、`GetPlayOverview` |
| `save_repo.go` | 存档路径表：`ListSavePaths`、`UpsertSavePath`、`DeleteSavePathByID`、`SetDefaultSavePath` |

| 函数 | 说明 |
| --- | --- |
| `ServiceStartup(ctx, opts)` | 服务启动钩子：`DB.Open()` + `initAllTables` |
| `ServiceShutdown(ctx, opts)` | 服务关闭钩子 |
| `initAllTables(ctx, s)` | 创建 `todos` 表并执行幂等迁移（`ensureTodoSortOrderColumn` 补列回填、`ensureTodoPriorityColumnRemoved` 移除已下线的 priority 列） |
| `Execute(ctx, query, args...)` | 加锁执行写操作（增删改） |
| `Query(ctx, query, args...)` | 加锁返回多行 `[]map[string]interface{}` |
| `QueryRow(ctx, query, args...)` | 加锁返回单行，无记录时报错「没有找到记录」 |
| `GetLastInsertID(ctx)` | `SELECT last_insert_rowid()`，兼容 int64 / int / float64 |
| `Transaction(ctx, fn)` | BEGIN → fn → COMMIT，出错 ROLLBACK |

> `todos` 表结构：`id INTEGER PRIMARY KEY AUTOINCREMENT, title TEXT NOT NULL, description TEXT, completed INTEGER DEFAULT 0, sort_order INTEGER DEFAULT 0, created_at DATETIME, updated_at DATETIME`。

## Todo 服务 `internal/service/todo_service.go`

### 辅助

| 函数 | 说明 |
| --- | --- |
| `rowToTodo(row)` | `map` → `model.Todo`（需类型断言） |
| `rowToStats(row)` | 统计行 → `model.TodoStats` |

### CRUD（均带 3 秒 `context.WithTimeout`）

| 函数 | 说明 |
| --- | --- |
| `Create(ctx, dto)` | INSERT（`sort_order` 取当前最小值 − 1，新条目排最上面）→ `GetLastInsertID` → `GetByID` |
| `GetByID(ctx, id)` | 单条查询 |
| `GetAll(ctx)` | 全部，排序 `sort_order ASC, id DESC` |
| `GetByStatus(ctx, completed)` | 按完成状态过滤 |
| `Update(ctx, id, dto)` | 动态拼 SQL，仅更新非 nil 字段，附 `updated_at` |
| `ToggleComplete(ctx, id)` | `completed` 在 0 / 1 间切换 |
| `Delete(ctx, id)` | 按 ID 删除 |
| `DeleteByIDs(ctx, ids)` | 批量删除（单条 `IN (...)` SQL） |
| `DeleteAll(ctx)` | 清空表 |
| `Reorder(ctx, ids)` | 按给定的完整顺序把 `sort_order` 重写为 0,1,2…（事务） |

### 统计

| 函数 | 说明 |
| --- | --- |
| `GetStats(ctx)` | 一次查询出 total / completed / pending |

## 窗口服务 `internal/service/window_service.go`

| 函数 | 说明 |
| --- | --- |
| `MinimizeWindow()` | 最小化 |
| `ToggleMaximizeWindow()` | 最大化 / 还原切换 |
| `CloseWindow()` | 关闭窗口 |
| `IsWindowMaximised()` | 返回是否最大化 |
| `HideWindow()` / `ShowWindow()` | 隐藏到托盘 / 恢复显示并聚焦 |
| `IsWindowVisible()` | 返回窗口当前是否可见 |
| `MoveCursorToWindowPoint(x, y, viewportW, viewportH, scale)` | 把系统鼠标指针平滑移到窗口内容区内的指定点 |

结构体字段 `Window *application.WebviewWindow` 在 `main.go` 中创建窗口后赋值。

## 游戏库服务 `internal/service/library_service.go`

| 文件 | 说明 |
| --- | --- |
| `library_service.go` | 抓取 / 入库 / 列表 / 删除 / 标签 / 游玩状态 / 用户评分 / 更新元数据 / 封面 data URL / 收藏占位 |
| `library_supplement.go` | 自动补源与补源预览：`PreviewSupplement`、`ApplySupplement`，后台补源完成后发 `library-auto-supplement` 事件 |
| `library_change_source.go` | 作品换来源：`ChangeSource` |
| `library_tag_migration.go` | 启动时迁移旧标签数据：`ServiceStartup`、`MigrateLegacyTags` |
| `cover_backfill.go` / `cover_fallback.go` | 封面回填与降级图片生成 |
| `hero_image.go` | 作品 hero 图：`HeroImage` |
| `work_image.go` | 换图 / 裁剪：`PickImageFile`、`SetWorkImage`、`SetWorkImageData`、`WorkImageCropSource` |
| `image_file_names.go` | 封面 / hero 文件名生成 |

导出方法：`Fetch`、`Store`、`List`、`Remove`、`GetTags`、`SetTags`、`SetPlayStatus`、`SetUserRating`、`UpdateMeta`、`EnsureWorkImages`、`HeroImage`、`ChangeSource`、`PreviewSupplement`、`ApplySupplement`、`CoverDataURL`、`SteamHeroImage`、`PickImageFile`、`SetWorkImage`、`SetWorkImageData`、`WorkImageCropSource`、`GetFavorite`、`SetFavorite`。其中 `GetFavorite` / `SetFavorite` 暂未实现，返回 `ErrNotImplemented`（定义在 `internal/service/errors.go`）。

请求类型：`FetchWorkRequest`、`StoreRequest`、`UpdateMetaRequest`、`ChangeSourceRequest`、`ApplySupplementRequest`、`WorkImageRequest`、`WorkImageDataRequest`。

## 游戏启动服务 `internal/service/game/`

| 文件 | 说明 |
| --- | --- |
| `game_service.go` | 启动 / 状态 / 设置监视程序 / 启动方式 / 启动配置 / 打开游戏文件夹 |
| `play_time.go` | 游玩会话跟踪、时长落库与关闭结算（`ServiceShutdown`） |
| `launch_windows.go` / `launch_other.go` | 按扩展名启动程序（exe / bat / cmd / ps1 / lnk）、启动参数、管理员身份、启动前 / 退出后脚本 |
| `process_windows.go` / `process_other.go` | 运行状态与进程检测 |
| `open_folder_windows.go` / `open_folder_other.go` | 打开游戏文件夹 |
| `open_url.go` / `open_url_windows.go` / `open_url_other.go` | 用系统浏览器打开外部链接 |

导出方法：`SetMonitorPath`、`Status`、`Launch`、`OpenGameFolder`、`SetLaunchMode`、`UpdateLaunchConfig`、`OpenExternalURL`；请求 / 返回类型见 `SetMonitorPathRequest`、`SetLaunchModeRequest`、`UpdateLaunchConfigRequest`、`GameStatus`、`GameLaunchResult`、`MonitorPathState`、`GameFolderResult`、`GameLaunchModeState`、`GameLaunchConfigState`。

启动与监视分离：`launch_path` 是启动程序（exe/bat/cmd/lnk，空 = 跟随监视程序），`monitor_path` 是监视程序（.exe，用于运行状态、计时与截图提醒；旧 `game_path` 迁移而来）；`launch_args`、`run_as_admin`、`pre_launch_script`、`post_exit_script` 同表存储。启动前脚本同步执行（60 秒超时，失败不启动），退出后脚本在会话结算时异步执行。

## 应用运行时长 `internal/service/appruntime/`（`AppRuntimeService`）

- 表 `app_runtime_sessions(id, started_at, ended_at, heartbeat_at)`（unix 秒，`ended_at=0` 表示进行中）；`ServiceStartup` 先按心跳结算上次未结束会话再插入新会话，后台每 30 秒更新心跳；`ServiceShutdown` 结算当前会话。
- 导出方法：`DayTotals(ctx, from, to string) ([]AppRuntimeDay, error)`：本地日期闭区间，按本地日切分会话累加秒数（首页热力图数据源）。

## 获取元数据 `internal/service/getMeta/`（package `getmeta`）

| 文件 | 说明 |
| --- | --- |
| `meta_service.go` | Wails 服务 `MetaApiService`：搜索 / 抓取 / 封面下载 / 缩略图缓存 / 清除缓存 |
| `sources.go` | 来源注册表 `SourceAdapter`：DLsite、Steam、VNDB、Bangumi、Hikarinagi；`GetSource` / `ListSources` / `SourceIDs` |
| `getFromDlsite.go` | DLsite 作品页解析（`MetaService`，`net/http` + `goquery`） |
| `getFromSteam.go` / `steam_browse.go` / `steam_endpoints.go` / `steam_tag_filter.go` | Steam 商店抓取、搜索、匹配、统计与标签过滤 |
| `vndb.go` / `vndb_tag_zh.go` | VNDB 抓取与标签中文翻译 |
| `bangumi.go` | Bangumi 搜索与作品抓取 |
| `hikarinagi.go` | Hikarinagi 搜索与作品抓取 |
| `cover_store.go` | 封面落盘与旧封面目录迁移：`ImportCoverFile`、`MigrateLegacyCoverDir` |
| `http_proxy.go` / `http_proxy_windows.go` / `http_proxy_other.go` | HTTP 客户端与系统代理 |
| `source_auth.go` / `oauth_credentials.go` / `secret_dpapi_windows.go` / `secret_dpapi_other.go` | 数据源授权与凭据（见「数据源授权」） |

`MetaApiService` 已注册为 Wails 服务；导出的前端入口包括 `FetchWork`、`SearchWorks`、`SearchSource`、`ResolveSourceInput`、`FetchSource`、`SearchBangumi`、`FetchBangumiWork`、`SearchVndb`、`FetchVndbWork`、`SearchHikarinagi`、`FetchHikarinagiWork`、`SearchSteamWorks`、`MatchSteamAppByFolder`、`FetchSteamStats`、`DownloadCover`、`DownloadCoverForSource`、`CacheCover`、`CacheCoverForSource`、`ImportCoverFile`、`CoversDir`、`CacheDir`、`CacheInfo`、`ClearCache`、`FetchSteamWork`、`FetchSteamEnglishName`。

### DLsite 解析 `getFromDlsite.go`

抓取 DLsite 作品页（音声 / 游戏）。不依赖第三方 DLsite 库，只用 `net/http` + `goquery`。

| 函数 | 说明 |
| --- | --- |
| `NewMetaService(options ...MetaOption)` | 默认 `http.Client{Timeout: 20s}`、`tagLimit=24` |
| `WithHTTPClient(*http.Client)` / `WithTagLimit(int)` | 可注入客户端、限制标签数 |
| `(*MetaService) GetWorkByID(ctx, id)` | 按 RJ/RE/VJ 取单个作品 → `*DLsiteWork` |
| `(*MetaService) SearchWorkByName(ctx, keyword)` | 搜索，返回 `[]DLsiteSearchItem` |
| `(*MetaService) SearchResultPage(ctx, keyword, page)` | 带分页信息的搜索 |
| `(*MetaService) GetWorkByName(ctx, keyword)` | 搜索取首个再抓详情 |
| `NormalizeDLsiteID(raw)` | 抽 RJ/RE/VJ 编号，转大写、保留前导零（返回 `(id, ok)`） |

解析内部：`parseWork`（双模板）、`parseProductInfo`（新 `dt/dd`）、`parseOutline`（旧 `#work_outline` 兼容）、`parseProductJSONLD`（价格 / 评分 / 社团 / 简介）、`extractSummary`、`extractCoverURL`、`extractTags`、`parseSearchItem`、`fetchDocument`。`outlineValueAny` / `productInfoLinkAny` / `productInfoPartsAny` 处理中日文标签差异。

### 能拿到的数据（`DLsiteWork`，json tag 全 camelCase）

`ID` `Name` `AlternateID`(拼音 slug) `Maker` `MakerID` `Series` `SeriesID` `WorkType` `AgeRating` `FileFormats[]` `FileSize` `ReleaseDate` `Price` `Currency` `PriceUntil` `Rating` `RatingCount` `CoverURL` `Summary` `Tags[]` `Outline[]` `SourceURL` `FetchedAt`

`Outline[]` 额外原样带出：`作者` `シナリオ` `イラスト` `声優` `音楽` `その他` `対応言語` `ジャンル`（页面加字段不用改后端）。

**标签 `Tags`**：分类（`dd a[href*="/genre/"]`）+ 作品形式（按 a/span 元素取）+ 社团名 / 作者 / 剧情 / 插画 / 声优（按元素取）+ 年龄；用 `splitTagText` 按空白与 `/` 切分、去重，上限 64。多值字段不能取整段 dd 文本（中文页相邻元素无空白，会粘成一串）。

**作品标签（合并编辑）**：`work_tags`（`UNIQUE(source, work_id, tag)`，惰性建表，存用户整理后的整份列表）+ `work_tag_edits`（「已改写」标记，用来区分「从没整理过」与「整理成空」）+ `LibraryService.GetTags/SetTags`（整份读写：单条 ≤32 字、≤128 条；`SetTags` 是唯一写标签入口）。详情页把抓来的 `tags` 与它对成一份列表编辑，保存后重抓元数据也不会被冲掉。

`SearchWorkByName` 每项只有 `ID` / `Name` / `Cover`。

### 拿不到的

曲目表与试听音频（`ol.work_tracklist_list` 在当前页面不存在，Vue 渲染）、销量 / 愿望单 / 评论数 / 折扣率、社团与系列的详情页、多语言版本对应关系、评论正文。

### 解析约束

1. 必须用 HTTPS；`http://` 会被重定向，部分网络下直接超时。
2. 前导零不能丢：`RJ01721474` 丢了 0 → 404「該当作品がありません」。
3. 必须发带中文 locale 的 `Cookie`（在 `fetchDocument` 中写死），否则 R18 页内容退化；注意标签文字会跟着 locale 变成中文（社团名 / 发售日 / 文件容量…）。
4. 标题只取 `#work_name` 的文本，不要往里找 `<a>`。
5. 页面解析以 `div.c-productInfo` 的 `dt.c-productInfo__key → dd.c-productInfo__value` 为主，价格 / 评分 / 社团 / 拼音 / 简介走 `<script type="application/ld+json">` 的 Product，旧 `#work_outline` 仅作兼容回退；只认旧选择器会得到「只有名字 + 封面」的空壳。
6. 标签多语言：`社团名/サークル名`、`发售日/販売日`、`文件容量/ファイル容量`…；genre 用 `dd a[href*="/genre/"]` 识别，`SeriesID` 取 `title_id/SRI…` 链接，`MakerID` 取 `maker_id/RG…` 或 JSON-LD `brand.url`。
7. 必须判 `FindStringSubmatch` 长度（否则单作会 panic）。
8. `CoverURL` 取 `og:image` 优先（标准封面 560×420）。

### 图片源

`img.dlsite.jp` 不需要 Cookie、不需要 Referer，可直连下载。同一封面的档位：`modpub/…/RJ01721474_img_smp1.jpg`（1470×1000）、`modpub/…/RJ01721474_img_main.jpg`（560×420，`og:image` 即此）、`modpub/…/RJ01721474_img_main.webp`（同尺寸）、`resize/…/RJ01721474_img_main_240x240.jpg`（240×240）。

### 测试 `new_template_test.go`

fixtures 在 `internal/service/getMeta/testdata/`：`work_new_RJ01232863.html`（日文标签精简页）、`work_new_zh_RJ01232863.html`（中文页面）、`work_new_zh_tags_RJ01721474.html`（中文标签页）。用例：`TestParseWorkNewTemplate`、`TestParseWorkChineseTemplate`、`TestParseWorkTagsIncludeDetailFields`、`TestParseWorkPreviewImages`、`TestSplitTagText`；`TestParseWorkRejectsPageWithoutName` 保证页面再变时宁可报错也不返回空壳。

## 本地扫描 `internal/service/scan/`（package `scan`，`ScanService`）

| 函数 | 说明 |
| --- | --- |
| `ScanExecutablesInSubfolders(ctx, root)` | 通用：读根目录 + 每个一级子文件夹各一层，返回 `GameScanResult{Root, Folders, Skipped}`（每个文件夹带 `executables[]{fileName,name,path,size}`）。根目录自身的 exe 不算、不递归、没有 exe 的文件夹不进结果；读不动的文件夹进 `Skipped` |
| `ScanSubfolders(ctx, root)` | 只读根目录一层，返回一级子文件夹信息 |
| `ScanSubfolderNames(ctx, root)` | 只读根目录一层，返回一级子文件夹名（不打开子文件夹，给已规范命名的库省 I/O） |
| `ScanExecutablesAtDepth(ctx, root, depth)` / `ScanSubfoldersAtDepth(ctx, root, depth)` | 按指定层级深度扫描 |
| `ScanSteamGameFolders(ctx)` | 读注册表找 Steam → 读 `libraryfolders.vdf` 拿到全部库 → 对每个 `<库根>\steamapps\common` 复用子目录扫描；跨库去重、按名排序；找不到 Steam 返回 `ErrSteamNotFound` |
| `ScanSteamApps(ctx)` | 解析 Steam 已安装应用列表 |
| `PickGameExecutable(ctx, folderPath, folderName)` | 在文件夹里挑出游戏可执行文件 |
| `SteamCoverImage` / `SteamHeroImage` | 读取 Steam 本机缓存封面 / hero 图 |

路径统一转绝对路径；`.exe` 大小写不敏感。跨平台逻辑在 `scan.go` / `steam.go` / `steam_apps.go` / `steam_resolve.go`，Steam 定位拆成 `steam_windows.go`（`HKCU\...\Steam\SteamPath` → `HKLM\...\InstallPath`，64/32 位视图都试）与 `steam_other.go`（非 Windows 空实现），测试为 `scan_test.go` / `scan_depth_test.go` / `steam_test.go` / `steam_apps_test.go`。前端封装 `frontend/src/services/scanService.ts`，供游戏库「扫描添加」用。

## 系统对话框 `internal/service/dialog_service.go`（`DialogService`）

| 函数 | 说明 |
| --- | --- |
| `PickDirectory(title)` | 系统「选择文件夹」框：`app.Dialog.OpenFile().CanChooseFiles(false).CanChooseDirectories(true)`，`AttachToWindow(app.Window.Current())`；用户取消返回空串 + nil |
| `PickExecutable(title)` | 系统「选择文件」框，过滤 `*.exe`，用于选择游戏程序；用户取消返回空串 + nil |

`PromptForSingleSelection` 内部用 `InvokeSync` 切主线程，从服务 goroutine 调用安全；`application.Get()` 取全局实例。前端封装在 `scanService.ts` / `gameService.ts` 的 `pickDirectory` / `pickExecutable`。

## 存档服务 `internal/service/save/`（package `save`，`SaveService`）

| 文件 | 说明 |
| --- | --- |
| `save_service.go` | 存档路径列出 / 重新探测 / 手动增删 / 设默认 / 打开文件夹；`AutoDetectForWork` 供 `LibraryService.Store` 入库后自动探测 |
| `detect.go` | 探测规则：注册表 / 游戏目录 / 常见存档目录（`Kind` 见 `model.SavePath`） |
| `open_folder_windows.go` / `open_folder_other.go` | 打开存档目录 |

导出方法：`ListSavePaths`、`RescanSavePaths`、`RescanSavePathsFromFolder`、`AddSavePath`、`RemoveSavePath`、`SetDefaultSavePath`、`OpenSaveFolder`、`OpenSavePath`。表为 `work_save_paths`（`internal/database/save_repo.go`）。

## 数据分析服务 `internal/service/stats/`（package `stats`，`StatsService`）

| 文件 | 说明 |
| --- | --- |
| `stats_service.go` | 区间归一、按小时切分、补零日历等纯计算与对外查询 |

导出方法：`Overview`、`DayTotals`、`WorkRanks`、`HourBuckets`、`TagBuckets`；辅助函数 `DescribeRange`。入参类型：`RangeRequest`、`RankRequest`、`TagRequest`。数据来自 `work_play_time` / `work_play_sessions`，只读本地库，不联网。

## 应用设置服务 `internal/service/settings_service.go`（`SettingsService`）

| 函数 | 说明 |
| --- | --- |
| `Get(ctx, key)` / `Set(ctx, key, value)` / `GetAll(ctx)` | 读写 `app_settings` 表 |
| `GetSourceSettings(ctx)` / `SetSourceSettings(ctx, settings)` | 数据源启用 / 补源 / 顺序配置，键 `sources.config`；读取时与 `getmeta.ListSources()` 合并，新来源自动补默认项 |

授权相关方法（`settings_source_auth.go`）：`GetSourceAuth`、`SaveSourceAuth`、`AuthorizeSource`、`CancelAuthorizeSource`、`LogoutSource`；包级回调入口 `DeliverOAuthCallback`、`IsOAuthCallbackArg`、`ForwardOAuthCallback`。详见「数据源授权」。

## 截图服务 `internal/service/screenshot/`（`ScreenshotService`）

- 口径：F11 全局热键仅在本应用通过 `GameService.Launch` 启动的游戏运行期间注册（`GameTracker` 接口回调，游戏退出 / 会话结算 / 关闭时注销）；只截当前游戏窗口客户区（PrintWindow `PW_RENDERFULLCONTENT` 优先，失败 / 全黑回退屏幕 BitBlt）；保存到 `工作目录\screenshots\<作品标题>\<标题>_YYYYMMDD_HHmmss.png`（与 `SilverRoomDB.db`、`covers/`、`cache/` 同级；标题清洗 + `app_settings` 记录 `screenshots.dir.<source>|<workID>` 文件夹映射，标题改名不丢旧图；启动时把旧目录 `%USERPROFILE%\Pictures\SilverRoom` 的截图迁移到新目录）。
- 导出方法：`ServiceStartup`、`List(ctx, workID, source)`（缩略图 360px JPEG data URL + 原图宽高）、`Read(ctx, path)`（原图 data URL，校验路径在根目录内）、`Delete(ctx, path)`、`OpenFolder(ctx, workID, source)`、`CaptureNow(ctx)`（调试 / 测试用；无运行中游戏返回 `saved=false`）；`TrackRunningGame` / `UntrackRunningGame` / `ClearTrackedGames` / `ServiceShutdown` 供 `GameService` 与 Wails 关闭钩子调用。
- 事件：`screenshot-saved`（`{path,title,source,workId,name}`）、`screenshot-error`（`{message}`）；前端 `App.vue` 监听弹 toast，`WorkScreenshots` 监听刷新列表。
- 游戏内 OSD：截图保存成功后异步在游戏窗口右上角显示约 2.5 秒「截图已保存」置顶提示（`osd_windows.go`：分层窗、不激活、不抢焦点、鼠标穿透，独占全屏下不可见属系统行为）；无游戏窗口或失败只记日志，不影响保存与事件。
- 依赖：`golang.org/x/sys/windows`（RegisterHotKey / EnumWindows / GDI）与 `golang.org/x/image/draw`（缩略图缩放）；非 Windows 用 `*_other.go` 空实现。
- 文件：`service.go`（服务与生命周期）、`capture_logic.go` / `capture_windows.go` / `capture_other.go`、`hotkey_windows.go` / `hotkey_other.go`、`tracking.go`、`files.go`、`pixels.go`、`thumb.go`、`open_folder_windows.go` / `open_folder_other.go`。

## 前端可调用的绑定

`frontend/bindings/SilverRoom/internal/service/`（自动生成，勿手改）：

- `TodoService.*`：`Create, GetByID, GetAll, GetByStatus, Update, ToggleComplete, Delete, DeleteByIDs, DeleteAll, Reorder, GetStats`
- `WindowService.*`：`MinimizeWindow, ToggleMaximizeWindow, CloseWindow, IsWindowMaximised, HideWindow, ShowWindow, IsWindowVisible, MoveCursorToWindowPoint`
- `SQLiteService.*`（`database/`）：`ServiceStartup, ServiceShutdown, Execute, Query, QueryRow, GetLastInsertID, Transaction` 及游戏库 / 设置 / 存档 / 统计仓储方法
- `MetaApiService.*`（`getMeta/`）：见「获取元数据」
- `LibraryService.*`：见「游戏库服务」
- `ScanService.*`（`scan/`）：见「本地扫描」
- `DialogService.*`：`PickDirectory, PickExecutable`
- `GameService.*`（`game/`）：见「游戏启动服务」
- `AppRuntimeService.*`（`appruntime/`）：见「应用运行时长」
- `ScreenshotService.*`（`screenshot/`）：见「截图服务」
- `StatsService.*`（`stats/`）：见「数据分析服务」
- `SaveService.*`（`save/`）：见「存档服务」
- `SettingsService.*`：见「应用设置服务」

导出名规则：Go 方法名首字母大写即前端函数名。

## 数据源授权（OAuth）

文件：`internal/service/getMeta/source_auth.go`（令牌存取 / 换取 / 刷新 / DPAPI 加解密入口）、
`internal/service/getMeta/secret_dpapi_windows.go`（`CryptProtectData` 封装，非 Windows 为 `secret_dpapi_other.go`）、
`internal/service/settings_source_auth.go`（保存 / 读取 / 授权 / 登出状态 + 本机回调转发服务）、
`internal/service/oauth_protocol_windows.go`（写 `HKCU\Software\Classes\<scheme>` 协议注册，非 Windows 为 `oauth_protocol_other.go`）、
`main.go`（启动时识别 `silverroom://` 回调参数并转发给等待中的实例）。

- 两个来源都是用户级授权码流程：Bangumi（bgm.tv OAuth）与 Hikarinagi（OIDC + PKCE S256，公共客户端）。
- 回调按来源区分（`getmeta.RedirectURIForSource`）：Hikarinagi = `silverroom://callback`（浏览器唤起第二个进程 POST 到 `127.0.0.1:47820/oauth/relay` 后立即退出，不启用 Wails 全局单实例）；Bangumi = `http://127.0.0.1:47820/callback`（等待时临时监听 `/callback` 并直接返回中文结果页）。两种回调形态代码都支持。
- 取消与端口释放：`SettingsService.CancelAuthorizeSource` 投递取消并等待流程收尾；超时 / 回调 / 取消都会立即关闭监听并清空 pending，之后才换令牌；`AuthorizeSource` 开始前先取消残留流程。前端等待期间显示「取消授权」按钮。
- 后端默认 HTTP 客户端 `newMetaHTTPClient` 自动跟随代理：先环境变量，否则 Windows 系统代理（`http_proxy_windows.go` 读注册表 Internet Settings，回环直连）；`getMeta` 的 DLsite / Steam / VNDB / Bangumi / Hikarinagi 与令牌端点共用。
- Hikarinagi 固定配置（更换应用时只改 `source_auth.go` 顶部常量并同步控制台）：
  - `HikarinagiPublicClientID = "hkn_GgvUt6hQBr82ubbi"`（测试用公共客户端 ID，非密钥）
  - `HikarinagiRedirectURI = "silverroom://callback"`、`BangumiRedirectURI = "http://127.0.0.1:47820/callback"`（控制台需登记对应地址）
  - `HikarinagiDefaultScope = "openid profile offline_access catalog:full"`（授权 URL 自动带 `prompt=consent`）
  - 授权端点 `HikarinagiAuthorizeURL`、令牌端点 `HikarinagiTokenURL`、撤销端点 `HikarinagiRevokeURL`（包级变量，单测可覆盖）
- Bangumi：`BangumiOAuthAuthorizeURL` / `BangumiOAuthTokenURL`；refresh 必须带 `redirect_uri`；登录后用 `GET /v0/me` 取昵称与头像。
- 应用凭据（`oauth_credentials.go` + 本机隐藏文件）：`BangumiBuiltinAppID / BangumiBuiltinAppSecret / HikarinagiBuiltinClientID` 是 var，支持 `-ldflags -X` 注入；本机隐藏文件 `oauth_credentials.local.go`（已被 `.gitignore` 忽略，绝不提交 GitHub）的 `init()` 负责填入真实值，模板见 `oauth_credentials.local.go.example`。`BangumiEffectiveCredentials()` / `HikarinagiEffectiveClientID()` 优先用内置值，未内置时分别退回设置里保存的 App ID/Secret 与 `source_auth.go` 的测试常量；内置 Secret 不会写进数据库。设置页只展示授权状态与授权 / 重新授权 / 退出登录按钮，不提供开发者配置（Client ID / Secret / 回调 / scope）。
- 令牌端点认证：公共客户端只传 `client_id`（不带 Basic / client_secret）；Hikarinagi refresh_token 每次轮换并覆盖保存；`invalid_grant` 等失效错误会清掉本地令牌，网络错误保留令牌以便重试。
- 存储：`app_settings` 的 `sources.auth.bangumi` / `sources.auth.hikarinagi`；`clientSecret / accessToken / refreshToken / idToken` 落库前用 Windows DPAPI（当前用户）加密成 `dpapi:<base64>`，读取时自动解密；无前缀的旧明文值兼容读取。`SourceAuthConfig` 另存 `accountName / accountAvatar / userId` 供设置页展示（非敏感）。
- 安全口径：`GetSourceAuth` / `SourceAuthState` 绝不返回 secret 或任何 token；token 交换与刷新只由后端 HTTPS 请求完成；Bangumi App Secret 与 Hikarinagi Client ID 由本地隐藏文件提供（不进仓库、设置页不展示），公共客户端 ID 不是密钥。
