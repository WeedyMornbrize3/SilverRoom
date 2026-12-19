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

  <!-- 更换封面图片：选图 → 三选一确认（保存到 covers/ / 仅使用路径 / 取消） -->
  <WorkImageConfirmModal
    v-model:show="coverChangeOpen"
    :path="coverPickPath"
    kind="cover"
    :saving="coverImageSaving"
    @confirm="applyCoverChange"
  />

  <!-- 裁剪当前封面（2026-12-19 需求③）：与 hero 右键、编辑 tab 共用同一个裁剪弹窗 -->
  <WorkImageCropModal
    v-model:show="coverCropOpen"
    kind="cover"
    :src="coverCropSrc"
    :saving="coverCropSaving"
    :original-src="coverCropOriginalSrc"
    @confirm="applyCoverCrop"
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
  LIBRARY_PLAY_STATUS_META,
  normalizePlayStatus,
  playStatusLabel,
} from '../../services/libraryService'
import type { LibraryPlayStatus, LibrarySource, LibraryWork } from '../../services/libraryService'
import { libraryApi } from '../../services/libraryService'
import { gameApi } from '../../services/gameService'
import { useLibraryStore } from '../../stores/libraryStore'
import { toMessage } from '../../utils/metaFormat'
import { toastError, toastSuccess, toastWarning } from '../../utils/toast'
import { richOption, renderRichDropdownRow } from '../../utils/dropdownMenu'
import WorkImageConfirmModal from '../works/WorkImageConfirmModal.vue'
import WorkImageCropModal from '../works/WorkImageCropModal.vue'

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
/** 更改封面图片：确认框开关 / 已选文件 / 正在写库 */
const coverChangeOpen = ref(false)
const coverPickPath = ref('')
const coverImageSaving = ref(false)
/** 裁剪封面：弹窗开关 / 原图（本地封面 data URL）/ 正在保存 */
const coverCropOpen = ref(false)
const coverCropSrc = ref('')
const coverCropSaving = ref(false)
const coverCropOriginalSrc = ref('')
/** 正在从数据源重抓封面（右键「重新获取封面」） */
const coverFetching = ref(false)

/**
 * 当前这张游戏是否正在运行（2026-12-13：菜单里的「开始游戏」改成真按钮后需要它）。
 *
 * 为什么要查：/works 那颗主按钮有三态 —— 启动中 / **运行中** / 开始游戏，运行中时禁用。
 * 右键菜单如果只做「开始游戏」两态，正在跑的游戏仍然会显示可点、点下去再报错，
 * 与详情页的体验就不一致了。所以每次菜单弹出时问一次 gameApi.status，
 * 判据与 WorkDownloadButton / LibraryHeroCarousel 完全同一套（status.running）。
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
    // 「开始游戏」：保留品牌色实心按钮（2026-12-13 用户要求复用 /works 的开始游戏 btn）
    {
      key: 'launch',
      label: launching.value ? '启动中…' : '开始游戏',
      disabled: launching.value || !work.value,
    },
    richOption({
      key: 'status',
      label: `游玩状态：${playStatusLabel(current)}`,
      description: `当前：${playStatusLabel(current)} · 点击展开 5 个状态`,
      menuIcon: 'i-lucide-bookmark',
      disabled: savingStatus.value || !work.value,
      children: LIBRARY_PLAY_STATUSES.map((item) =>
        richOption({
          key: `status:${item.value}`,
          label: item.label,
          description: LIBRARY_PLAY_STATUS_META[item.value].description,
          menuIcon: LIBRARY_PLAY_STATUS_META[item.value].icon,
          selected: item.value === current,
        }),
      ),
    }),
    richOption({
      key: 'cover',
      label: '更改封面图片',
      description: '选择一张本地图片替换游戏库封面',
      menuIcon: 'i-lucide-image',
      disabled: coverImageSaving.value || !work.value,
    }),
    richOption({
      key: 'crop-cover',
      label: '裁剪封面',
      description: '对当前封面进行裁剪（原图会备份到 covers/）',
      menuIcon: 'i-lucide-crop',
      disabled: coverImageSaving.value || coverCropSaving.value || !work.value,
    }),
    richOption({
      key: 'refetch-cover',
      label: coverFetching.value ? '正在获取封面…' : '重新获取封面',
      description: '从数据源重新抓取并下载封面（已有封面不会被覆盖）',
      menuIcon: 'i-lucide-refresh-cw',
      disabled: coverFetching.value || !work.value,
    }),
    { type: 'divider', key: 'divider' },
    richOption({
      key: 'remove',
      label: '从库中删除',
      description: '移除作品及封面缓存（游玩记录保留）',
      menuIcon: 'i-lucide-trash-2',
      danger: true,
      disabled: removing.value || !work.value,
    }),
  ]
})

/**
 * 自定义渲染：只把「开始游戏」那一项换成真按钮 + 说明；其余项统一走富行渲染
 * （图标底座 + 标题 + 说明 + 选中对勾）。
 * 必须用 render-label 而不是 render-option：外层承载点击事件的节点由 naive 保留。
 */
const renderLabel: RenderLabel = (option) => {
  if (option.key !== 'launch') return renderRichDropdownRow(option)
  const isLaunching = launching.value
  const isRunning = Boolean(running.value)
  const text = isLaunching ? '启动中' : isRunning ? '运行中' : '开始游戏'
  const desc = isLaunching
    ? '正在启动游戏'
    : isRunning
      ? '游戏正在运行'
      : '使用库内记录的位置启动游戏'
  return h('div', { class: 'lib-ctx-launch-row' }, [
    h(
      NButton,
      {
        type: 'primary',
        block: true,
        disabled: isLaunching || isRunning || !work.value,
        loading: isLaunching,
        title: isRunning ? '游戏正在运行' : '开始游戏',
      },
      {
        icon: () =>
          h('span', { class: isRunning ? 'i-lucide-activity icon-sm' : 'i-lucide-play icon-sm' }),
        default: () => text,
      },
    ),
    h('span', { class: 'lib-ctx-launch-desc' }, desc),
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
    if (open) {
      confirmRemoveOpen.value = false
      coverChangeOpen.value = false
      coverPickPath.value = ''
      coverCropOpen.value = false
      coverCropSrc.value = ''
      coverCropOriginalSrc.value = ''
    }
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
    return
  }
  if (key === 'cover') {
    void startCoverChange()
  }
  if (key === 'crop-cover') {
    void startCoverCrop()
  }
  if (key === 'refetch-cover') {
    void refetchCover()
  }
}

/**
 * 从数据源重新抓封面（2026-12-18 用户要求「右键手动重试都要」）。
 * 后端只给**没有本地封面**的作品补，用户手动换过的图不会被冲掉；
 * 补完刷新这一条的 data URL，让卡片立刻显示新图。
 */
async function refetchCover() {
  const target = work.value
  if (!target || coverFetching.value) return
  coverFetching.value = true
  try {
    const result = await libraryApi.ensureWorkImages(
      target.workId,
      target.source as LibrarySource,
      true,
    )
    await library.refreshCover(target.workId, target.source as LibrarySource)
    if (result.filled > 0) {
      toastSuccess('封面已重新获取', { description: target.name || target.workId })
    } else {
      toastSuccess('暂时没有新的封面', {
        description: '该作品已有封面，或数据源每次都没返回封面图；下次进入还会自动重试',
      })
    }
    emit('changed')
  } catch (err) {
    toastError('获取封面失败', { description: toMessage(err) })
  } finally {
    coverFetching.value = false
  }
}

/** 选一张本地图片作为封面；选完先弹三选一确认，不直接写库 */
async function startCoverChange() {
  const target = work.value
  if (!target || coverImageSaving.value) return
  let picked = ''
  try {
    picked = await libraryApi.pickImageFile(`选择「${target.name || target.workId}」的封面图片`)
  } catch (err) {
    toastError('打开图片选择框失败', { description: toMessage(err) })
    return
  }
  if (!picked) return
  coverPickPath.value = picked
  coverChangeOpen.value = true
}

/** 确认框里的落法：true = 保存到 covers/，false = 只记路径 */
async function applyCoverChange(copyInto: boolean) {
  const target = work.value
  const path = coverPickPath.value.trim()
  if (!target || !path || coverImageSaving.value) return
  coverImageSaving.value = true
  try {
    await libraryApi.setWorkImage({
      workId: target.workId,
      source: target.source as LibrarySource,
      kind: 'cover',
      absPath: path,
      copyInto,
    })
    void library.refreshCover(target.workId, target.source as LibrarySource)
    coverChangeOpen.value = false
    toastSuccess('封面已更换', {
      description: copyInto ? '已保存到 covers/' : '只记录了图片路径',
    })
    emit('changed')
  } catch (err) {
    toastError('更换封面失败', { description: toMessage(err) })
  } finally {
    coverImageSaving.value = false
  }
}

/**
 * 右键「裁剪封面」：优先后端返回的原图备份（.orig，裁剪前的版本）作为裁剪源
 * （2026-12-19 用户「裁剪添加使用原图裁剪」），拿不到再用游戏库缓存的当前封面兜底。
 */
async function startCoverCrop() {
  const target = work.value
  if (!target || coverCropSaving.value) return
  const source = target.source as LibrarySource
  let currentSrc = library.coverFor({
    source: target.source as LibrarySource,
    workId: target.workId,
  })
  let originalSrc = ''
  try {
    const result = await libraryApi.workImageCropSource(target.workId, 'cover', source)
    if (result.currentUrl) currentSrc = result.currentUrl
    originalSrc = result.originalUrl
  } catch {
    // 取原图失败就用当前缓存封面
  }
  if (!currentSrc && !originalSrc) {
    toastWarning('当前没有可裁剪的本地封面', { description: '可以先点「重新获取封面」或「更改封面图片」' })
    return
  }
  if (work.value?.workId !== target.workId || work.value?.source !== target.source) return
  coverCropSrc.value = currentSrc
  coverCropOriginalSrc.value = originalSrc
  coverCropOpen.value = true
}

/** 裁剪确认：写入 covers/ 并替换指针（后端备份 .orig），同步刷新库内封面缓存 */
async function applyCoverCrop(dataUrl: string) {
  const target = work.value
  if (!target || coverCropSaving.value) return
  coverCropSaving.value = true
  try {
    await libraryApi.setWorkImageData({
      workId: target.workId,
      source: target.source as LibrarySource,
      kind: 'cover',
      dataUrl,
    })
    await library.refreshCover(target.workId, target.source as LibrarySource)
    coverCropOpen.value = false
    toastSuccess('封面已裁剪', { description: '原图已备份到 covers/（.orig）' })
    emit('changed')
  } catch (err) {
    toastError('保存裁剪封面失败', { description: toMessage(err) })
  } finally {
    coverCropSaving.value = false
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

<!-- n-dropdown 的浮层 teleport 到 body，非 scoped 样式放这里 -->
<style>
/* 「开始游戏」一项：品牌色实心按钮 + 一行说明（保留 2026-12-13 的按钮样式要求） */
.lib-ctx-launch-row {
  display: flex;
  flex-direction: column;
  align-items: stretch;
  gap: 4px;
  width: 100%;
  padding: 2px 0;
  line-height: normal;
  white-space: normal;
}

.lib-ctx-launch-row .n-button {
  width: 100%;
}

.lib-ctx-launch-desc {
  font-size: 11px;
  line-height: 1.35;
  color: var(--color-text-tertiary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

/* 这一项不铺整行 hover 底：里面就是品牌色实心按钮，整行底色会在按钮四周漏一圈方块；
   禁用态由按钮自己表达，body 不再叠 opacity */
.n-dropdown-option
  > .n-dropdown-option-body:has(> .n-dropdown-option-body__label > .lib-ctx-launch-row) {
  opacity: 1 !important;
}
.n-dropdown-option
  > .n-dropdown-option-body:has(> .n-dropdown-option-body__label > .lib-ctx-launch-row)::before {
  background-color: transparent !important;
}
</style>
