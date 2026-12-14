<!-- frontend/src/components/library/LibraryContextMenu.vue
     游戏库封面的**右键菜单**（2026-12-10 用户要求：
       「cover 添加定位 naive ui 下拉菜单 选项包括开始游戏 游戏状态调整」，
     问清后定为「鼠标右键在 cover 区域时出现下拉菜单」，且「右键弹菜单；
     左键保持现状（进作品详情）」）。

     为什么做成一个独立组件、而且自己管业务：
       右键菜单的定位要 x/y 坐标、要能被外部关掉、还要能触发三个互不相干的动作
       （启动游戏 / 改游玩状态 / 删除）。如果都塞进 LibraryPage，那个文件已经
       围绕"网格 + 批量 + 添加弹窗"很满了；而这些动作本身与"库里有哪几张卡"无关，
       拆出来以后页面只负责"在哪弹、弹谁"。

     三个动作的口径（都是复用现有能力，不新开后端）：
       · 开始游戏 —— 走 gameApi.launch。用户 2026-12-10 选定「直接复用 gameService
         的现有逻辑：第一次启动缺路径则弹选文件框；已设置但 exe 被移走则报错提示」，
         所以这里把 metaStore.launchGame 里那段「missing → 选 exe → 再启动」照抄一遍
         （不能直接调 metaStore：它的 launchGame 绑定在「当前作品」上，
         改它会污染 /works 页正在看的那部作品）。
       · 游玩状态 —— 五个状态做成**子菜单**（用户选了「五选一子菜单」），
         写 library_works.play_status，与 hero 那颗胶囊同一套取值。
       · 从库中删除 —— 危险操作，所以先在组件内用 n-modal 确认一次
         （项目没有挂全局 DialogProvider，用 n-modal 与「添加游戏」弹窗同一套做法）。

     ⚠️ 菜单只在**非批量模式**下可用（批量模式下右键由页面拦掉，见 LibraryPage）：
        批量模式点卡片是"选中"，这时再弹一个能删除/启动的菜单会让人分不清左键右键各干什么。
-->
<template>
  <!-- trigger="manual" + x/y：右键菜单不由点击触发，位置完全由指针决定。
       没有触发元素时 naive 靠这两个坐标定位浮层（这也是它比自绘浮层省事的地方：
       点外部关闭、ESC 关闭、键盘上下移动都自带）。

       ⚠️ 但「点外部关闭」在 manual 触发下**不会自动发生**（2026-12-13 用户报
       「click cover 下拉框点击其他位置取消」）：naive 的 Popover.handleClickOutside 里
       只有在 `trigger === 'click'` 时才把 show 置 false，manual 触发时它只回调
       onClickoutside 事件、自己不关。所以必须在这里手动接一下 —— 收到外部点击就
       emit 关闭。这是本次唯一需要补的交互，别的（ESC / 键盘上下）由 naive 自己处理。
       （实测过：不接这一下，点页面空白处菜单一直挂着不消失。） -->
  <n-dropdown
    :show="show"
    :x="x"
    :y="y"
    trigger="manual"
    placement="bottom-start"
    :options="options"
    :render-label="renderLabel"
    @select="onSelect"
    @clickoutside="emit('update:show', false)"
    @update:show="(value: boolean) => emit('update:show', value)"
  />

  <!-- 删除确认：轻量 n-modal（与「添加游戏」弹窗同一套 preset="card"）。
       写清楚会删掉什么（封面文件也一起删）—— 这是用户唯一可能后悔的地方。 -->
  <n-modal
    v-model:show="confirmRemoveOpen"
    preset="dialog"
    type="warning"
    title="从游戏库删除"
    :positive-text="removing ? '删除中…' : '删除'"
    negative-text="取消"
    :positive-button-props="{ type: 'error', disabled: removing, loading: removing }"
    :negative-button-props="{ disabled: removing }"
    @positive-click="doRemove"
  >
    <p class="m-0 text-sm leading-relaxed">
      要删除「{{ work?.name || work?.workId }}」吗？<br />
      这条记录和它已下载的封面文件都会一并删掉（游玩时长记录保留，以后重新入库还在）。
    </p>
  </n-modal>
</template>

<script setup lang="ts">
import { computed, h, onUnmounted, ref, watch } from 'vue'
import type { VNodeChild } from 'vue'
import { NButton, NDropdown, NModal } from 'naive-ui'
import type { DropdownOption } from 'naive-ui'
import type { RenderLabel } from 'naive-ui/es/dropdown/src/interface'
import {
  LIBRARY_PLAY_STATUSES,
  LIBRARY_PLAY_STATUS_DEFAULT,
  normalizePlayStatus,
  playStatusLabel,
} from '../../services/libraryService'
import type { LibraryPlayStatus, LibrarySource, LibraryWork } from '../../services/libraryService'
import { libraryApi } from '../../services/libraryService'
import { gameApi } from '../../services/gameService'
import { useLibraryStore } from '../../stores/libraryStore'
import { toMessage } from '../../utils/metaFormat'
import { toastError, toastSuccess } from '../../utils/toast'

const props = withDefaults(
  defineProps<{
    /** 菜单当前指向的那张卡（null = 没有指向，菜单不该显示） */
    work?: LibraryWork | null
    show?: boolean
    x?: number
    y?: number
  }>(),
  { work: null, show: false, x: 0, y: 0 },
)

const emit = defineEmits<{
  'update:show': [value: boolean]
  /** 列表需要重读（删掉了 / 状态变了） */
  changed: []
}>()

const library = useLibraryStore()

/** 正在启动（防连点：菜单虽然会关，但 Actions 是异步的） */
const launching = ref(false)
/** 正在写游玩状态 */
const savingStatus = ref(false)
const removing = ref(false)
const confirmRemoveOpen = ref(false)

/**
 * 当前这张游戏是否正在运行（2026-12-13：菜单里的「开始游戏」改成真按钮后需要它）。
 *
 * 为什么要查：/works 那颗主按钮有三态 —— 启动中 / **运行中** / 开始游戏，运行中时禁用。
 * 右键菜单如果只做「开始游戏」两态，正在跑的游戏仍然会显示可点、点下去再报错，
 * 与详情页的体验就不一致了。所以每次菜单弹出时问一次 gameApi.status，
 * 判据与 MetaDownloadButton / LibraryHeroCarousel 完全同一套（status.running）。
 *
 * 失败静默：查不到运行状态不该让按钮变灰（那就成了"因为查不到所以不能玩"），
 * 保持 false 即可 —— 与 hero 那边同一口径。
 */
const running = ref(false)

/** 每次菜单指向新的作品 / 重新弹出时，查一次它的运行状态 */
watch(
  () => [props.show, props.work?.source, props.work?.workId] as const,
  async ([show, source, workId]) => {
    if (!show || !workId) {
      running.value = false
      return
    }
    try {
      const status = await gameApi.status(workId, source as LibrarySource)
      // 期间换作品 / 关菜单了：丢弃这次结果（否则会把上一张的"运行中"贴到别处）
      if (props.show && props.work?.workId === workId) running.value = Boolean(status.running)
    } catch {
      if (props.show && props.work?.workId === workId) running.value = false
    }
  },
  { immediate: true },
)

/** 当前指向的作品（模板里到处用，单独取出来省得写 props.work?.） */
const work = computed(() => props.work)

/** 一句话描述这张卡现在能做什么（菜单里"开始游戏"的禁用提示用） */
const launchBlockedHint = computed(() => {
  if (!work.value) return ''
  if (launching.value) return '正在启动…'
  return ''
})

/**
 * 菜单项。
 *
 * 游玩状态做成子菜单（用户 2026-12-10 选定「五选一子菜单」）而不是平铺五颗：
 * 右键菜单本身已经有「开始游戏 / 删除」两项，再把五个状态平铺会把菜单拉成
 * 七行高的长条，在卡片右下角弹出时会顶到屏幕外。
 *
 * 选中那颗打勾（suffix 由 naive 的 option 自带 `props` 不太好写，这里用 label 前缀 ✓）：
 * 用文本前缀而不是图标，是因为它同时能被无障碍朗读出来。
 */
const options = computed<DropdownOption[]>(() => {
  const current = work.value ? normalizePlayStatus(work.value.playStatus) : LIBRARY_PLAY_STATUS_DEFAULT
  return [
    {
      key: 'launch',
      label: launching.value ? '启动中…' : '开始游戏',
      disabled: launching.value || !work.value,
      /**
       * 「开始游戏」这一项**复用 /works 动作栏那颗主按钮的长相**
       * （2026-12-13 用户「开始游戏选项样式 可以复用work的开始游戏btn(但不包含右边的
       * 下拉启动更改选项)」）。
       *
       * 具体复用的是什么：MetaDownloadButton 里那颗 `type="primary"` 的 n-button ——
       * 同样的品牌实心底、`--color-text-on-brand` 文字、35.2px 高、6px 圆角、
       * 左边 play / activity 图标，以及完全一样的文案三态
       * （启动中 / 运行中 / 开始游戏）与禁用判据（运行中与 exe 失效都不让点）。
       * **不含**右半那颗启动方式下拉段（那是 segmented 的第二段，菜单里没有它的位置）。
       *
       * 为什么不做成"从 MetaDownloadButton 里拆一个子组件来复用"：那个组件的模板是
       * 「按钮 + 下拉段 + 更换位置 + 入库」一整套动作栏逻辑，拆出来的公共部分只有
       * 一个 n-button 的 8 个 prop —— 为它单独造一个组件、再让两边都依赖它，
       * 换来的耦合比抄这十来行更大。所以这里在 renderOption 里直接渲染同一颗
       * n-button（见 renderOption），复用变量与 theme token，视觉完全一致。
       */
    },
    {
      key: 'status',
      label: `游玩状态：${playStatusLabel(current)}`,
      disabled: savingStatus.value || !work.value,
      children: LIBRARY_PLAY_STATUSES.map((item) => ({
        key: `status:${item.value}`,
        label: item.value === current ? `✓ ${item.label}` : item.label,
      })),
    },
    { type: 'divider', key: 'divider' },
    {
      key: 'remove',
      label: '从库中删除',
      disabled: removing.value || !work.value,
    },
  ]
})

/**
 * 自定义渲染：只把「开始游戏」那一项的**内容**换成真按钮，其余交给 naive 默认渲染。
 *
 * ⚠️ 为什么是 render-label 而不是 render-option（2026-12-14 修 bug，用户报
 * 「cover右键下拉菜单 启动游戏按钮检查 bug 无法启动」）：
 *   naive 的 DropdownOption 里，整条选项的 `<div data-dropdown-option>` 与它身上的
 *   `onClick / onMouseenter` 是**组件自己在 render 里拼好**的，`render-option` 拿到的
 *   就是那个 node，返回值会**整体替换**掉它（DropdownOption.mjs 末尾：
 *   `if (renderOption) return renderOption({ node, option })`）。之前返回一个只包着
 *   n-button 的 div，等于把承载点击逻辑的那个 div 扔了 —— 按钮长得对、也确实被点了，
 *   但 onClick 没人接，表现为「点了没反应、菜单不关、也不启动」。
 *   render-label 只替换 label 那一格的内容，外层 `<div data-dropdown-option>`、
 *   `.n-dropdown-option-body` 以及它的 onClick 全部原样保留 —— 点按钮 → 冒泡到
 *   option body → naive 走 doSelect(key) → onSelect('launch')。
 *
 * 于是两个样式需要配套（见文件末尾非 scoped 那段）：
 *   · label 容器是 `white-space: nowrap; flex: 1` 且行高被 optionHeight(32px) 卡着，
 *     35.2px 的按钮直接塞进去会被压/溢出 —— 包一层 .lib-ctx-launch-row 撑开高度，
 *     并把行高、nowrap 在容器里重置掉。
 *   · naive 默认还在 label 左边渲染 prefix 占位（--n-option-prefix-width，默认 32px），
 *     按钮左边会凹进去一块。给这一项把 prefix 宽度归零，按钮才真正撑满菜单宽度。
 * 键盘上下仍能选中这一项、回车仍能触发 —— tree 与 doSelect 都没被动过。
 */
const renderLabel: RenderLabel = (option) => {
  // 非 launch 项原样交回 naive 的 label（字符串 / VNode 都行）
  if (option.key !== 'launch') return option.label as VNodeChild
  const isLaunching = launching.value
  const isRunning = Boolean(running.value)
  // 与 MetaDownloadButton 完全同一套三态（运行中要显示「运行中」并禁用）
  const text = isLaunching ? '启动中' : isRunning ? '运行中' : '开始游戏'
  return h('div', { class: 'lib-ctx-launch-row' }, [
    h(
      NButton,
      {
        type: 'primary',
        block: true,
        // 与 /works 那颗**同档尺寸**：不写 size（naive 默认 medium = 35.2px 高、6px 圆角、
        // 14px 字号）。先前写成 size="small" 会变成 28px/4px，与详情页那颗明显不是同一个观感
        // ——用户要的是"复用 work 的开始游戏 btn"，尺寸也是长相的一部分。
        disabled: isLaunching || isRunning || !work.value,
        loading: isLaunching,
        // 与 /works 那颗同一份 title 口径：告诉用户点下去会用哪个程序 / 为什么点不了
        title: isRunning ? '游戏正在运行' : '开始游戏',
      },
      {
        icon: () =>
          h('span', { class: isRunning ? 'i-lucide-activity icon-sm' : 'i-lucide-play icon-sm' }),
        default: () => text,
      },
    ),
  ])
}

/**
 * 每次菜单**重新弹出**时把删除确认框关掉（上一张卡的确认框不该带到这一张）。
 *
 * ⚠️ 判据必须是「打开了才清」，不能是「关闭时清」——踩过的坑（2026-12-13 用户报
 * 「从库中删除 功能没实现」）：onSelect() 里为了关菜单先 emit('update:show', false)，
 * 紧接着才把 confirmRemoveOpen 置 true；如果这里在 open=false 时清确认框，
 * 确认框会被这条 watcher 在**同一帧内**立刻关回去，表现为"点了没反应"。
 * 所以清理动作挂在"下一次打开"上：菜单再次弹出时保证是干净的，
 * 而菜单关闭这一刻绝不碰确认框 —— 那时它可能正是用户刚刚点开的那一个。
 */
watch(
  () => props.show,
  (open) => {
    if (open) confirmRemoveOpen.value = false
    setPageScrollLocked(open)
  },
)

/**
 * 菜单开着的时候锁住页面滚动（2026-12-13 用户「在没取消的时候禁止滚动条滚动」）。
 *
 * 为什么必须锁：n-dropdown 的 x/y 是**视口坐标**（见 LibraryPage 里 handleCardContextMenu
 * 的注释），菜单一旦弹出就钉在那个位置不动；这时如果底下的 /library 滚起来，
 * 卡片跑掉了、菜单还悬在原地 —— 用户会对着一条已经不对应任何卡片的菜单点"删除"。
 * 锁滚动后才谈得上"菜单指向谁"是稳定的。
 *
 * ⚠️ 关键点：本项目**不是 html/body 在滚**，各页自己开滚动
 * （/library 是页面根 div 的 overflow-y-auto，/works 是 .work-scroll）。所以给
 * documentElement 设 overflow:hidden 一点用都没有（踩过：以为锁上了，实际照滚）。
 * 正确做法是**把当前所有真正能滚的元素逐个锁住**：
 *   1. 遍历文档里计算样式 overflowY 为 auto/scroll 且内容确实溢出的元素；
 *   2. 记下它们原来的 overflow-y，改成 hidden；
 *   3. 关闭时原样还回去（不是统一清成空串，因为各元素本来就可能不同）。
 *
 * 隐藏滚动条会让内容宽度多出 8px（/library 是 max-w-5xl 居中，跳变肉眼可见），
 * 所以同时给 html 加 `scrollbar-gutter: stable`（见 global.css 的 .scroll-locked），
 * 让浏览器**始终预留**那条缝，菜单弹一次不会横向抖一下。
 */
const lockedScrollEls: Array<{ el: HTMLElement; prevOverflow: string; prevPadRight: string }> = []

function setPageScrollLocked(locked: boolean) {
  if (typeof document === 'undefined') return
  document.documentElement.classList.toggle('scroll-locked', locked)
  if (locked) {
    if (lockedScrollEls.length) return // 已经锁过（重复打开不叠加）
    // ⚠️ NodeList 不能直接 for...of（tsconfig 的 lib 只到 ESNext+DOM，没有
    // dom.iterable，vue-tsc 会报 TS2488）。用 Array.from 转成真数组再遍历。
    const all = Array.from(document.querySelectorAll<HTMLElement>('*'))
    for (const el of all) {
      // 只认"真的在滚"的元素：overflowY 是 auto/scroll，且内容比可视区高
      const style = window.getComputedStyle(el)
      if (style.overflowY !== 'auto' && style.overflowY !== 'scroll') continue
      if (el.scrollHeight <= el.clientHeight) continue

      /**
       * 关键：把滚动条占的那 8px 补回来。
       *
       * overflow-y 改 hidden 之后滚动条消失，**内容宽度会多出 8px** ——
       * /library 的封面网格是 auto-fill 的，宽 8px 就可能多挤进一列、或者让每张卡
       * 变宽一点点，于是"右键弹一次菜单，封面排布就变了"（2026-12-13 用户报的现象）。
       * 这里在改成 hidden 的同时给同宽的右内边距，内容盒宽度一个像素都不变。
       *
       * 量法用 offsetWidth - clientWidth（= 竖直滚动条实际占宽），比写死 8px 稳：
       * 某些缩放比下它可能是 9px / 10px。
       */
      const gutter = el.offsetWidth - el.clientWidth
      lockedScrollEls.push({
        el,
        prevOverflow: el.style.overflowY,
        prevPadRight: el.style.paddingRight,
      })
      el.style.overflowY = 'hidden'
      if (gutter > 0) {
        const currentPad = Number.parseFloat(window.getComputedStyle(el).paddingRight) || 0
        el.style.paddingRight = `${currentPad + gutter}px`
      }
    }
  } else {
    for (const { el, prevOverflow, prevPadRight } of lockedScrollEls) {
      el.style.overflowY = prevOverflow
      el.style.paddingRight = prevPadRight
    }
    lockedScrollEls.length = 0
  }
}

// 组件被卸载时（切换路由）一定要解锁：否则菜单还开着就切走，页面会永远滚不动
onUnmounted(() => setPageScrollLocked(false))

function onSelect(key: string) {
  emit('update:show', false)
  if (key.startsWith('status:')) {
    void applyStatus(key.slice('status:'.length) as LibraryPlayStatus)
    return
  }
  if (key === 'launch') {
    void launch()
    return
  }
  if (key === 'remove') {
    confirmRemoveOpen.value = true
  }
}

/**
 * 启动游戏。
 *
 * 与 metaStore.launchGame 同一套流程（照抄而不是调用它，原因见文件头注释）：
 *   1. 先按库里记录的方式启动；
 *   2. exe 方式下 missing = 没有位置 / 文件已被移走 → 弹系统文件框选一次，
 *      存好位置再启动一次（用户取消就安静退出，不报错）；
 *   3. 其它失败（进程起不来）一律 toast 报错。
 */
async function launch() {
  const target = work.value
  if (!target || launching.value) return
  launching.value = true
  try {
    const source = target.source as LibrarySource
    // 生效的启动方式：库里选过就用它；没选过时 steam 源走 Steam、其它走本地 exe
    const mode = target.launchMode === 'steam' || target.launchMode === 'exe'
      ? target.launchMode
      : target.source === 'steam'
        ? 'steam'
        : 'exe'

    let result = await gameApi.launch(target.workId, source)
    if (result.missing && mode === 'exe') {
      const picked = await gameApi.pickExecutable(`选择「${target.name}」的游戏程序`)
      if (!picked) return // 用户取消：什么都不做，也不报错
      await gameApi.setPath(target.workId, picked, source)
      result = await gameApi.launch(target.workId, source)
    }
    if (!result.started) throw new Error(result.message || '启动失败')
    toastSuccess('已启动游戏', { description: target.name || target.workId })
    // 启动会写 last_launch_at（队列排序要用），让页面重读一次列表
    emit('changed')
  } catch (err) {
    toastError('启动游戏失败', { description: toMessage(err) })
  } finally {
    launching.value = false
  }
}

/** 改游玩状态：写库 → 让页面重读（下拉里的 ✓ 也跟着换） */
async function applyStatus(status: LibraryPlayStatus) {
  const target = work.value
  if (!target || savingStatus.value) return
  // 点的是当前状态：什么都不用做（不必发一次无意义的写请求）
  if (normalizePlayStatus(target.playStatus) === status) return
  savingStatus.value = true
  try {
    const saved = await libraryApi.setPlayStatus(target.workId, status, target.source as LibrarySource)
    // 就地改一下，让菜单再打开时 ✓ 已经在新的那一项上（列表重读是异步的）
    target.playStatus = saved
    toastSuccess('游玩状态已更新', { description: `${target.name || target.workId} · ${playStatusLabel(saved)}` })
    emit('changed')
  } catch (err) {
    toastError('更新游玩状态失败', { description: toMessage(err) })
  } finally {
    savingStatus.value = false
  }
}

/** 确认后的删除：复用 store 的批量删除（传一条就是单条删，封面文件由后端一起清） */
async function doRemove() {
  const target = work.value
  if (!target || removing.value) return
  removing.value = true
  try {
    const removed = await library.removeMany([target])
    if (removed > 0) {
      confirmRemoveOpen.value = false
      toastSuccess('已从游戏库删除', { description: target.name || target.workId })
      emit('changed')
    } else {
      // store 里已经把失败原因汇总进 error 并弹过 toast 了，这里只保持弹窗打开
    }
  } finally {
    removing.value = false
  }
}
</script>

<!-- n-dropdown 的浮层是 teleport 到 body 的，scoped 样式命中不了里面的选项，
     所以这条必须写非 scoped（与 LibraryPage 里 .add-game-modal 同一处理）。 -->
<style>
/* 「开始游戏」那一行（2026-12-13 用户「开始游戏选项样式 可以复用work的开始游戏btn」）。
   renderLabel 把这一项的**内容**换成了真按钮（n-button type=primary，与 /works 那颗
   同一套 theme token：品牌实心底、--color-text-on-brand 文字、6px 圆角、
   play/activity 图标）。

   这里只负责把这一行**包住按钮的容器**摆好，不碰按钮自己的颜色 ——
   颜色、hover、禁用透明度全部由 naive Button 主题给（见 styles/naiveTheme.ts 的
   buttonLike），这样它与 /works 那颗是同一个来源，将来改主题两边一起变。
   容器给 6px 内边距：让按钮不贴菜单两侧边缘，也不压住下面那条分割线。

   ⚠️ 下面三条都是为了「按钮装进 naive 的 label 格子里还能保持原尺寸」（2026-12-14）：
     · line-height: normal —— label 容器的行高是 optionHeight(32px)，按钮 35.2px 高，
       不重置的话整行会被行高撑成 32px 而按钮溢出/被裁；
     · white-space: normal —— label 容器是 nowrap，按钮里的文字本来不会换行，
       留着 nowrap 只是让"启动中…"这种文案在极窄窗口下不至于从按钮里溢出去；
     · padding 上下给足，让 35.2px 的按钮在 32px 行高里也有 4~6px 的呼吸空间。 */
.lib-ctx-launch-row {
  padding: 4px 8px 6px;
  line-height: normal;
  white-space: normal;
}

/* 按钮撑满这一行宽度（block 已经做了 100%，这里只是保证父容器不会收缩成内容宽） */
.lib-ctx-launch-row .n-button {
  width: 100%;
}

/* 那两条「修正」只作用于「装着 launch 行的那条 option」，靠 :has() 精确限定，
   不影响同一个菜单里别的选项（游玩状态 / 从库中删除 仍然保留正常缩进与行高）。
   optionHeightMedium 是 32px，这里让它按内容自适应：按钮 35.2px + 上下 padding。
   注意 body 自己还带着 --disabled / --pending / --active 这些修饰类（naive 把它们
   加在 body 上，不在 option 上），所以下面改的是 body 自身。 */
.n-dropdown-option > .n-dropdown-option-body:has(> .n-dropdown-option-body__label > .lib-ctx-launch-row) {
  height: auto;
  line-height: normal;
  padding: 0;
  /* naive 的禁用态会给整条 body 压 40% 透明；按钮自己有禁用样式，再压一层会变成
     "灰上加灰"，与 /works 那颗禁用态对不上。这里把 body 的透明度还原，只让按钮自己表达。 */
  opacity: 1;
}

.n-dropdown-option
  > .n-dropdown-option-body:has(> .n-dropdown-option-body__label > .lib-ctx-launch-row)
  > .n-dropdown-option-body__prefix,
.n-dropdown-option
  > .n-dropdown-option-body:has(> .n-dropdown-option-body__label > .lib-ctx-launch-row)
  > .n-dropdown-option-body__suffix {
  width: 0;
  min-width: 0;
  padding: 0;
}

/* 这一项不要把 naive 的 hover 底色铺出来：里面整块是品牌色实心按钮，
   再垫一层 --n-option-color-hover 只会在按钮上下左右漏出一圈方块。
   仍保留 pending（键盘选中）与 active 两态的底色 —— 那时按钮可能正被键盘"指着"，
   需要这层提示。 */
.n-dropdown-option
  > .n-dropdown-option-body:has(> .n-dropdown-option-body__label > .lib-ctx-launch-row):not(
    .n-dropdown-option-body--pending
  ):not(.n-dropdown-option-body--active)::before {
  background-color: transparent;
}
</style>
