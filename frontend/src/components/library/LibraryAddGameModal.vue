<!-- frontend/src/components/library/LibraryAddGameModal.vue
     添加游戏弹窗（2026-12-19 从 views/LibraryPage.vue 拆出）：
       · 两种模式由外部「添加游戏」下拉菜单锁定（mode = scan / manual），弹窗内不提供切换；
       · scan：ScanPanel（选主数据源 / 层级 / 拖入 exe / 扫描结果入候选）；
       · manual：数据源下拉（SourceSelect）+ 大胶囊搜索框（MetaSearchBar）+ 候选列表
         （MetaCandidateList）+ 固定底部的分页（MetaPager）；
       · 搜索/翻页/游戏库的一次性反馈全部走 toast（store 里弹）；
       · 命中作品或点候选「详情」后：清空关键词 → 关弹窗 → 进 /works 看详情。
     点遮罩不关闭（用户要求）：只有右上角 ✕ 与 Esc 能关；mask 加一层模糊。 -->
<template>
  <n-modal
    :show="show"
    preset="card"
    title="添加游戏"
    :mask-closable="false"
    :style="modalStyle"
    :mask-style="{ backdropFilter: 'blur(8px)' }"
    :class="['add-game-modal', { 'add-game-modal--results': resultMode }]"
    :content-style="{ display: 'flex', flexDirection: 'column', minHeight: 0, flex: '1 1 auto', overflow: 'hidden' }"
    @update:show="(value: boolean) => emit('update:show', value)"
  >
    <div
      class="flex min-h-0 flex-1 flex-col gap-4"
      :class="mode === 'manual' ? 'overflow-hidden' : 'overflow-y-auto scrollbar-theme pr-1'"
    >
      <!-- 添加方式由「添加游戏」下拉菜单锁定（2026-12-17 用户第 3 条）：
           点手动搜索就只能手动搜索，点从 Steam/本地文件夹导入就只能扫描，弹窗内不再提供切换。 -->

      <!-- 扫描添加：扫出来的名字点一下就进搜索（名字同时会写进手动搜索的输入框） -->
      <ScanPanel v-if="mode === 'scan'" class="min-h-0" @detail="openScanResult" />

      <!-- 手动搜索（2026-12-17 用户第 5 条重排，贴近 library 工具条）：
           数据源互斥且以后会新增来源 → 下拉框（带来源图标，选项来自 LIBRARY_SOURCES）；
           搜索框 = 大号胶囊；候选列表 = 大尺寸行 + 圆角卡片 + 分页固定底部。 -->
      <template v-else>
        <div class="flex items-center gap-2.5 shrink-0">
          <!-- #64：进入搜索结果视图后只保留这一行（返回 + 来源 + 搜索框），
               其余空间全部让给候选列表与底部分页。 -->
          <n-button
            v-if="resultMode"
            quaternary
            size="small"
            class="shrink-0"
            aria-label="返回搜索"
            @click="backToSearch"
          >
            <template #icon>
              <span class="i-lucide-arrow-left icon-sm" aria-hidden="true" />
            </template>
            返回
          </n-button>
          <!-- to="body" 由 SourceSelect 默认带上：naive 在 modal 里默认把下拉浮层挂到 modal 卡片内，
               卡片 overflow:hidden 会把菜单裁成只剩第一项（2026-12-17 实测只看到 DLsite） -->
          <SourceSelect
            class="shrink-0 w-[150px]"
            :value="meta.manualSearchSource"
            :consistent-menu-width="false"
            :disabled="meta.loading"
            aria-label="数据源"
            @update:value="(value: string) => meta.setManualSearchSource(value as LibrarySource)"
          />
          <MetaSearchBar
            class="flex-1 min-w-0"
            v-model="meta.keyword"
            :loading="meta.loading"
            @submit="submitSearch"
          />
        </div>
        <p v-if="!resultMode" class="m-0 shrink-0 text-sm text-tertiary leading-relaxed">{{ searchHint }}</p>
      </template>

      <!-- 候选：只显示当前选中数据源的结果（分页固定在卡片底部） -->
      <template v-if="mode === 'manual' && manualResultVisible">
        <div class="flex min-h-[180px] flex-1 flex-col overflow-hidden rounded-[10px] border-theme bg-card">
          <div v-scroll-fade class="scroll-fade min-h-0 flex-1 overflow-y-auto scrollbar-theme">
            <MetaCandidateList
              :candidates="meta.searchCandidates"
              :covers="meta.candidateCovers"
              @select="chooseCandidate"
            />
            <!-- 选中的源还在路上、且一条候选都没有：铺骨架屏而不是「没有结果」 -->
            <div
              v-if="activePending && !activeCandidates.length"
              class="flex flex-col gap-2 p-4"
              aria-busy="true"
            >
              <n-skeleton v-for="i in 4" :key="`cand-skeleton-${i}`" height="44px" :sharp="true" />
            </div>
            <!-- 已结束、确实一条都没有才说"没搜到"（失败时已弹 toast，不重复） -->
            <p
              v-else-if="showNoResult && !activeCandidates.length"
              class="m-0 px-5 py-6 text-center text-xs text-tertiary"
            >
              没有搜索到结果：换个关键词再试。
            </p>
          </div>

          <!-- 分页只属于当前源；Steam 没有分页。
               翻页改成顶部那条很细的「处理中」进度条（原来是常驻 loading toast，
               2026-11-25 用户收紧 toast 口径后放回页面内，不再弹浮层）。 -->
          <div
            v-if="meta.searchCandidates.length && meta.searchPageCount > 1"
            class="shrink-0 border-t-theme-light px-3 py-3"
          >
            <n-progress
              v-if="meta.pageLoading || meta.multiSearching"
              class="mb-2"
              type="line"
              :percentage="100"
              processing
              :show-indicator="false"
              :height="2"
            />
            <MetaPager
              :page="meta.searchPage"
              :page-count="meta.searchPageCount"
              @change="meta.setSearchPage"
            />
          </div>
        </div>
      </template>
    </div>
  </n-modal>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import { NButton, NModal, NProgress, NSkeleton } from 'naive-ui'
import { useMetaStore } from '../../stores/metaStore'
import type { LibrarySource } from '../../services/libraryService'
import { sourceMeta } from '../../services/sources'
import MetaCandidateList from '../meta/MetaCandidateList.vue'
import MetaPager from '../meta/MetaPager.vue'
import MetaSearchBar from '../meta/MetaSearchBar.vue'
import ScanPanel from './ScanPanel.vue'
import SourceSelect from '../ui/SourceSelect.vue'

const props = withDefaults(
  defineProps<{
    show?: boolean
    /** scan = 扫描添加 / manual = 手动搜索；由页面的「添加游戏」下拉菜单决定 */
    mode?: 'scan' | 'manual'
  }>(),
  { show: false, mode: 'manual' },
)

const emit = defineEmits<{
  'update:show': [value: boolean]
}>()

const meta = useMetaStore()
const router = useRouter()

/** 当前来源是否已经进入可见阶段（还在搜或已结束） */
const manualResultVisible = computed(() => meta.multiSearching || meta.searchSettled)

/**
 * #64（2026-12-20 用户口径）：手动搜索一旦进入搜索/结果阶段，弹窗切「结果视图」——
 * 隐藏说明等上部 UI，只保留一行（返回 + 来源 + 搜索框），候选区占满并放大弹窗。
 */
const resultMode = computed(() => props.mode === 'manual' && manualResultVisible.value)

/** 结果视图把弹窗放大到接近全屏；普通视图保持原宽度 */
const modalStyle = computed(() =>
  resultMode.value
    ? { width: 'min(900px, 94vw)', height: 'min(80vh, 760px)' }
    : { width: 'min(680px, 92vw)' },
)

/** 返回搜索视图：清掉本次结果（保留关键词与来源），回到「说明 + 搜索框」状态 */
function backToSearch() {
  meta.clearResult()
}

/** 当前来源是否还在返回中（候选区据此铺骨架而不是「没结果」） */
const activePending = computed(() => meta.multiSearching && !meta.searchSettled)

/** 当前来源已有的候选（判断"是否真的没结果"用） */
const activeCandidates = computed<unknown[]>(() => meta.searchCandidates)

/** 已结束、确实一条都没有、且没有失败（失败已弹过 toast，不重复） */
const showNoResult = computed(
  () =>
    meta.searchSettled &&
    !meta.multiSearching &&
    !meta.searchFailed[meta.manualSearchSource] &&
    activeCandidates.value.length === 0,
)

/** 当前选中数据源的输入提示（未知来源用元数据表里的说明兜底，未来加源不用改这里） */
const searchHint = computed(() => {
  switch (meta.manualSearchSource) {
    case 'steam':
      return 'Steam：按游戏名搜索（最多 10 个候选，无分页）；点「详情」核对后再入库。'
    case 'vndb':
      return 'VNDB：按标题 / 别名搜索（每页 10 条），也可输入 v17 或纯数字 17 精确抓取；点「详情」核对后再入库。'
    case 'bangumi':
      return 'Bangumi：按游戏名搜索（每页 20 条），也可输入纯数字条目 ID 精确抓取；未登录时 NSFW 条目受限（可在 设置 → 数据源 里 OAuth 登录）。'
    case 'hikarinagi':
      return 'Hikarinagi：按游戏名搜索（每页 20 条），也可输入纯数字条目 ID 精确抓取；需先在 设置 → 数据源 配置应用级授权。'
    case 'dlsite':
      return 'DLsite：支持作品名模糊搜索与 RJ / RE / VJ 编号精确抓取；点「详情」核对后再入库。'
    default: {
      const item = sourceMeta(meta.manualSearchSource)
      return `${item.label}：${item.description}；点「详情」核对后再入库。`
    }
  }
})

/**
 * 提交搜索：**DLsite 与 Steam 一起搜**（metaStore.runMultiSearch）。
 * 命中作品（按编号精准抓）就直接进作品库；只是候选列表就留在弹窗里让用户点「详情」。
 *
 * ⚠️ 必须用 `runMultiSearch()` 的返回值把关，不能只看 `meta.work`：
 * store 里可能还留着上一次搜索的作品，搜索栏为空时点「搜索」会拿它跳详情页。
 */
async function submitSearch() {
  const searched = await meta.runMultiSearch()
  if (!searched) return
  if (meta.work) finishSearch()
}

/**
 * 点扫描结果里的「详情」：按编号精确抓取后进 /works 核对。
 * Steam 条目按 appid 读商店详情（source='steam'），其余仍走 DLsite 缓存优先。
 */
async function openScanResult(workId: string, source: LibrarySource = 'dlsite') {
  await meta.loadById(workId, false, source)
  if (meta.work) finishSearch()
}

/** 点候选「详情」：按当前选中的来源精确抓取 → 进作品库（新增来源无需改这里） */
async function chooseCandidate(id: string) {
  await meta.loadById(id, false, meta.manualSearchSource)
  if (meta.work) finishSearch()
}

/** 搜索成功：清空输入框 + 关弹窗 + 进作品库看详情（关键词不留到下一次开窗） */
function finishSearch() {
  meta.keyword = ''
  emit('update:show', false)
  void router.push('/works')
}

// props 在模板里按名称使用（show / mode）。
void props
</script>

<!-- n-modal 会 teleport 到 body：卡片根元素的类必须非 scoped，否则不一定命中 -->
<style>
.add-game-modal {
  display: flex;
  flex-direction: column;
  max-height: 86vh;
  overflow: hidden;
}

  .add-game-modal .n-card-header {
    flex-shrink: 0;
  }

  /* #64 结果视图：候选区吃满剩余高度（分页固定在卡片底部） */
  .add-game-modal--results .n-card__content {
    display: flex;
    flex-direction: column;
    min-height: 0;
    flex: 1 1 auto;
  }
</style>
