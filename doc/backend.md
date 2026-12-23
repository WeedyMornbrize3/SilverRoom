# 后端 (Go)

## 入口 `main.go`

| 函数 / 代码 | 说明 |
| --- | --- |
| `main()` :33 | 注册服务 → `application.New` → 建窗口 → `app.Run()` |
| 服务注册 :36-52 | `WindowService` / `TodoService` / `database.SQLiteService` 注入 |
| 窗口参数 :66-81 | 1200×741，无边框，最小 900×556 |
| `assets` :20 | `//go:embed all:frontend/dist` 嵌入前端产物 |

## 数据模型 `internal/model/todo.go`

| 类型 | 行 | 字段 |
| --- | --- | --- |
| `Todo` | 9 | `ID, Title, Description, Priority(0/1/2), Completed, CreatedAt, UpdatedAt` |
| `CreateTodoDTO` | 20 | `Title, Description, Priority` |
| `UpdateTodoDTO` | 27 | `*Title, *Description, *Priority, *Completed`（指针=可选字段） |
| `TodoStats` | 35 | `Total, Completed, Pending` |

## 数据库层 `internal/database/sql_service.go`

| 函数 | 行 | 说明 |
| --- | --- | --- |
| `ServiceStartup(ctx, opts)` | 20 | 服务启动钩子：`DB.Open()` + `initAllTables` |
| `ServiceShutdown(ctx, opts)` | 36 | 服务关闭钩子 |
| `initAllTables(ctx, s)` | 43 | 建表：`todos`（IF NOT EXISTS） |
| `Execute(ctx, query, args...)` | 66 | 执行写操作（增删改） |
| `Query(ctx, query, args...)` | 70 | 返回多行 `[]map[string]interface{}` |
| `QueryRow(ctx, query, args...)` | 74 | 返回单行，无记录时报错「没有找到记录」 |
| `GetLastInsertID(ctx)` | 85 | `SELECT last_insert_rowid()`，兼容 int64/int/float64 |
| `Transaction(ctx, fn)` | 106 | BEGIN → fn → COMMIT，出错 ROLLBACK |

> 表结构：`todos(id PK AUTOINCREMENT, title NOT NULL, description, priority DEFAULT 1, completed DEFAULT 0, created_at, updated_at)`

## Todo 服务 `internal/service/todo_service.go`

### 辅助

| 函数 | 行 | 说明 |
| --- | --- | --- |
| `rowToTodo(row)` | 21 | `map` → `model.Todo`（需类型断言） |
| `rowToStats(row)` | 266 | 统计行 → `model.TodoStats` |

### CRUD（均带 3 秒 `context.WithTimeout`）

| 函数 | 行 | 说明 |
| --- | --- | --- |
| `Create(ctx, dto)` | 45 | INSERT → `GetLastInsertID` → `GetByID` |
| `GetByID(ctx, id)` | 69 | 单条查询 |
| `GetAll(ctx)` | 90 | 全部，排序 `completed ASC, priority DESC, created_at DESC` |
| `GetByStatus(ctx, completed)` | 114 | 按完成状态过滤 |
| `Update(ctx, id, dto)` | 143 | 动态拼 SQL，仅更新非 nil 字段，附 `updated_at` |
| `ToggleComplete(ctx, id)` | 199 | `completed = CASE WHEN 1 THEN 0 ELSE 1 END` |
| `Delete(ctx, id)` | 226 | 按 ID 删除 |
| `DeleteAll(ctx)` | 245 | 清空表 |

### 统计

| 函数 | 行 | 说明 |
| --- | --- | --- |
| `GetStats(ctx)` | 286 | 一次查询出 total / completed / pending |
| `GetPriorityStats(ctx)` | 314 | `map[priority]count` |

> ⚠️ :284 标记 `bug need-fix`：`GetStats` 已被绑定导出，签名勿随意改动。

## 窗口服务 `internal/service/window_service.go`

| 函数 | 行 | 说明 |
| --- | --- | --- |
| `MinimizeWindow()` | 13 | 最小化 |
| `ToggleMaximizeWindow()` | 20 | 最大化 / 还原切换 |
| `CloseWindow()` | 32 | 关闭窗口 |
| `IsWindowMaximised()` | 39 | 返回是否最大化 |

> 结构体字段 `Window *application.WebviewWindow` 在 `main.go:83` 赋值。

## 获取元数据 `internal/service/getMeta/getFromDlsite.go`（DLsite，package `getmeta`）

抓取 DLsite 作品页（音声 / 游戏）。**不依赖任何第三方 DLsite 库**，只用 `net/http` + `goquery`；`go.felesatra.moe/dlsite` 已从 `go.mod` 移除。
⚠️ **尚未在 `main.go` 注册为服务**，所以前端绑定里还没有它。

| 函数 | 行 | 说明 |
| --- | --- | --- |
| `NewMetaService(options ...MetaOption)` | 126 | 默认 `http.Client{Timeout: 20s}`、`tagLimit=24` |
| `WithHTTPClient(*http.Client)` / `WithTagLimit(int)` | 116 / 121 | 可注入客户端、限制标签数 |
| `(*MetaService) GetWorkByID(ctx, id)` | 143 | 按 RJ/RE/VJ 取单个作品 → `*DLsiteWork` |
| `(*MetaService) SearchWorkByName(ctx, keyword)` | 160 | 搜索，返回 `[]DLsiteSearchItem` |
| `(*MetaService) GetWorkByName(ctx, keyword)` | 185 | 搜索取首个再抓详情 |
| `NormalizeDLsiteID(raw)` | 430 | 抽 RJ/RE/VJ 编号，转大写、**保留前导零** |

解析内部：`parseWork` :250（双模板）、`parseOutline`（旧 `#work_outline`）、`parseProductInfo`（新 `dt/dd`）、`parseProductJSONLD`（价格/评分/社团/简介）、`extractSummary`、`extractCoverURL`、`extractTags`、`parseSearchItem`、`fetchDocument`（发 `Cookie: adultchecked=1; locale=zh-cn`）。`outlineValueAny` / `productInfoLinkAny` / `productInfoPartsAny` 处理中日文标签差异。

### 能拿到的数据（`DLsiteWork`，json tag 全 camelCase）

`ID` `Name` `AlternateID`(拼音 slug) `Maker` `MakerID` `Series` `SeriesID` `WorkType` `AgeRating` `FileFormats[]` `FileSize` `ReleaseDate` `Price` `Currency` `PriceUntil` `Rating` `RatingCount` `CoverURL` `Summary` `Tags[]` `Outline[]` `SourceURL` `FetchedAt`

实测（`:64`）：

| 字段 | RJ01721474 | RJ01682332 |
| --- | --- | --- |
| 作品名 | 【简体中文版】ELF PARADISE～… | 【簡体中文版】乙女の花園…【CV.涼本あきほ】 |
| 社团 / ID | 青春×フェティシズム / `RG51931` | RaRo / `RG49556` |
| 系列 / 系列ID | `ELF PARADISE` / `SRI0000043774` | 空 / 空 |
| 作品形式 / 年龄 | ボイス・ASMR / `R18` | ボイス・ASMR / `全年齢` |
| 文件格式 / 容量 | `[WAV mp3 mp4同梱]` / `16.83GB` | `[WAV MP3同梱]` / 空 |
| 发售日 | `2026-09-26` | `2026-10-07` |
| 价格 / 币种 / 有效期 | `1540` / `JPY` / `2026-10-24T00:00:00+09:00` | `1650` / `JPY` / 空 |
| 评分 / 评价数 | `5` / `16` | `4.81` / `43` |
| 简介长度 | 4799 字符 | 2417 字符 |
| 标签 | 10 个 | 10 个 |

`Outline[]` 额外原样带出：`作者` `シナリオ` `イラスト` `声優` `音楽` `その他` `対応言語` `ジャンル`（页面加字段不用改后端）。

**标签 `Tags`**：分类（`dd a[href*="/genre/"]`）+ 作品形式（按 a/span 元素取）+ 社团名/作者/剧情/插画/声优（按元素取）+ 年龄；用 `splitTagText` 按空白与 `/` 切分、去重，上限 64。多值字段不能取整段 dd 文本（中文页相邻元素无空白，会粘成一串）。

**作品标签（合并编辑）**：`work_tags`（`UNIQUE(source, work_id, tag)`，惰性建表，存用户整理后的整份列表）+ `work_tag_edits`（"已改写"标记，用来区分「从没整理过」与「整理成空」）+ `LibraryService.GetTags/SetTags`（整份读写：单条 ≤32 字、≤128 条；`SetTags` 是唯一写标签入口）。详情页把抓来的 `tags` 与它对成一份列表编辑，保存后重抓元数据也不会被冲掉。

`SearchWorkByName` 每项只有 `ID` / `Name` / `Cover`。

### 拿不到的

曲目表与试听音频（`ol.work_tracklist_list` 在当前页面**已不存在**，Vue 渲染）、销量/愿望单/评论数/折扣率、社团与系列的详情页、多语言版本对应关系、评论正文。

### 踩坑（改之前必读）

1. **必须 HTTPS**；`http://` 会被重定向，部分网络下直接超时。
2. **前导零不能丢**：`RJ01721474` 丢了 0 → 404「該当作品がありません」。
3. **必须发 `Cookie: adultchecked=1; locale=zh-cn`**（代码里写死中文），否则 R18 页内容退化；注意**标签文字会跟着 locale 变成中文**（社团名/发售日/文件容量…）。
4. **标题只取 `#work_name` 的文本**，不要往里找 `<a>`（现代码没有 `<a>`，第三方库 `Name` 恒空就是这个原因）。
5. **2026-11 页面模板换新版**：`#work_outline` 表格、`#work_maker`、`<meta itemprop="price/ratingValue">` 全没了。现役解析走 `div.c-productInfo` 的 `dt.c-productInfo__key → dd.c-productInfo__value`，价格/评分/社团/拼音/简介走 `<script type="application/ld+json">` 的 Product。只认旧选择器 → **"只有名字+封面"的空壳**（`raw_json` 约 280B），这是用户报"扫描入库只有封面和作品名"的根因。
6. **标签多语言**：`社团名/サークル名`、`发售日/販売日`、`文件容量/ファイル容量`…；genre 用 `dd a[href*="/genre/"]` 识别，`SeriesID` 取 `title_id/SRI…` 链接，`MakerID` 取 `maker_id/RG…` 或 JSON-LD `brand.url`。
7. 必须判 `FindStringSubmatch` 长度（否则单作会 panic）。
8. `CoverURL` 取 `og:image` 优先（已是标准封面 560×420）。

### 图片可以直接爬（实测）

`img.dlsite.jp` DNS 干净（Cloudflare `104.18.24.157` / `104.18.25.157`），**不需要 Cookie、不需要 Referer**，`curl --noproxy '*'` 直连即可（PowerShell `Invoke-WebRequest -OutFile` 会因 .NET 默认代理报 `NonInteractive mode`，别用）。同一封面的 4 个档位：

| 档位 | 尺寸 | 体积 |
| --- | --- | --- |
| `modpub/…/RJ01721474_img_smp1.jpg` | 1470×1000 | 808 KB |
| `modpub/…/RJ01721474_img_main.jpg` | 560×420 | 222 KB（`og:image` 就是它） |
| `modpub/…/RJ01721474_img_main.webp` | 同尺寸 | 38.9 KB |
| `resize/…/RJ01721474_img_main_240x240.jpg` | 240×240 | 45.9 KB |

### 测试 `new_template_test.go`

`testdata/work_new_RJ01232863.html`（日文标签精简页）与 `work_new_zh_RJ01232863.html`（**真实中文页面**，裁掉 style/script 后约 81KB）两个 fixture，断言具体字段；`TestParseWorkRejectsPageWithoutName` 保证页面再变时宁可报错也不返回空壳。旧 `work_RJ01721474.html` / `work_RJ01682332.html` 已随工作区裁剪删除。

## 本地扫描 `internal/service/scan/`（package `scan`，`ScanService`，**已注册**）

| 函数 | 说明 |
| --- | --- |
| `ScanExecutablesInSubfolders(ctx, root)` | 通用：读根目录 + 每个一级子文件夹各一层，返回 `GameScanResult{Root, Folders, Skipped}`（每个文件夹带 `executables[]{fileName,name,path,size}`）。根目录自身的 exe 不算、不递归、没有 exe 的文件夹不进结果；读不动的文件夹进 `Skipped` |
| `ScanSubfolderNames(ctx, root)` | 特定：只读根目录一层，返回一级子文件夹名（不打开子文件夹，给已规范命名的库省 I/O） |
| `ScanSteamGameFolders(ctx)` | 注册表找 Steam → 读 `libraryfolders.vdf` 拿到全部库 → 对每个 `<库根>\steamapps\common` 复用 `ScanSubfolderNames`；跨库去重、按名排序；找不到 Steam 返回 `ErrSteamNotFound` |

路径统一转绝对路径；`.exe` 大小写不敏感。扫描服务统一放在 `internal/service/scan/`（用户要求合并到一个文件夹）：跨平台逻辑在 `scan.go` / `steam.go`，Steam 定位拆成 `steam_windows.go`（`HKCU\...\Steam\SteamPath` → `HKLM\...\InstallPath`，64/32 位视图都试）与 `steam_other.go`（非 Windows 空实现），测试为 `scan_test.go` / `steam_test.go`。**已在 `main.go` 注册**（`application.NewService(scanService)`），前端封装 `frontend/src/services/scanService.ts`，供游戏库「扫描添加」用。

## 系统对话框 `internal/service/dialog_service.go`（`DialogService`）

| 函数 | 说明 |
| --- | --- |
| `PickDirectory(title)` | 系统「选择文件夹」框：`app.Dialog.OpenFile().CanChooseFiles(false).CanChooseDirectories(true)`，`AttachToWindow(app.Window.Current())`；用户取消返回空串 + nil |

`PromptForSingleSelection` 内部用 `InvokeSync` 切主线程，从服务 goroutine 调用安全；`application.Get()` 取全局实例。前端封装 `scanApi.pickDirectory()`。

## 前端可调用的绑定

## 截图服务 `internal/service/screenshot/`（`ScreenshotService`，2026-12-22 新增）

- 口径：F11 全局热键**仅在本应用通过 `GameService.Launch` 启动的游戏运行期间**注册（`GameTracker` 接口回调，游戏退出/会话结算/关闭时注销）；只截当前游戏窗口客户区（PrintWindow `PW_RENDERFULLCONTENT` 优先，失败/全黑回退屏幕 BitBlt）；保存到 `工作目录\screenshots\<作品标题>\<标题>_YYYYMMDD_HHmmss.png`（与 SilverRoomDB.db、covers/、cache/ 同级；标题清洗 + `app_settings` 记录 `screenshots.dir.<source>|<workID>` 文件夹映射，标题改名不丢旧图；2026-12-23 起旧版 `%USERPROFILE%\Pictures\SilverRoom` 的截图在启动时自动迁移到新目录）。
- 导出方法：`List(ctx, workID, source)`（缩略图 360px JPEG data URL + 原图宽高）、`Read(ctx, path)`（原图 data URL，校验路径在根目录内）、`Delete(ctx, path)`、`OpenFolder(ctx, workID, source)`、`CaptureNow(ctx)`（调试/测试用；无运行中游戏返回 `saved=false`）；另实现 `TrackRunningGame` / `UntrackRunningGame` / `ClearTrackedGames` / `ServiceShutdown` 供 `GameService` 与 Wails 关闭钩子调用。
- 事件：`screenshot-saved`（`{path,title,source,workId,name}`）、`screenshot-error`（`{message}`）；前端 `App.vue` 监听弹 toast，`WorkScreenshots` 监听刷新列表。
- 依赖：`golang.org/x/sys/windows`（RegisterHotKey / EnumWindows / GDI）与 `golang.org/x/image/draw`（缩略图缩放），未新增依赖；非 Windows 有 `_other.go` 空实现。

`frontend/bindings/SilverRoom/internal/service/`（**自动生成，勿手改**）
- `TodoService.*`：`Create, GetByID, GetAll, GetByStatus, Update, ToggleComplete, Delete, DeleteAll, GetStats`
- `WindowService.*`：`MinimizeWindow, ToggleMaximizeWindow, CloseWindow, IsWindowMaximised`
- `ScanService.*`：`ScanExecutablesInSubfolders, ScanSubfolderNames, ScanSteamGameFolders`（`frontend/bindings/SilverRoom/internal/service/scan/`）
- `DialogService.*`：`PickDirectory`

导出名规则：Go 方法名首字母大写即前端函数名。

## 数据源授权（OAuth，2026-12-22）

文件：`internal/service/getMeta/source_auth.go`（令牌存取 / 换取 / 刷新 / DPAPI 加解密入口）、
`internal/service/getMeta/secret_dpapi_windows.go`（`CryptProtectData` 封装，非 Windows 为 `secret_dpapi_other.go`）、
`internal/service/settings_source_auth.go`（保存/读取/授权/登出状态 + 本机回调转发服务）、
`internal/service/oauth_protocol_windows.go`（写 `HKCU\Software\Classes\<scheme>` 协议注册）、
`main.go`（启动时识别 `silverroom://` 回调参数并转发给等待中的实例）。

- 两个来源都是用户级授权码流程：Bangumi（bgm.tv OAuth）与 Hikarinagi（OIDC + PKCE S256，公共客户端）。
- 回调按来源区分（`getmeta.RedirectURIForSource`）：Hikarinagi = `silverroom://callback`（浏览器唤起第二个进程 POST 到 `127.0.0.1:47820/oauth/relay` 后立即退出，不启用 Wails 全局单实例）；Bangumi = `http://127.0.0.1:47820/callback`（等待时临时监听 `/callback` 并直接返回中文结果页）。两种回调形态代码都支持。
- 取消与端口释放：`SettingsService.CancelAuthorizeSource` 投递取消并等待流程收尾；超时/回调/取消都会立即关闭监听并清空 pending，之后才换令牌；`AuthorizeSource` 开始前先取消残留流程。前端等待期间显示「取消授权」按钮。
- 后端默认 HTTP 客户端 `newMetaHTTPClient` 自动跟随代理：先环境变量，否则 Windows 系统代理（`http_proxy_windows.go` 读注册表 Internet Settings，回环直连）；`getMeta` 的 DLsite/Steam/VNDB/Bangumi/Hikarinagi 与令牌端点共用。
- Hikarinagi 固定配置（更换应用时只改 `source_auth.go` 顶部常量并同步控制台）：
  - `HikarinagiPublicClientID = "hkn_GgvUt6hQBr82ubbi"`（测试用公共客户端 ID，非密钥）
  - `HikarinagiRedirectURI = "silverroom://callback"`、`BangumiRedirectURI = "http://127.0.0.1:47820/callback"`（控制台需登记对应地址）
  - `HikarinagiDefaultScope = "openid profile offline_access catalog:full"`（授权 URL 自动带 `prompt=consent`）
  - 授权端点 `HikarinagiAuthorizeURL`、令牌端点 `HikarinagiTokenURL`、撤销端点 `HikarinagiRevokeURL`（包级变量，单测可覆盖）
- Bangumi：`BangumiOAuthAuthorizeURL` / `BangumiOAuthTokenURL`；refresh 必须带 `redirect_uri`；登录后用 `GET /v0/me` 取昵称与头像。
- 应用凭据（`oauth_credentials.go` + 本机隐藏文件）：`BangumiBuiltinAppID / BangumiBuiltinAppSecret / HikarinagiBuiltinClientID` 是 var，支持 `-ldflags -X` 注入；本机隐藏文件 `oauth_credentials.local.go`（已被 `.gitignore` 忽略，绝不提交 GitHub）的 `init()` 负责填入真实值，模板见 `oauth_credentials.local.go.example`。`BangumiEffectiveCredentials()` / `HikarinagiEffectiveClientID()` 优先用内置值，未内置时分别退回设置里保存的 App ID/Secret 与 `source_auth.go` 的测试常量；内置 Secret 不会写进数据库。设置页已隐藏所有开发者配置（Client ID/Secret/回调/scope），只保留授权状态与授权/重新授权/退出登录按钮。
- 令牌端点认证：公共客户端只传 `client_id`（不带 Basic / client_secret）；Hikarinagi refresh_token 每次轮换并覆盖保存；
  `invalid_grant` 等失效错误会清掉本地令牌，网络错误保留令牌以便重试。
- 存储：`app_settings` 的 `sources.auth.bangumi` / `sources.auth.hikarinagi`；`clientSecret / accessToken / refreshToken / idToken`
  落库前用 Windows DPAPI（当前用户）加密成 `dpapi:<base64>`，读取时自动解密；无前缀的旧明文值兼容读取。
  `SourceAuthConfig` 另存 `accountName / accountAvatar / userId` 供设置页展示（非敏感）。
- 安全口径：`GetSourceAuth` / `SourceAuthState` 绝不返回 secret 或任何 token；token 交换与刷新只由后端 HTTPS 请求完成；
  Bangumi App Secret 与 Hikarinagi Client ID 由本地隐藏文件提供（不进仓库、设置页不展示），公共客户端 ID 不是密钥。
