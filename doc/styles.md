# 样式系统

> 现状总览见 [`PROJECT_CONTEXT.md`](../PROJECT_CONTEXT.md)。
>
> 主题色只定义在 `frontend/src/styles/themePresets.ts`（一套主题四个颜色）；其余 `--color-*` 由
> `frontend/src/styles/theme.ts` 按对比度目标统一推导，并在启动 / 换肤时写到 `<html>` 的 inline style。
> naive-ui 控件外观由 `frontend/src/styles/naiveTheme.ts`（token → themeOverrides）与
> `frontend/src/styles/naive.ts`（ConfigProvider 配置 / toast 实例）接管，UnoCSS 只负责布局与色值映射。
> `btn-*` / `input-theme` / `chip-*` 等控件 shortcut 不存在；以 `frontend/uno.config.ts` 为准。

三层结构：**四色主题（`themePresets.ts` + `theme.ts`）** → **UnoCSS rules 映射变量** → **shortcuts 组合布局**。

## 0. 盒模型基准（`box-sizing: border-box`）⚠️

`global.css` 开头显式声明了全局 `border-box`。**这是必须的**——`presetUno` 不带 border-box reset。

缺了它的后果（实测于 9245 真实页面）：

| | 缺 border-box（content-box） | 加了 border-box |
| --- | --- | --- |
| `h-screen` 根元素实际高度 | 1018 + 30(padding) = **1048** | **1018** ✓ |
| 内容区高度 | 1072 | **1018** ✓ |
| 列表卡片底边 | 超出视口 **+36px** | 收回视口内 **−18px** |
| 最后一条 TODO 可达 | ❌ 滚不到 | **✅** |

根因：`content-box` 下 `height: 100vh` 只约束**内容盒**，padding 会额外撑高，
于是「定了高度又带 padding」的每一层都溢出，逐级累积。
**任何"最后一条/底部够不到"类问题，先查这一条。**

## 1. 四色主题 `src/styles/themePresets.ts` + `src/styles/theme.ts`

一套主题 = `{ light: 四色, dark: 四色 }`，四色依次是：

| 字段 | 角色 |
| --- | --- |
| `bgPrimary` | 主要背景色（页面底） |
| `bgSecondary` | 次一级背景色（卡片 / 浮层 / 输入框） |
| `bgTertiary` | 再次一级背景色（输入 / 悬停） |
| `brand` | 品牌色（最次一级；填充用 `--color-primary`，文字用 `--color-brand-text`） |

内置主题由 `THEME_PRESETS` 定义，当前为 `ember`（显示名「默认」）：浅色 `#f2f1f6 / #e6e5ee / #dad9e6 / #6b728e`，深色 `#101418 / #1b222a / #232c35 / #2dd4bf`；此外设置页可现调 `custom` 自定义四色。未知 id 走 `getThemePreset()` 的兜底回落。

`theme.ts` 的 `buildThemeVars()` 由四色推导所有变量（文字按对比度目标调亮/调暗、控件描边按 3:1、
品牌文字按 4.5:1；`bgCard / bgHover / bgBase / sidebar / 状态色 / 阴影 / 滚动条` 也在这里算）。
`applyThemeVars()` 写到 `<html>`；`stores/Theme.ts` 负责持久化主题配置（SQLite `app_settings` 的 `ui.theme` 为权威存储，localStorage 做启动缓存）并触发 naive 主题同步。

**新增主题只改 `themePresets.ts`**，不要再去 `global.css` 手写颜色；设置页「主题配色」会自动出现新选项。

### 卡片形状与间隔

- **圆角口径**：naive `Card.borderRadius: '16px'`；
  按钮 / 下拉（n-select）触发框 999px 胶囊；输入框（含表单内日期输入）8px；
  library 封面卡片与 work hero 封面 16px 圆角；work 页卡片 16px；stats 卡片在本页覆盖为 10px。
  批量操作条为 56px 宽胶囊 + 半透明毛玻璃。
- 动画时长：`--motion-fast 240ms` / `--motion-base 320ms` / `--motion-slow 400ms`；
  按下 130ms、回弹 320ms、水纹 800ms / 波纹 600ms；缓动使用 `--ease-enter` / `--ease-leave`。三档时长用于 hover / 点击 / 波纹，浮层 / 弹窗 / tab / 数字动画使用各自时长。
- 点击反馈口径：只允许颜色、缩放（scale 0.97）、波纹；不得改变布局宽度；数字用 `tabular-nums`；加载文字固定。
- 卡片贴边堆叠用 `global.css` 的 `.card-stack`：`gap: 0`，后一张卡片 `border-top-width: 0 !important`，
  相邻卡片之间只保留前一张的下边框；内部共享线用 **2px + `--color-border`**（比 1px 外框更重）。
  **不要用负 margin 叠边框**（DPR 1.25 下容易叠成粗线）。
- TODO 行之间保留 8px 间隔、游戏库 cover 网格保留原 gap。

## 2. UnoCSS 规则 `frontend/uno.config.ts`

`presetWind4` + `presetAttributify` + **`presetIcons`**。

### 图标（presetIcons）

`presetIcons` 已接入，数据源是已安装的 `@iconify/json`（含 lucide / mdi / tabler / ph 等集合）。

```vue
<span class="i-lucide-align-left text-sm" />
```

- 命名规则 **`i-<集合>-<图标名>`**。图标在**构建时内联成 `data:image/svg+xml` URI**，运行时零请求、离线可用。
- 项目统一使用 lucide 线性图标（`i-lucide-*`）；实际使用的类名以源码为准。
- 想减小体积可按集合单独安装（`npm i -D @iconify-json/lucide`），装后 presetIcons 会优先用单集合包。
- 查图标名：`node_modules/@iconify/json/collections.json` 看集合、`json/<集合>.json` 看图标名；或去 icones.js.org 搜。
- 写在 `.ts` 字符串里的图标类名 presetIcons 静态扫描不到，需加入 `uno.config.ts` 的 `safelist`（当前为 `i-lucide-package`）。
- **不要再手写重复的 `<svg>` 字面量**——能复用就复用。

### 规则表

| 前缀 | 类名 |
| --- | --- |
| 背景 | `bg-base` `bg-primary` `bg-secondary` `bg-secondary-soft` `bg-tertiary` `bg-hover` `bg-card` `bg-sidebar` |
| 文本 | `text-primary` `text-secondary` `text-tertiary` `text-muted` `text-inverse` `text-brand` |
| 品牌 | `bg-brand` `bg-brand-hover` `bg-brand-light` `border-brand` |
| 边框 | `border-theme`（含 1px solid）`border-theme-light` `border-theme-dark` `border-brand` |
| 单侧边框 | `border-b-theme-light` `border-r-sidebar` `border-l-brand`（显式设定其余边为 0） |
| 功能 | `text-` / `bg-` + `success` `warning` `danger` `info` |
| 优先级 | `text-priority-*` / `bg-priority-*` + `low` `medium` `high` |
| 阴影 | `shadow-theme` `shadow-theme-heavy` |
| 动效 | `will-change-width` |

`theme.colors` 把 `bg-*` / `text-*` / `border-*` / `brand-*` / 状态色映射到同一批 `--color-*` 变量，避免与 `rules` 两套色值分叉。

## 3. 常用 shortcuts（只剩布局 / 结构）

当前 shortcuts 只剩布局 / 结构 / 色值组合，控件外观只改 `styles/naiveTheme.ts`，不要新增 `btn-*` / `input-*` 一类控件 shortcut。当前 shortcuts 见 `uno.config.ts`：

| 快捷类 | 用途 |
| --- | --- |
| `flex-center` `flex-col-center` | 布局 |
| `icon-xs` `icon-sm` `icon-md` `icon-lg` `icon-xl` | 图标尺寸五档 |
| `card` | 还没有换成 n-card 的容器（1px 边框 + 10px 圆角，无投影） |
| `titlebar` | 标题栏 |
| `sidebar` `sidebar-nav-top` `sidebar-nav-bottom` | 侧边栏外壳（**导航项本身是 naive 的 n-menu**，外观在 `naiveTheme.ts` 的 `Menu` 段；品牌区样式在 `components/layout/SidebarBrand.vue`） |
| `filter-bar` `filter-group` `filter-label` | 筛选栏骨架（横向排列 + 横向滚动） |
| `todo-desc-block` | TODO 描述块 |
| `settings-page` `settings-title` `settings-container` `settings-item` `item-info` `item-label` `item-description` `item-control` | 设置页 |

完整定义见 `frontend/uno.config.ts` 的 `rules` 与 `shortcuts`。

### 3.1 全局共享类与统一控件

跨组件共用的样式放 `styles/global.css`（拆成子组件后 scoped 样式无法命中子组件内部元素）：

| 类 / 组件 | 说明 |
| --- | --- |
| `.n-base-selection` / `[data-dropdown-trigger]` / `.n-date-picker .n-input` | 全站下拉触发器统一手感：hover 不变底色/描边，按下 scale .97 + 指针扩散波纹 |
| `.source-select .n-base-selection-input__content` | 来源下拉选中态里 SourceIcon + 文本垂直居中（SourceSelect 组件用） |
| `.app-date-picker--capsule` | `AppDatePicker` 的 `capsule` 属性：999px 胶囊圆角（工具条日期区间） |
| `.multi-chip` / `.multi-chip--on` | 筛选 chip（FilterChipMultiGroup + LibraryFilterDrawer 共用） |
| `.work-card` | /works 卡片（WorksPage + WorkInfoPanel 共用，依赖 `--work-dyn-*` 动态配色；`@container workpage (max-width: 640px)` 缩内边距） |
| `.work-pick-option` / `.work-pick-option-title` | 图片落法选项（WorkEditorForm + WorkImageConfirmModal 共用） |

选择器封装在 `components/ui/`：`AppSelect.vue`、`AppDatePicker.vue`、`SourceSelect.vue`（见 `doc/frontend.md`）。

## 6. 响应式：容器查询，不用 @media

项目统一用容器查询（`@container`）而不是 `@media`：本机 DPR 1.25，`@media` 量的是视口；侧栏折叠（72↔250）改内容区宽度 178px，`@media` 看不见。
现有命名容器：`lib-body`（LibraryPage `.lib-body`）、`workpage`（WorksPage `.work-scroll`）、`stats-body`（StatsPage `.stats-body`）、`wpstats`（WorkPlayStats 根）、`workhero`（WorkHero 根）。
新增页面/组件时：祖先元素设置 `container-type: inline-size; container-name: xxx;`，子组件（含拆分后的组件）在各自 CSS 里直接用 `@container xxx (…)` 即可。

## 4. 用法示例

```vue
<div class="card flex items-center justify-between gap-3">
  <span class="text-sm font-medium text-primary">标题</span>
  <n-button size="small" type="primary">确定</n-button>
</div>
```

## 5. 注意事项

### 优先写进 shortcuts

**可重复使用的样式组合必须加到 `uno.config.ts` 的 `shortcuts` 中**，不要在各组件模板里重复那一长串类名。
单值映射（如 `border-r-sidebar` → `border-right: 2px solid var(--sidebar-border)`）写进 `rules`；边框规则必须自带 width + style + color。

### `will-change` / 方括号写法

`uno.config.ts` 提供 `will-change-width` 规则；在 `presetWind4` 下 `will-change-[width]` 等方括号任意值也能生成。方括号写法统一使用项目已有规则或确认构建产物里确实生成了对应 CSS。

排查方法：构建日志出现 `[unocss] unmatched utility` 时，用以下脚本确认某个类是否被识别：

```js
import { createGenerator } from 'unocss'
import config from './uno.config.ts'
const uno = await createGenerator(config)
console.log(await uno.parseToken('will-change-width'))  // undefined = 未识别
```

### 无效工具类会静默失效 ⚠️（最容易踩的坑）

**组件模板里写错的工具类不会报错、不会警告，只是那条 CSS 不生成，样式悄悄丢失。**
（只有 `uno.config.ts` 的 shortcuts 内部写了无效类才会打印 `unmatched utility`。）

已确认**不存在**的写法：

| 写的 | 结果 | 正确写法 |
| --- | --- | --- |
| `bg-secondary/50` | ❌ 不生成（自定义 rule 是精确匹配） | `bg-secondary-soft` |
| `text-primary/70` / `border-theme/50` | ❌ 不生成（自定义 rule 是精确匹配） | 新增 rule + 对应 CSS 变量 |

**排查方法**：怀疑某个类没生效时，直接查产物 CSS 里有没有它。

```powershell
# 在 frontend/ 下执行，把 <类名> 换成要查的类（注意转义 [ . % 等字符）
Select-String -Path .\dist\assets\*.css -Pattern 'top-1\\/2' -SimpleMatch
```

或写个脚本用 `parseToken` 批量确认（见上一节）。

**结论**：**布局不要依赖"绝对定位 + 手调 padding 预留空间"**。一旦定位类失效或内边距与实际宽度不一致，
元素就会重叠且没有任何报错。优先用 **flex 排布**（兄弟元素各占各的空间，结构上不可能重叠）。

### 滚动条：全局隐藏 + 局部恢复

`global.css` 用 `::-webkit-scrollbar { display: none !important }` **全局隐藏了滚动条**。
需要滚动条的容器加类名 `scrollbar-theme`（定义在 `global.css` 的滚动条段，非 UnoCSS）即可恢复：

```vue
<div class="card p-2 flex-1 min-h-[120px] overflow-y-auto scrollbar-theme"> ... </div>
```

| 要点 | 说明 |
| --- | --- |
| 必须配 `overflow-y-auto` | `scrollbar-theme` 只负责滚动条外观，不产生溢出滚动 |
| 为什么是 `!important` | 全局规则带 `!important`；**带 `!important` 的声明永远胜过不带的**，与选择器权重无关 |
| 为什么靠权重而非顺序 | 覆盖规则 `.scrollbar-theme::-webkit-scrollbar`（0,1,0）> 全局 `::-webkit-scrollbar`（0,0,0），两者同为 `!important` 时按权重取胜，**不依赖 import 顺序** |
| 为什么不写在 `uno.config.ts` | UnoCSS utility 规则只能输出**单层声明**，无法生成 `::-webkit-scrollbar` 伪元素选择器——嵌套对象会被字符串化成 `[object Object]`（实测 4 种写法全失败：嵌套 `&`、`$selector`、`:::`；`meta.parent` 只用于输出分组排序，不包裹选择器） |
| 颜色 | 用 `--color-scrollbar` / `--color-scrollbar-hover`，自动跟随明暗主题 |
| Firefox | 由 `scrollbar-width: thin` + `scrollbar-color` 覆盖 |

> 若将来不再全局隐藏滚动条，`scrollbar-theme` 可退化为「只设颜色」的普通样式，其中的 `!important` 也可一并去掉。

### 自定义 rule 不支持 `/opacity` 后缀 ⚠️

`uno.config.ts` 的 `rules` 是**精确字符串匹配**，不是颜色规则，因此 `bg-secondary/50`
这类透明度后缀会被判为 `unmatched utility` 并**静默丢弃**（只出一条构建警告）。
需要半透明时用已定义的 `bg-secondary-soft`（对应 `--color-bg-secondary-soft`）。

> 同理也不支持 `text-primary/70`、`border-theme/50` 等写法——要半透明颜色就新增一个 rule + 对应 CSS 变量。

### 其他

- `bg-primary` 是**背景**、`text-primary` 是**文字色**，二者都映射 `--color-*` 变量，但语义不同（`--color-bg-primary` vs `--color-text-primary`）。
- 组件内 `<style scoped>` 中的硬编码颜色不随主题变量走，改主题时需一并检查。
- 覆盖样式用 `!` 前缀，如 `!bg-card`、`!h-[calc(100vh-30px)]`。
- `border-r-2` 只设**宽度**、不设颜色；颜色需另加 `border-theme` 等，两者缺一都会看不见边框。
