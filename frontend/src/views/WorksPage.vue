<!-- frontend/src/views/WorksPage.vue
     作品详情页（/works）：入口为游戏库（/library）点击封面，搜索入口在游戏库顶栏的「添加游戏」；编排 hero、动作栏、吸顶子导航与各 tab 面板。
     子组件与 composable 见 frontend/src/components/works/ 与 frontend/src/composables/useWorkPalette.ts、useWorkHeroImage.ts、useWorkInfo.ts。 -->
<template>
  <div class="works-page w-full h-full min-h-0 flex flex-col" :style="dynamicStyle">
    <div
      ref="scrollEl"
      class="work-scroll h-full min-h-0 overflow-y-auto overflow-x-hidden select-text"
    >
      <template v-if="meta.work">
        <!-- hero（内含 #actions 动作栏，动作栏是 hero 底部按钮行） -->
        <div class="work-glass">
          <WorkHero
            :work="meta.work"
            :background-src="meta.heroSrc"
            :cover-src="coverSrc"
            :source-label="sourceLabel"
            :source="meta.source"
            :stored="meta.stored"
            :play-status="meta.playStatus"
            :play-status-saving="meta.playStatusSaving"
            :subtitle="heroSubtitle"
            :rating="heroRating"
            :rating-count-text="heroRatingCountText"
            :steam-review-text="steamReviewText"
            :last-launch-text="lastLaunchText"
            :play-time-text="playTimeText"
            @palette="applyWorkPalette"
            @set-play-status="meta.setPlayStatus"
            @back="goLibrary"
            @hero-context-menu="openHeroMenu"
          >
            <template #actions>
              <WorkTopBar
                :disabled="!meta.work.coverUrl"
                :downloading="meta.downloading"
                :stored="meta.stored"
                :game-path="meta.monitorPath"
                :game-path-exists="meta.monitorPathExists"
                :launch-path="meta.launchPath"
                :launch-path-exists="meta.launchPathExists"
                :launch-mode="meta.effectiveLaunchMode"
                :steam-source="meta.source === 'steam'"
                :running="meta.gameRunning"
                :launching="meta.launching"
                :loading="meta.loading"
                :source-url="meta.work.sourceUrl ?? ''"
                :source-label="sourceLabel"
                @download="handleStoreIn"
                @launch="handleLaunch"
                @change-path="meta.changeMonitorPath"
                @set-launch-mode="meta.setGameLaunchMode"
                @refetch="refetch"
                @open-folder="handleOpenGameFolder"
                @open-save="handleOpenSave"
              />
              <!-- 收藏按钮：打开「加入收藏库」弹窗，可勾选多个收藏库或新建 -->
              <n-tooltip trigger="hover">
                <template #trigger>
                  <n-button
                    class="work-fav-btn"
                    :class="{ 'work-fav-btn--on': favoriteCount > 0 }"
                    secondary
                    round
                    :disabled="!meta.stored"
                    :aria-label="favoriteButtonLabel"
                    @click="openFavoritePicker"
                  >
                    <template #icon>
                      <span class="i-lucide-star icon-sm" aria-hidden="true" />
                    </template>
                    收藏
                    <span v-if="favoriteCount > 0" class="ml-1 text-xs tabular-nums">
                      {{ favoriteCount }}
                    </span>
                  </n-button>
                </template>
                {{ favoriteTooltip }}
              </n-tooltip>
            </template>
          </WorkHero>
        </div>

        <!-- 吸顶子导航 + 下方两栏 -->
        <div class="work-tabs-wrap">
          <WorkSubnav :active-tab="activeTab" :tabs="visibleTabs" @select="switchTab" />

          <div class="work-below" :class="{ 'work-below--info': activeTab === 'info' }">
            <!-- 左窄栏：只在「作品信息」tab 显示 -->
            <WorkInfoSidebar v-if="activeTab === 'info'" @edit="switchTab('edit')" />

            <!-- 右主栏：当前 tab 的内容卡片 -->
            <main class="work-main">
              <!-- ① 作品信息 -->
              <WorkInfoPanel v-if="activeTab === 'info'" @edit="switchTab('edit')" />

              <!-- ② 游戏统计 -->
              <div v-else-if="activeTab === 'stats'" class="work-panel work-panel--stats" role="tabpanel" aria-label="游戏统计">
                <WorkPlayStats :work-id="meta.work.id" :source="meta.source" />
              </div>

              <!-- ③ 编辑：元数据表单 + 标签（都先改草稿，点各自的「保存」才写库） -->
              <div v-else-if="activeTab === 'launch'" class="work-panel" role="tabpanel" aria-label="启动设置">
                <WorkLaunchSettings />
              </div>

              <!-- 编辑：元数据表单 + 标签（都先改草稿，点各自的「保存」才写库） -->
              <div v-else-if="activeTab === 'edit'" class="work-panel" role="tabpanel" aria-label="编辑">
                <!-- 数据源卡片：来源+编号、更换数据源重抓、手动补全缺失字段 -->
                <WorkDataSourceCard />
                <!-- 元数据表单按类别拆成多张卡片（基本信息 / 发售与价格 / 内容与链接 / 图像），
                     顶部一条全局保存/还原；外层不套 n-card。 -->
                <WorkEditorForm />
                <n-card size="small">
                  <MetaTagEditor />
                </n-card>
                <p class="m-0 text-xs text-tertiary">
                  元数据与标签都是「改完点保存」才写库：元数据走打补丁（只提交改过的字段），
                  标签整份覆盖；清空某项输入框保存后，raw_json 与库里对应的列会一起清掉。
                  想重新抓取原站数据用动作栏右侧的刷新图标（抓取只读，不会覆盖这里的修改）。
                </p>
              </div>

              <!-- 截图：F11 截取的本地截图列表 + 灯箱 -->
              <div v-else-if="activeTab === 'screenshots'" class="work-panel" role="tabpanel" aria-label="截图">
                <WorkScreenshots :work-id="meta.work.id" :source="meta.source" />
              </div>

              <!-- 插件贡献的作品 tab：组件通过可选 props（source / workId）或 getPluginContext() 取上下文 -->
              <div
                v-else-if="activePluginTabComponent"
                class="work-panel"
                role="tabpanel"
                :aria-label="activeTabManifest?.label ?? '插件'"
              >
                <component
                  :is="activePluginTabComponent"
                  :source="meta.source"
                  :work-id="meta.work.id"
                />
              </div>
            </main>
          </div>
        </div>
      </template>

      <!-- 正在读取作品：骨架屏占位 -->
      <div v-else-if="meta.loading" class="flex flex-col gap-3 p-4" aria-busy="true">
        <n-skeleton height="420px" :sharp="false" />
        <n-skeleton height="56px" :sharp="false" />
        <n-skeleton height="220px" :sharp="false" />
      </div>

      <MetaEmptyState
        v-else
        icon="i-lucide-inbox"
        title="还没有选中作品"
        hint="去「游戏库」点一张封面进来，或在那里用「添加游戏」添加新作品。"
      />
    </div>

    <!-- hero 右键菜单：更改 / 裁剪 hero 图像 -->
    <n-dropdown
      :show="heroMenu.show"
      :x="heroMenu.x"
      :y="heroMenu.y"
      trigger="manual"
      placement="bottom-start"
      :options="heroMenuOptions"
      :render-label="renderRichDropdownRow"
      @select="onHeroMenuSelect"
      @clickoutside="closeHeroMenu"
    />

    <WorkImageConfirmModal
      v-model:show="heroImageOpen"
      :path="heroPickPath"
      kind="hero"
      :saving="heroImageSaving"
      @confirm="applyHeroImageChange"
    />

    <!-- 裁剪 hero 大图：右键菜单入口，复用共享裁剪弹窗 -->
    <WorkImageCropModal
      v-model:show="heroCropOpen"
      kind="hero"
      :src="heroCropSrc"
      :saving="heroCropSaving"
      :original-src="heroCropOriginalSrc"
      @confirm="applyHeroCrop"
    />

    <!-- 存档管理弹窗：作品顶部栏「打开存档」没有可用存档时弹出 -->
    <SaveManagerModal
      v-model:show="saveManagerOpen"
      :work-id="meta.work?.id ?? ''"
      :work-name="meta.work?.name ?? ''"
      :source="meta.source"
    />

    <!-- 加入收藏库弹窗：勾选/新建收藏库 -->
    <CollectionPickerModal
      v-model:show="favoritePickerOpen"
      :works="favoriteWorks"
      title="加入收藏库"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { NButton, NCard, NDropdown, NSkeleton, NTooltip } from 'naive-ui'
import { useMetaStore } from '../stores/metaStore'
import { gameApi } from '../services/gameService'
import { saveApi } from '../services/saveService'
import { toastError, toastSuccess, toastWarning } from '../utils/toast'
import { renderRichDropdownRow } from '../utils/dropdownMenu'
import { useLibraryStore } from '../stores/libraryStore'
import { useCollectionStore, collectionWorkKey } from '../stores/collectionStore'
import { useLayoutStore } from '../stores/layoutStore'
import { getWorkTabs } from '../extensions/registry'
import type { WorkTabManifest } from '../extensions/types'
import { useGameStatusPolling } from '../composables/useGameStatusPolling'
import { useWorkPalette } from '../composables/useWorkPalette'
import { useWorkHeroImage } from '../composables/useWorkHeroImage'
import { useWorkInfo } from '../composables/useWorkInfo'
import MetaEmptyState from '../components/meta/MetaEmptyState.vue'
import MetaTagEditor from '../components/meta/MetaTagEditor.vue'
import WorkEditorForm from '../components/works/WorkEditorForm.vue'
import WorkDataSourceCard from '../components/works/WorkDataSourceCard.vue'
import WorkHero from '../components/works/WorkHero.vue'
import WorkInfoPanel from '../components/works/WorkInfoPanel.vue'
import WorkInfoSidebar from '../components/works/WorkInfoSidebar.vue'
import WorkPlayStats from '../components/works/WorkPlayStats.vue'
import WorkScreenshots from '../components/works/WorkScreenshots.vue'
import WorkLaunchSettings from '../components/works/WorkLaunchSettings.vue'
import WorkSubnav from '../components/works/WorkSubnav.vue'
import WorkTopBar from '../components/works/WorkTopBar.vue'
import WorkImageConfirmModal from '../components/works/WorkImageConfirmModal.vue'
import WorkImageCropModal from '../components/works/WorkImageCropModal.vue'
import SaveManagerModal from '../components/works/SaveManagerModal.vue'
import CollectionPickerModal from '../components/library/CollectionPickerModal.vue'

// 状态与请求全在 store 里；本页面只做排布。
const router = useRouter()
const meta = useMetaStore()
const library = useLibraryStore()
const collectionStore = useCollectionStore()
const layoutStore = useLayoutStore()

/** 收藏按钮：当前作品所在的收藏库 */
const favoriteCollections = computed(() => {
  const work = meta.work
  if (!work) return []
  const key = collectionWorkKey({ source: meta.source, workId: work.id })
  return collectionStore.collections.filter((item) => (item.workKeys ?? []).includes(key))
})
const favoriteCount = computed(() => favoriteCollections.value.length)
const favoriteButtonLabel = computed(() =>
  favoriteCount.value > 0 ? `已在 ${favoriteCount.value} 个收藏库中，点击修改` : '加入收藏库',
)
const favoriteTooltip = computed(() =>
  favoriteCount.value > 0
    ? `已加入：${favoriteCollections.value.map((item) => item.name).join('、')}`
    : '加入收藏库',
)
const favoritePickerOpen = ref(false)
const favoriteWorks = computed(() =>
  meta.work && meta.stored ? [{ source: meta.source, workId: meta.work.id, name: meta.work.name }] : [],
)

function openFavoritePicker() {
  if (!meta.stored || !meta.work) return
  favoritePickerOpen.value = true
}

/**
 * 当前选中的 tab。
 * 默认「作品信息」而不是「游戏统计」：从游戏库点封面进来时先看简介与元数据。
 */
const activeTab = ref<string>('info')

/** 可见作品 tab：注册表顺序 + 布局偏好的显隐 */
const visibleTabs = computed<WorkTabManifest[]>(() =>
  layoutStore.workTabOrder
    .map((id) => getWorkTabs().find((tab) => tab.id === id))
    .filter(
      (tab): tab is WorkTabManifest =>
        Boolean(tab) && !layoutStore.isHidden('workTabs', tab!.id),
    ),
)

/** 当前选中的 tab 声明（插件 tab 用它的 component 渲染内容） */
const activeTabManifest = computed<WorkTabManifest | undefined>(() =>
  getWorkTabs().find((tab) => tab.id === activeTab.value),
)

/** 当前 tab 是插件贡献时返回其组件（内置 tab 为 undefined，由上面的 v-if 分支渲染） */
const activePluginTabComponent = computed(() => activeTabManifest.value?.component ?? null)

// 当前 tab 被隐藏（或切换作品时）回落到第一个可见 tab
watch(visibleTabs, (tabs) => {
  if (!tabs.length) return
  if (!tabs.some((tab) => tab.id === activeTab.value)) {
    activeTab.value = tabs[0].id
  }
})

/** 存档管理弹窗（顶部栏「打开存档」发现没有可用存档时打开） */
const saveManagerOpen = ref(false)

/** 滚动容器引用（切换作品时回到顶部，避免停在上一个作品滚下去的位置） */
const scrollEl = ref<HTMLElement | null>(null)

/**
 * 切换 tab：保持当前滚动位置。
 * 面板卸载时子树塌缩，浏览器会把 .work-scroll 的 scrollTop 夹回 0，新面板插入后也回不去，
 * 所以切 tab 前先记住位置，DOM 更新后写回去，并在 rAF 再兜一次。
 */
function switchTab(next: string) {
  if (activeTab.value === next) return
  const top = scrollEl.value?.scrollTop ?? 0
  activeTab.value = next
  const restore = () => {
    const el = scrollEl.value
    if (!el) return
    // 新 tab 内容比原位置短时交给浏览器夹到最大值，不超过它自己的上限
    el.scrollTop = Math.min(top, Math.max(0, el.scrollHeight - el.clientHeight))
  }
  void nextTick(() => {
    restore()
    requestAnimationFrame(restore)
  })
}

/** Hikarinagi 式动态配色（hero 平均色 → --work-dyn-*，见 frontend/src/composables/useWorkPalette.ts） */
const { dynamicStyle, applyWorkPalette, resetWorkPalette } = useWorkPalette()

/** 信息栏与作品信息 tab 的派生数据（见 frontend/src/composables/useWorkInfo.ts） */
const {
  sourceLabel,
  coverSrc,
  heroSubtitle,
  heroRating,
  heroRatingCountText,
  steamReviewText,
  lastLaunchText,
  playTimeText,
} = useWorkInfo()

/** hero 图像右键菜单 / 更换 / 裁剪（见 frontend/src/composables/useWorkHeroImage.ts） */
const {
  heroMenu,
  heroMenuOptions,
  openHeroMenu,
  closeHeroMenu,
  onHeroMenuSelect,
  heroImageOpen,
  heroPickPath,
  heroImageSaving,
  heroCropOpen,
  heroCropSrc,
  heroCropSaving,
  heroCropOriginalSrc,
  applyHeroImageChange,
  applyHeroCrop,
  resetHeroImageState,
} = useWorkHeroImage()

/**
 * hero 左上角「返回」：回游戏库。
 * 用 push('/library') 而不是 router.back()：本页可能来自添加游戏弹窗或直接通过
 * hash 进入，back 会退到不确定的位置；游戏库是本页唯一的"上一级"。
 */
function goLibrary() {
  void router.push('/library')
}

// ===== 打开游戏文件夹 =====
/**
 * 打开这个作品在资源管理器里的文件夹：
 *   找不到（没记位置 / manifest 找不到 / 文件夹不在）→ 提示原因并引导选一次 exe，
 *   记录完成后重新打开。
 */
async function handleOpenGameFolder() {
  const current = meta.work
  if (!current || !meta.stored) return
  try {
    let result = await gameApi.openGameFolder(current.id, meta.source)
    if (result.missing) {
      toastWarning('未找到游戏文件夹', { description: result.message || undefined })
      const picked = await gameApi.pickExecutable(`选择「${current.name}」的游戏程序`)
      if (!picked) return
      await gameApi.setMonitorPath(current.id, picked, meta.source)
      void meta.refreshGameStatus()
      result = await gameApi.openGameFolder(current.id, meta.source)
    }
    if (!result.opened) {
      toastError('打开游戏文件夹失败', { description: result.message || undefined })
      return
    }
    toastSuccess('已打开游戏文件夹', { description: result.folder })
  } catch (err) {
    toastError('打开游戏文件夹失败', {
      description: err instanceof Error ? err.message : String(err),
    })
  }
}

// ===== 打开游戏存档 =====
/**
 * 顶部栏「打开存档」：
 *   - 只有一个可用存档 → 直接打开那个文件夹；
 *   - 找到多个可用存档 → 打开「存档管理」列表，供选择打开哪一个 / 设为默认；
 *   - 没有可用存档 → 同样打开存档管理，重新搜索或手动选择。
 */
async function handleOpenSave() {
  const current = meta.work
  if (!current || !meta.stored) return
  try {
    const paths = await saveApi.list(current.id, meta.source)
    const usable = paths.filter((item) => item.exists)
    if (usable.length !== 1) {
      saveManagerOpen.value = true
      return
    }
    const result = await saveApi.openPath(usable[0].path)
    if (result.missing) {
      saveManagerOpen.value = true
      return
    }
    if (!result.opened) {
      toastError('打开游戏存档失败', { description: result.message || undefined })
    }
  } catch (err) {
    toastError('打开游戏存档失败', {
      description: err instanceof Error ? err.message : String(err),
    })
  }
}

/**
 * 重新抓取元数据：跳过本地库缓存，强制联网再解析一次。
 * 成功后静默刷新页面内容，不额外弹提示；失败由 store（metaStore.fail）统一弹错误提示。
 */
async function refetch() {
  const work = meta.work
  if (!work || meta.loading) return
  await meta.loadById(work.id, true)
}

/**
 * 游戏运行状态轮询：每 5 秒问一次，游戏启动/退出后按钮能在几秒内从
 * 「游戏启动」切成「运行中」再切回来；窗口重新获得焦点时立刻刷新一次。
 * 轮询本身在 frontend/src/composables/useGameStatusPolling.ts（library hero 轮播也共用）。
 */
const statusPolling = useGameStatusPolling(() => meta.refreshGameStatus(), {
  enabled: () => meta.stored,
})

/**
 * 「游戏启动」按钮的处理：先等 store 里的启动动作跑完，再排上启动后的几次状态复核
 * （与 hero 用同一套 recheckAfterLaunch：800ms / 2.5s / 5s）。
 */
async function handleLaunch() {
  await meta.launchGame()
  statusPolling.recheckAfterLaunch()
}

/**
 * 「入库」按钮 —— 这是**唯一**会把作品收进游戏库的动作：
 *   后端 Store 抓文本元数据写进库、把封面落到 covers/ 并记账；
 *   搜索和打开详情都只读不写，所以游戏库里只会出现点过入库的作品。
 * 入库成功后重拉一次游戏库列表，卡片（含封面）立刻可见。
 */
async function handleStoreIn() {
  if (meta.stored) return
  await meta.storeIn()
  // 成功/失败提示由 store 统一弹 toast（见 frontend/src/stores/metaStore.ts 的 done/fail）
  if (meta.stored) await library.load(true)
}

// 换作品：清掉动态配色与 hero 图像菜单状态，滚动回顶
watch(
  () => meta.work?.id,
  () => {
    resetWorkPalette()
    resetHeroImageState()
    if (scrollEl.value) scrollEl.value.scrollTop = 0
  },
)

onMounted(() => {
  // 列表本身不在这页渲染；这里只是让游戏库 store 有数据（hero 的竖版封面、入库后新卡片都要它）
  void library.load()
  void collectionStore.load()
  // 从别的页面进来时 store 里可能已经有作品（applyWork 已检测过），这里再对齐一次。
  // 轮询的首次查询由 useGameStatusPolling 的 onMounted 负责，这里只补这一次"立刻对齐"。
  void meta.refreshGameStatus()
})
</script>

<style scoped>
/* ===== 页面底色：Hikarinagi 式动态配色 =====
   底色 / 卡片 / 边框由 hero 图取出的动态主色与当前主题色混出（见 frontend/src/composables/useWorkPalette.ts），
   页面上不渲染 .work-page-ambient 模糊底，卡片保持不透明。 */
.works-page {
  position: relative;
  isolation: isolate;
  background: var(--work-dyn-bg, var(--color-bg-primary));
}

/* ===== 整页滚动容器 =====
   整页滚动（overflow-y-auto），滚动条隐藏（scrollbar-width:none）；同时作为容器查询的宿主，
   下方断点按内容区真实宽度判断（DPR 1.25 / 侧栏开合都不会算错）。 */
.work-scroll {
  position: relative;
  scrollbar-width: none;
  container-type: inline-size;
  container-name: workpage;
}

.work-scroll::-webkit-scrollbar {
  display: none !important;
  width: 0 !important;
  height: 0 !important;
}

/* ===== hero + 动作栏（动作栏在 hero 的 #actions 插槽里）===== */
.work-glass {
  position: relative;
  flex-shrink: 0;
}

/* hero 里的动作栏透明铺开，不画实色卡片背景 */
.work-glass :deep(.work-topbar) {
  background: transparent;
  border: 0;
  padding: 0;
}

.work-glass :deep(.work-topbar--glass) {
  background: transparent;
}

/* hero 动作栏（WorkTopBar 打在 #actions 插槽里，样式归 WorksPage 作用域）：
   透明铺开压在 hero 图上；右侧图标按钮与文字按钮用主题玻璃底 + 主题文字色 */
.work-hero :deep(.work-topbar) {
  background: transparent;
  border: 0;
  padding: 0;
  gap: 12px;
  flex-wrap: wrap;
}

.work-hero :deep(.work-topbar .work-topbar-icon) {
  width: 34px;
  height: 34px;
  border-radius: 999px;
  background: color-mix(in srgb, var(--color-bg-card) 72%, transparent);
  border: 1px solid color-mix(in srgb, var(--color-border) 75%, transparent);
  backdrop-filter: blur(6px);
  -webkit-backdrop-filter: blur(6px);
}

/* 次要按钮（更换位置 / 图标按钮）的文字/图标跟主题文字色走。
   注意：必须排除 primary 类型（启动 / 入库按钮）：它的文字色由 naiveTheme 的
   textColorPrimary = --color-text-on-brand 决定，与 library hero 的启动按钮保持同一规则；
   若统一设为主题主文字色，两处启动按钮的文字色调会不一致。 */
.work-hero :deep(.work-topbar .n-button:not(.n-button--primary-type)) {
  --n-text-color: var(--color-text-on-hero) !important;
  --n-text-color-hover: var(--color-text-on-hero) !important;
  --n-text-color-pressed: var(--color-text-on-hero) !important;
  --n-text-color-focus: var(--color-text-on-hero) !important;
}

/* 收藏占位按钮：压在 hero 图上 → 主题玻璃底 + 主题文字色（与主按钮区分） */
.work-fav-btn {
  --n-color: color-mix(in srgb, var(--color-bg-card) 72%, transparent) !important;
  --n-color-hover: color-mix(in srgb, var(--color-bg-card) 88%, transparent) !important;
  --n-color-pressed: color-mix(in srgb, var(--color-bg-card) 96%, transparent) !important;
  --n-color-focus: color-mix(in srgb, var(--color-bg-card) 88%, transparent) !important;
  --n-border: 1px solid color-mix(in srgb, var(--color-border) 75%, transparent) !important;
  --n-border-hover: 1px solid color-mix(in srgb, var(--color-border-dark) 75%, transparent) !important;
  --n-text-color: var(--color-text-on-hero) !important;
  --n-text-color-hover: var(--color-text-on-hero) !important;
  --n-text-color-pressed: var(--color-text-on-hero) !important;
  --n-text-color-focus: var(--color-text-on-hero) !important;
  backdrop-filter: blur(6px);
  -webkit-backdrop-filter: blur(6px);
}

/* 已加入收藏库：星标与文字用品牌色（hero 玻璃底上仍保持可读） */
.work-fav-btn--on {
  --n-text-color: var(--color-brand-text) !important;
  --n-text-color-hover: var(--color-brand-text) !important;
  --n-text-color-pressed: var(--color-brand-text) !important;
  --n-text-color-focus: var(--color-brand-text) !important;
  --n-border: 1px solid var(--color-primary) !important;
  --n-border-hover: 1px solid var(--color-primary) !important;
}

/* ===== 下方两栏：左窄栏（sticky，在 WorkInfoSidebar 里）+ 右主栏（tab 内容） ===== */
.work-tabs-wrap {
  position: relative;
  isolation: isolate;
  flex: 0 0 auto;
  display: flex;
  flex-direction: column;
}

.work-below {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 24px;
  align-items: start;
  width: 100%;
  max-width: 1480px;
  margin: 0 auto;
  padding: 24px 28px 56px;
  box-sizing: border-box;
}

/* 只有「作品信息」tab 才显示左侧信息栏 */
.work-below--info {
  grid-template-columns: 300px minmax(0, 1fr);
}

/* ===== 右主栏：tab 内容卡片 ===== */
.work-main {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.work-panel {
  display: flex;
  flex-direction: column;
  gap: 16px;
  min-width: 0;
}

/* 「游戏统计」「编辑」里的 naive 卡片也套动态配色与 16px 圆角 */
.works-page :deep(.n-card) {
  border-radius: 16px;
  background-color: var(--work-dyn-card, var(--color-bg-card)) !important;
  border-color: var(--work-dyn-border, var(--color-border-light)) !important;
}

/* ===== 容器查询（按内容区真实宽度，而不是视口宽度） ===== */
@container workpage (max-width: 900px) {
  .work-below {
    grid-template-columns: 1fr;
    gap: 16px;
    padding: 16px 16px 40px;
  }

  .work-below--info {
    grid-template-columns: 1fr;
  }
}
</style>
