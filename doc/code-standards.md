# SilverRoom 代码规范

> 唯一规范入口。新增代码、改代码、清理注释都以本文件为准；与旧注释、旧文档冲突时，以本文件为准。
> 适用范围：`main.go`、`internal/`、`frontend/src/`、`doc/`。

## 0. 总则

1. 代码、注释、文档一律中文；标识符、类型名、库名、命令保留英文。
2. 注释只回答三件事：这个文件 / 函数 / 结构**做什么**、有什么**约束**、相关代码**在哪**。不回答「谁要求的、什么时候改的、以前怎样」。
3. 代码能自解释就不写注释；注释只补代码里看不出来的信息。
4. 一个注释只讲一件事；一行能说清就不写第二行。
5. 纯注释 / 文档改动不夹带逻辑改动；逻辑改动单独说明、单独提交。
6. 需求来源、用户原话、日期、需求编号、决策过程写入 `PROJECT_CONTEXT.md` 或记忆库，不写进源码注释。
7. 本文件未覆盖的细节，沿用所在模块现有风格；确需例外时在代码旁注明原因。

## 1. 注释规范

### 1.1 必须写

| 位置 | 写什么 | 形式 |
| --- | --- | --- |
| 文件顶部 | 1–3 行：本文件负责什么、入口 / 关联文件 | Go：`package` 上方注释块，与 `package` 之间空一行；`.ts`：第 1 行起 `//`；`.vue`：文件顶部 `<!-- -->` |
| 导出符号 | 一句话「做什么」；参数、返回值、边界有约束时补一句 | Go：`// Name 做什么。`；TS：`/** 做什么 */` |
| 非导出内部函数 | 只在算法、分支、时序不直观时写 1–2 行 | `//` 行内或函数上方 |
| 约束 / 坑 | 用陈述句写不变量、顺序、并发、幂等、边界 | 紧跟受约束的代码，以「注意：」或「边界：」开头 |
| 跨文件引用 | 相关实现 / 契约位置写仓库相对路径，**不写行号** | 如 `internal/service/library_service.go` |
| 魔数 / 常量 | 单位与含义 | 常量上方 |

约束注释示例：

```go
// 注意：只补空值，已有值不覆盖。
// 注意：重复调用幂等，不会重复写库。
// 注意：必须在 Open 之后调用。
```

### 1.2 不保留

- 日期与时间：`2026-12-19`、`2026-11-28 改版` 等。
- 需求来源：「用户要求」「用户原话」「用户口径」「用户第 N 条」「按用户提醒」「#68」等。
- 变更叙事：「原来…现在…」「改为」「改成」「修复」「新增」「删除」「重构」「从 X 迁到 Y」「本次改版」等。
- 旧实现对比、实测过程、调试数据、备选方案讨论。
- 复述代码的注释：`// 设置标题`、`// 循环列表` 等。
- `TODO` / `FIXME` 注释：未完成的功能按 §3 用「空实现 + 声明处备注」表达；待办写入 `PROJECT_CONTEXT.md` 或项目 todo。
- 装饰性表情符号（⚠️、✅ 等）：重要约束统一用「注意：」开头的陈述句。

### 1.3 改写示例

| 不保留 | 改为 |
| --- | --- |
| `// 2026-12-03 用户口径：爬取评分先写入一次，不一致才改` | `// 注意：网上评分只在库中为空或与抓取结果不一致时写入。` |
| `// 用户原话「如果因为网络原因没有获取则下次进入重新抓取」` | `// 抓取失败不落盘，下次进入会自动重试。` |
| `// 2026-12-17 用户第 4 条：全站按钮波纹` | `// 全站点击波纹由这里统一挂载。` |

### 1.4 格式

- 行注释 `//` 后一个空格；与代码同缩进。
- 多行说明用连续 `//`：首行概述，后续要点用 `//   - `，最多 3 条；再多写进 `doc/`。
- Go 导出符号注释以符号名开头，与声明之间不空行；文件顶部注释与 `package` 之间空一行（避免被当成包文档）。
- TS 导出符号用 `/** ... */`；内部注释用 `//`。
- 注释中引用代码符号直接写名称，不加引号。
- 不写「为什么建这个文件」的长篇决策史；决策放 `doc/` 或 `PROJECT_CONTEXT.md`。

## 2. 代码结构与逻辑规范

### 2.1 分层与依赖方向

**前端（`frontend/src/`）**

| 目录 | 职责 | 依赖规则 |
| --- | --- | --- |
| `views/` | 页面排布与路由级衔接 | 可用 components、stores、composables、services；不写复杂业务算法，核心逻辑下沉到 store / composable |
| `components/` | 按域展示与交互（layout / ui / meta / works / library / stats / todo / settings） | 可用 ui、stores、composables、services、utils；不直接 import bindings 的服务方法（类型导入除外） |
| `composables/` | 可复用的响应式交互逻辑 | 可用 stores、services、utils |
| `stores/` | Pinia 唯一状态层 | 可用 services、utils；不依赖 views / components |
| `services/` | 唯一 Wails 入口：绑定调用、类型与封装 | 可用 bindings、utils、services 内部；不依赖 stores |
| `utils/` | 无状态工具 / 纯函数 | 可用 services（仅封装调用）与类型；不依赖 stores / components / views |
| `styles/` | 主题 token、naive 覆盖、全局样式 | 不依赖业务代码 |

现状例外：`components/layout/TitleBar.vue` 直接调用 bindings 的窗口控制函数，结构阶段迁入 `services/windowService.ts`。

**后端（`main.go`、`internal/`）**

| 目录 | 职责 | 依赖规则 |
| --- | --- | --- |
| `main.go` | 服务注册、依赖装配、窗口创建 | 不写业务逻辑 |
| `internal/model/` | 纯数据结构与 DTO | 不依赖项目内其他包 |
| `internal/database/` | SQL、表结构、迁移、行映射 | 可用 model；不写业务决策 |
| `internal/service/` | 业务规则与编排 | 可用 database、model、getMeta 等；不直接依赖窗口 / 前端 |
| `internal/service/getMeta/` | 数据源适配器（`SourceAdapter` 注册表） | 不直接写库；失败只降级 |
| `internal/service/{scan,game,save,stats,screenshot}/` | 各子域业务 | 只依赖 database / model / 自身子包；跨域经接口注入 |

- Wails 暴露给前端的方法只放在 service 层；新增 / 修改导出方法后重新生成 bindings（`wails3 generate bindings -f '-tags production' -clean=true -ts -i`），前端只经 `frontend/src/services/` 调用。
- 数据源统一走 `SourceAdapter` 注册表，新增来源注册适配器，不散落 if / else。
- 附加数据与外部源失败只降级，不阻断主流程。

### 2.2 函数规模

- 单文件长度不作规范限制；文件是否拆分只看职责是否单一（见 §2.1）。
- 函数 / 方法 > 80 行需评估拆分；按职责拆函数或抽 composable / helper，不为凑行数拆。

### 2.3 命名

**Go**

- 文件 `snake_case.go`；包名小写、简短、不加下划线。
- 导出 PascalCase，非导出 camelCase；缩写保持原样（ID、URL、SQL）。
- 接口：单方法用能力名（`Xxxer`），多方法用领域名（`XxxApi`）；错误值 `ErrXxx`；构造函数 `NewXxx`。
- 导出方法注释以方法名开头。

**前端**

- 组件文件 PascalCase（`WorkHero.vue`）；composable `useXxx.ts`；service `xxxService.ts`；util camelCase；类型 / 接口 PascalCase；常量 UPPER_SNAKE_CASE；函数 camelCase；事件处理 `handleXxx`。
- 新增 store 统一 `xxxStore.ts`（存量 `App.ts` 等不重命名，结构阶段处理）。
- 组件事件用过去式或 `update:xxx`（v-model）。

**跨端**

- 数据库列 snake_case；Go 结构体 JSON 标签与前端字段保持 camelCase 一致；同一字段不另造别名。

### 2.4 错误处理与日志

**Go**

- 返回给用户的错误文案用中文；附加上下文用 `fmt.Errorf("…: %w", err)` 包装。
- 错误判断用 sentinel error + `errors.Is` / `errors.As`；禁止 `strings.Contains(err.Error(), "中文")` 这种靠文案判断。
- 不静默吞错：要么向上返回，要么记录日志并注明可忽略原因；附加数据源失败可降级。
- 日志只写技术信息；用户可见提示由返回值交给前端统一 toast，不在后端弹窗。
- 外部请求必须带超时（context / timeout）；后台任务不阻塞主流程返回。

**前端**

- service 层只透传 / 转换错误，不吞；store 层统一 catch 并通过 `utils/toast.ts` 提示；组件不重复弹同一错误。
- 用户可见提示统一走 `utils/toast.ts`，不直接 import naive 的 `message`（`styles/naive.ts` 除外）。
- 不留 `console.log` 等调试输出。
- 未实现接口按 §3 返回明确错误，不静默返回空值。

### 2.5 组件拆分与接口

- 按域放 `components/<domain>/`；通用控件放 `components/ui/`，元数据通用积木放 `components/meta/`。
- 按区块（hero / 信息栏 / 表单…）或逻辑（抽 composable）拆，不以行数作为拆分依据。
- props：`defineProps<{...}>()`；默认值用 `withDefaults` 或 Vue 3.5 解构默认值（与现有写法一致）；emits：`defineEmits<{...}>()`。
- 不直接改 props；子组件通过 emit 通知父组件；`v-model` 用 `modelValue` / `update:modelValue`。
- 具名插槽用途写在使用处注释或组件顶部说明里。
- 不直接操作其他组件的内部 DOM；跨组件状态放 store。
- 组件库统一 naive-ui，不引入其他 UI 库。

### 2.6 样式归属

- 四色主题：`styles/themePresets.ts`（唯一颜色来源）；派生 `--color-*`：`styles/theme.ts`。
- naive-ui 组件外观：`styles/naiveTheme.ts` 唯一来源。
- 全局规则、动画、naive 覆盖：`styles/global.css`。
- 布局工具类、颜色映射、shortcuts：`uno.config.ts`。
- 组件内只写局部布局与局部样式；不硬编码颜色（用 token / 语义变量）；不写全局选择器。
- 响应式布局一律用 `@container` 做尺寸断点，不用 `@media` 做宽度适配；`prefers-reduced-motion` 等无障碍媒体特性仍用 `@media`。
- 外观 / 主题调整只改样式层，不动 library / work 的脚本逻辑与数据流。

## 3. 声明与实现分离（对外接口）

原则：需要对外暴露的函数 / 方法，先在一个声明（契约）文件里定义签名与说明，再在相关文件实现；调用方只依赖声明文件。暂不实现的，在实现文件写空函数体（可编译、可调用），并在声明文件对应签名处备注「暂未实现」；不写 TODO。

**Go**

- 每个 Wails 服务模块一个同包 `<module>_api.go`（如 `internal/service/library_api.go`、`internal/service/scan/scan_api.go`）：接口定义（对外方法签名）与编译期断言，不放业务实现；导出类型 / 常量可留在实现文件，不强制搬迁。
- 实现在同包其他文件；结构体实现接口，并在契约文件用 `var _ XxxApi = (*XxxService)(nil)` 做编译期断言。
- 未实现方法：空函数体并返回 `ErrNotImplemented`（`var ErrNotImplemented = errors.New("暂未实现")`，目前定义在 `internal/service/errors.go`；子包需要时在包内定义同名 error，避免跨包依赖）；接口文件对应方法处注释「暂未实现」。

**TypeScript**

- 模块声明文件：`frontend/src/services/<domain>Service.ts`，放导出类型与 `interface <Domain>Api`（每个函数带 `/** 一句话用途 */`）；不写实现主体。
- 实现文件：`frontend/src/services/<domain>Service.impl.ts`，放 `export const <domain>Api: <Domain>Api = { ... }`、常量与纯函数；声明文件 `export { <domain>Api } from './<domain>Service.impl'` 再导出全部运行时值，保证原有导出名与导入路径不变。
- 调用方只从声明文件 import；声明文件与实现文件不互相 import 值（实现文件只 `import type` 声明文件），避免运行时循环依赖。
- 未实现函数：抛 `new Error('暂未实现')`（async 函数即 rejected Promise）；声明文件签名处备注「暂未实现」。

**适用范围**：Go 的 Wails 服务层；前端的 `services/`（含 `windowService`）。`stores/` 的 state 与 action 即对外契约，评估后不拆声明文件；组件、composable、utils 是单文件内部实现，不强制拆声明文件。

**存量迁移（已完成）**：12 个 Wails 服务均建立 `*_api.go`；前端 9 个 service 拆成声明 + `.impl.ts`，并新增 `windowService` 承接 `TitleBar.vue` 的窗口调用；收藏占位（`LibraryService.GetFavorite` / `SetFavorite`）返回 `ErrNotImplemented`。

## 4. 本次规范化执行计划

### Phase 1（本次执行）

1. 建立本文件，并在 `doc/README.md`、`doc/conventions.md`、`PROJECT_CONTEXT.md` 加入索引。
2. 注释清理：删除 §1.2 列出的内容，按 §1 保留 / 改写；只动注释，不动逻辑与结构。
3. 收藏占位按 §3 改：`GetFavorite` / `SetFavorite` 返回「暂未实现」错误；前端占位按钮文案保持现状。
4. 顺序：Go（`internal/` + `main.go`）→ 前端 `frontend/src/` → 文档；每批后验证：
   - `go build ./...`
   - `go test ./internal/...`
   - `cd frontend && ./node_modules/.bin/vue-tsc --noEmit`
   - `cd frontend && ./node_modules/.bin/vite build --mode production`
5. 不自动提交，改动留在工作区由你检查后提交；每批汇报改动文件、清理的注释量、验证结果。

### Phase 2（结构阶段，已完成）

1. 声明 / 实现分离迁移：Go 12 个 Wails 服务建立同包 `*_api.go` 接口文件；前端 `services/` 全部拆为 `<domain>Service.ts` 声明 + `<domain>Service.impl.ts` 实现；`stores/` 评估后不拆；新增 `windowService` 承接 `TitleBar.vue` 的窗口调用。
2. 按 §2.1 分层职责检查结构：`TitleBar.vue` 不再直接调用 bindings；`SettingPage.vue` 的宽度断点改为 `@container settings-section`（容器由 `SettingsSection.vue` 的 `.settings-section-body` 提供）。
3. 清理 `doc/` 中过时行号与历史段落：`doc/README.md`、`doc/backend.md`、`doc/frontend.md`、`doc/styles.md`、`doc/conventions.md` 已更新；`doc/i18n-migration.md`、`doc/steam-api.md` 是带日期的调研 / 实测快照，保留原样。
