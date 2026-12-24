<!-- frontend/src/components/library/LibraryContextMenu.vue
     游戏库封面的右键菜单：开始游戏 / 游玩状态（五选一子菜单）/ 更改封面 / 裁剪封面 / 重新获取封面 / 从库中删除。
     业务复用 gameApi / libraryApi（不直调 metaStore.launchGame，它绑定「当前作品」会污染 /works）；只在非批量模式可用，删除用 n-modal 二次确认。 -->
<template>
  <!-- trigger="manual" + x/y：右键菜单不由点击触发，位置完全由指针决定，
       没有触发元素时 naive 靠这两个坐标定位浮层（点外部关闭、ESC、键盘上下移动都自带）。

       注意：「点外部关闭」在 manual 触发下不会自动发生（naive 的 Popover.handleClickOutside
       只在 trigger === 'click' 时才把 show 置 false），必须在这里手动接 clickoutside 并退给父级关菜单。 -->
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

  <!-- 裁剪当前封面：与 hero 右键、编辑 tab 共用同一个裁剪弹窗 -->
  <WorkImageCropModal
    v-model:show="coverCropOpen"
    kind="cover"
    :src="coverCropSrc"
    :saving="coverCropSaving"
    :original-src="coverCropOriginalSrc"
    @confirm="applyCoverCrop"
  />

  <!-- 删除确认：轻量 n-modal（与「添加游戏」弹窗同一套 preset="card"）。
       写清楚会删掉什么（封面文件也一起删）。 -->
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
  /** 打开「加入收藏库」弹窗 */
  'add-to-collection': [work: LibraryWork]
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
 * 当前这张游戏是否正在运行：菜单里的「开始游戏」按钮需要运行中态，判据与
 * WorkDownloadButton / LibraryHeroCarousel 一致（status.running）。
 * 每次菜单弹出时问一次 gameApi.status；失败静默保持 false，查不到不等于不能玩。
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

/** 一句话描述这张卡能做什么（菜单里"开始游戏"的禁用提示用） */
const launchBlockedHint = computed(() => {
  if (!work.value) return ''
  if (launching.value) return '正在启动…'
  return ''
})

/**
 * 菜单项。游玩状态做成五选一子菜单而非平铺五颗：右键菜单已有「开始游戏 / 删除」，
 * 再把五个状态平铺会把菜单拉成七行高的长条，在卡片右下角弹出时会顶到屏幕外。
 * 选中项用 label 前缀 ✓ 而非图标：同时能被无障碍朗读出来。
 */
const options = computed<DropdownOption[]>(() => {
  const current = work.value ? normalizePlayStatus(work.value.playStatus) : LIBRARY_PLAY_STATUS_DEFAULT
  return [
    // 「开始游戏」：品牌色实心按钮，与 /works 的开始游戏按钮一致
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
    richOption({
      key: 'add-to-collection',
      label: '加入收藏库…',
      description: '把这款游戏加入一个或多个收藏库（可新建）',
      menuIcon: 'i-lucide-folder-plus',
      disabled: !work.value,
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
 * 自定义渲染：只把「开始游戏」那一项渲染成真按钮 + 说明；其余项统一走富行渲染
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
 * 每次菜单重新弹出时把删除确认框关掉（上一张卡的确认框不该带到这一张）。
 *
 * 注意：判据必须是「打开了才清」，不能是「关闭时清」：onSelect() 里为了关菜单先
 * emit('update:show', false)，紧接着才把 confirmRemoveOpen 置 true；若在 open=false 时清确认框，
 * 确认框会被同一帧内立刻关回去，表现为点了没反应。清理只挂在「下一次打开」上。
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
 * 菜单开着的时候锁住页面滚动：n-dropdown 的 x/y 是视口坐标（见 LibraryPage 的
 * handleCardContextMenu 注释），菜单弹出后位置固定，底下滚动会让卡片跑掉、菜单悬在原地。
 *
 * 注意：本项目不是 html/body 在滚，各页自己开滚动（/library 是页面根 div 的
 * overflow-y-auto，/works 是 .work-scroll），给 documentElement 设 overflow:hidden 无效。
 * 必须把当前所有真正能滚的元素逐个锁住：计算样式 overflowY 为 auto/scroll 且内容溢出时，
 * 记下当前 overflow-y 并置为 hidden，关闭时原样还回去。
 * 隐藏滚动条会让内容宽度多出 8px，同时给 html 加 scrollbar-gutter: stable
 * （见 global.css 的 .scroll-locked），避免菜单弹出时横向抖动。
 */
const lockedScrollEls: Array<{ el: HTMLElement; prevOverflow: string; prevPadRight: string }> = []

function setPageScrollLocked(locked: boolean) {
  if (typeof document === 'undefined') return
  document.documentElement.classList.toggle('scroll-locked', locked)
  if (locked) {
    if (lockedScrollEls.length) return // 已经锁过（重复打开不叠加）
    // 注意：NodeList 不能直接 for...of（tsconfig 的 lib 只到 ESNext+DOM，没有
    // dom.iterable，vue-tsc 会报 TS2488），用 Array.from 转成真数组再遍历。
    const all = Array.from(document.querySelectorAll<HTMLElement>('*'))
    for (const el of all) {
      // 只认"真的在滚"的元素：overflowY 是 auto/scroll，且内容比可视区高
      const style = window.getComputedStyle(el)
      if (style.overflowY !== 'auto' && style.overflowY !== 'scroll') continue
      if (el.scrollHeight <= el.clientHeight) continue

      /**
       * 把滚动条占的那 8px 补回来：overflow-y 改 hidden 后滚动条消失，内容宽度会多出 8px，
       * auto-fill 封面网格可能因此多挤进一列或变宽。置为 hidden 的同时给同宽的右内边距，
       * 内容盒宽度不变。用 offsetWidth - clientWidth 量实际滚动条占宽，比写死 8px 稳。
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
  if (key === 'add-to-collection') {
    const target = work.value
    if (target) emit('add-to-collection', target)
  }
}

/**
 * 从数据源重新抓封面。后端只给没有本地封面的作品补，手动换过的图不会被冲掉；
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
 * 右键「裁剪封面」：优先后端返回的原图备份（.orig，裁剪前的版本）作为裁剪源，
 * 拿不到再用游戏库缓存的当前封面兜底。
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
 * 启动游戏：与 metaStore.launchGame 同一套流程（不直接调用它：它绑定在「当前作品」上，
 * 在库页调用会污染 /works 正在看的作品）：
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
      await gameApi.setMonitorPath(target.workId, picked, source)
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
/* 「开始游戏」一项：品牌色实心按钮 + 一行说明 */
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
