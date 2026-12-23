# 约定与注意事项

> 代码风格、注释、分层依赖与声明 / 实现规范见 [code-standards.md](./code-standards.md)（唯一规范入口）。

## 构建 / 运行

| 命令 | 说明 |
| --- | --- |
| `wails3 dev` | 开发模式（热重载前后端） |
| `wails3 build` | 生产构建 → `bin/SilverRoom.exe` |
| `wails3 package` | 打包（Windows → NSIS 安装包） |
| `task dev` | 等价 `wails3 dev -config ./build/config.yml -port 9245` |
| `task build` / `task package` / `task run` | 分发到 `build/<GOOS>/Taskfile.yml`，**本项目已裁剪为只有 windows** |
| `npm run dev` | 仅跑前端 Vite（host `127.0.0.1`，端口 9245，`strictPort`） |
| `npm run build` | `vue-tsc && vite build --mode production`（含类型检查） |
| `npm run build:dev` | `vue-tsc && vite build --minify false --mode development` |
| `npm run check:tokens` / `npm run check:build` | UnoCSS 类名识别检查 / 构建产物 CSS 检查 |

> 本机 `task` CLI 未安装，直接用 `wails3 build` / `wails3 task <name>` 即可（`wails3 task` 内置 task 运行器）。

### ⚠️ 依赖版本以 `package-lock.json` 为准

`frontend/package.json` 中依赖版本多写为 `latest`，实际解析出的版本由 `frontend/package-lock.json` 锁定（当前 lock：`vite` 8.3.8、`unocss` 66.12.0），**`frontend/package-lock.json` 必须纳入版本控制**，不能加回 `.gitignore`，否则每次 clone 都会重新解析依赖版本。

判定方法：在 `frontend/` 下执行 `node -e "console.log(require('./node_modules/vite/package.json').version)"`，或直接看 `frontend/node_modules/vite/package.json`。升级依赖时连同 `package-lock.json` 一起提交。

### 只构建 Windows

`Taskfile.yml` 的 `includes` **只挂载了 `common` 与 `windows`**，`GOOS` 固定为 `windows`：

- `darwin` / `linux` / `ios` / `android` 不在 include 中，因此 `task build` / `package` / `run` 只会分发到 `windows:build` 等。
- 不支持 `wails3 build GOOS=linux` 这类跨平台覆盖（没有对应 include 可分发）。
- 其他平台对应的 `build/<os>/` 目录（`android` / `ios` / `linux` / `docker`）不随仓库提供（`darwin` 只保留 `.gitkeep`）；需要重建某平台时用 `wails3 update build-assets` 重新生成，再把 include 加回来、并把 `GOOS` 改回 `'{{.GOOS | default OS}}'`。
- 验证：`wails3 task --list` 只应出现 `windows:*` 与 `common:*` 命名空间；构建日志中会出现 `[windows:generate:syso]` 与 `[windows:build:native] ... -o "bin/SilverRoom.exe"`。
- `build/Taskfile.yml` 不包含 docker / ios 任务；保留 `common:build:server` / `common:run:server`：它们用 `go build -tags server` **纯 Go 编译、不依赖 Docker**，在本机可用（产出 Windows 可执行文件）。

#### ⚠️ 图标任务：`build/darwin/` 必须存在

`wails3 generate icons` **没有「只生成 Windows」的开关**——它总会写 mac 图标，区别只在写到哪里：

| 写法 | 实际落点 | 结果 |
| --- | --- | --- |
| `-macfilename darwin/icons.icns` | `build/darwin/icons.icns`（任务以 `dir: build` 运行） | ✅ |
| 不传 `-macfilename` | CLI 默认值 `build/darwin/icon.icns` → 会去找 `build/build/darwin/` | ❌ 必然失败 |

`build/Taskfile.yml` 的 `generate:icons` 是 `windows:build` 的**依赖**，它一失败，`wails3 build` 与 `wails3 dev` 全部起不来。报错形如：

```
ERROR  open build/darwin/icon.icns: The system cannot find the path specified.
```

当前处理：

```yaml
cmds:
  - mkdir -p darwin
  - wails3 generate icons -input appicon.png -macfilename darwin/icons.icns -windowsfilename windows/icon.ico
```

并且 `.gitignore` 用 `!/build/darwin/.gitkeep` 保留目录占位，保证**全新 clone** 后目录存在：

```gitignore
/build/darwin/*
!/build/darwin/.gitkeep
```

> 不要改成「只传 `-windowsfilename`」——那会落到 CLI 默认路径而失败。
> 产物 `icons.icns` 对 Windows 构建无用，已被忽略。

Go 模块：`SilverRoom`，`go.mod` 声明 `go 1.26.0`、Wails v3 **`v3.1.0`**。
SQLite 走 **Wails 内置 `github.com/wailsapp/wails/v3/pkg/services/sqlite`**（见 `main.go` 的 `sqlite.NewWithConfig`），
`modernc.org/sqlite` 只是它带进来的**传递依赖（indirect）**，不是本项目直接使用。
底层是纯 Go、无需 CGO。

## 扫描范围

`.gitignore` 已排除、**无需阅读**的目录 / 文件：

`node_modules/`、`bin/`、`dist/`、`.task/`、`vendor/`、`cache/`、`covers/`、`screenshots/`、`frontend/dist/`、`frontend/build/`、`frontend/node_modules/`、`frontend/bindings/`、`build/{android,ios,linux,docker}/`、`*.db`、`*.exe`、`.env`、`.vscode/`、`.idea/`、`logs/`、`scripts/`、`.dsh-meow/`、`internal/service/getMeta/oauth_credentials.local.go`

> `build/` 下只有 `Taskfile.yml`、`config.yml`、`windows/`、`appicon*` 与 `darwin/.gitkeep` 属于模板 / 配置；其余平台目录是 Wails 生成物。

## 代码约定

- **命名**：Go 方法首字母大写才会导出到前端绑定。
- **前端后缀**：store 文件用大写开头（`Sidebar.ts` `Theme.ts`）与 `todoStore.ts` 不一致，**新增 store 需手动 import 对应大小写**。
- **bindings 只读**：`frontend/bindings/` 由 Wails 生成，改 Go 签名后重新生成，勿手改。
- **返回 null**：Go 返回指针 / 切片的接口，前端绑定类型为 `T | null`，统一在 service 层兜底（如 `ensure()`），不给业务组件透传 null。
- **超时**：所有 `TodoService` 方法内建 3 秒 `context.WithTimeout`，并区分 `context.Canceled` / `DeadlineExceeded` 错误文案。
- **类型断言**：`rowToTodo` / `rowToStats` 依赖 SQLite 返回的 `int64` / `time.Time`，改列类型会 panic。

## 已知待办

| 位置 | 问题 |
| --- | --- |
| 收藏功能 | 后端 `LibraryService.GetFavorite` / `SetFavorite` 返回 `ErrNotImplemented`（暂未实现），前端仅占位按钮 |
| `frontend/src/components/settings/LanguageSelect.vue` | 仅占位，未接 i18n |
| `frontend/src/views/HomePage.vue` | 仍是引导页（只引导去 /todo） |
| `components/meta/` 部分积木 | `MetaRawJson` / `MetaSampleChips` / `MetaCoversPath` 当前无引用（保留待复用） |
| `global.css` 启动底色 | `html, body, #app` 用 `--color-bg-primary` 兜底深色 `#101418`（与窗口 `BackgroundColour` 一致），主题变量写入后跟随当前主题主背景，不是缺陷 |
