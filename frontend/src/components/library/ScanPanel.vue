<!-- frontend/src/components/library/ScanPanel.vue
     「扫描添加」面板：来源由「添加游戏」下拉菜单锁定（Steam 库 / 本地文件夹），支持拖入 exe；点「扫描」先选主数据源与查询源，结果按来源拆行，
     默认只入库主源行、其他来源作为 supplements 补缺（只补空值）；数据与批量逻辑在 stores/scanStore.ts，新数据源在 services/sources.ts 注册。 -->
<template>
  <div class="scan-panel flex flex-col gap-4" :class="scan.resultsView ? 'min-h-0 flex-1' : ''">
    <template v-if="!scan.resultsView">
    <!-- 拖入的 exe 文件：条目已就绪，直接选主源 → 多源搜索 -->
    <template v-if="scan.dropped">
      <div class="flex flex-col gap-2">
        <span class="text-sm text-secondary">已拖入的 exe（{{ scan.count }} 个）</span>
        <div class="max-h-[160px] overflow-y-auto scrollbar-theme rounded-[10px] border-theme bg-card px-4 py-3">
          <ul class="list-none m-0 p-0 flex flex-col gap-1.5">
            <li
              v-for="(entry, index) in scan.entries"
              :key="`drop-${index}`"
              class="flex items-center gap-2 text-sm text-primary"
            >
              <span class="i-lucide-file-play icon-sm text-tertiary shrink-0" aria-hidden="true" />
              <span class="truncate">{{ entry.name }}</span>
              <span class="ml-auto text-xs text-tertiary truncate max-w-[48%]" :title="entry.path">{{ entry.path }}</span>
            </li>
          </ul>
        </div>
        <p class="m-0 text-xs text-tertiary leading-relaxed">
          搜索前会让你选择主数据源，默认查询全部数据源；入库时会记录该 exe 作为启动程序。
        </p>
      </div>
    </template>

    <!-- 本地文件夹：路径 + 系统选择框 + 识别方式 -->
    <template v-else-if="scan.source === 'folder'">
      <div class="flex flex-col gap-2">
        <span class="text-sm text-secondary">游戏目录</span>
        <div class="flex items-center gap-2">
          <n-input
            v-model:value="scan.folderPath"
            size="large"
            round
            placeholder="例如 D:\Games"
            autocomplete="off"
            spellcheck="false"
            :disabled="scan.scanning"
            @keydown.enter.prevent="requestScan"
          >
            <template #prefix>
              <span class="i-lucide-folder icon-sm text-tertiary" aria-hidden="true" />
            </template>
          </n-input>
          <n-button
            type="primary"
            size="large"
            round
            class="shrink-0"
            :loading="scan.picking"
            :disabled="scan.picking || scan.scanning"
            @click="scan.pickFolder()"
          >
            <template #icon>
              <span class="i-lucide-folder-open icon-sm" aria-hidden="true" />
            </template>
            {{ scan.picking ? '选择中' : '选择…' }}
          </n-button>
        </div>
      </div>

      <div class="flex flex-col gap-2">
        <span class="text-sm text-secondary">识别方式</span>
        <SegmentedControl
          :model-value="scan.mode"
          :options="MODE_OPTIONS"
          aria-label="识别方式"
          block
          :disabled="scan.scanning"
          @update:model-value="onModeChange"
        />
        <p class="m-0 text-xs text-tertiary leading-relaxed">{{ modeHint }}</p>
      </div>

      <!-- 子文件夹级数：三档用滑块，按层时再填正整数；层数超过目录实际深度由后端报错，
           前端 toast 显示，不静默返回空列表。不写 localStorage，不记住上次值。 -->
      <div class="flex flex-col gap-3">
        <span class="text-sm text-secondary">扫描级数</span>
        <SegmentedControl
          :model-value="scan.depthMode"
          :options="DEPTH_OPTIONS"
          aria-label="扫描级数"
          block
          :disabled="scan.scanning"
          @update:model-value="onDepthModeChange"
        />
        <!-- 行内「第 / 步进器 / 层（提示）」间距 20px，步进器内 −、N、+ 之间 8px。 -->
        <div v-if="scan.depthMode === 'level'" class="flex items-center gap-5">
          <span class="text-xs text-tertiary shrink-0">第</span>
          <!-- 层数选择：左减 / 右加，淡色背景 -->
          <div class="depth-stepper" role="group" aria-label="扫描层数">
            <n-button
              size="large"
              class="depth-stepper-btn"
              :disabled="scan.scanning || scan.depth <= 1"
              aria-label="减少一层"
              @click="stepDepth(-1)"
            >
              <span class="i-lucide-minus icon-sm" aria-hidden="true" />
            </n-button>
            <span class="depth-stepper-value tabular-nums" aria-live="polite">{{ scan.depth }}</span>
            <n-button
              size="large"
              class="depth-stepper-btn"
              :disabled="scan.scanning"
              aria-label="增加一层"
              @click="stepDepth(1)"
            >
              <span class="i-lucide-plus icon-sm" aria-hidden="true" />
            </n-button>
          </div>
          <span class="text-xs text-tertiary shrink-0">层（超过目录深度会报错）</span>
        </div>
        <p class="m-0 text-xs text-tertiary leading-relaxed">{{ depthHint }}</p>
      </div>
    </template>

    <p v-else class="m-0 text-sm text-tertiary leading-relaxed">
      自动读取 Steam 的 <code class="font-mono">steamapps\appmanifest_&lt;id&gt;.acf</code>，按 appid 从 Steam 商店取游戏信息；
      封面取本机 <code class="font-mono">appcache\librarycache</code> 里该 id 目录下的 600x900 / capsule 图（没有就不用封面）。
      没装 Steam 就换成「本地文件夹」扫本地库。
    </p>

    <!-- 扫描 → 自动搜索/取详情（扫描中与结果的展示在结果视图里） -->
    <div class="flex items-center gap-3 flex-wrap">
      <n-button
        type="primary"
        size="large"
        round
        :loading="scan.scanning"
        :disabled="scan.scanning"
        @click="requestScan"
      >
        <template #icon>
          <span class="i-lucide-search icon-sm" aria-hidden="true" />
        </template>
        {{ scan.scanning ? '扫描中…' : scan.dropped ? '搜索并添加' : '扫描' }}
      </n-button>
    </div>
    </template>

    <!-- 结果视图：只显示返回 + 扫描摘要 + 进度/停止 + 批量入库 + 结果列表，列表占满剩余高度 -->
    <template v-else>
      <div class="flex items-center gap-3 flex-wrap shrink-0">
        <n-button quaternary size="small" class="shrink-0" @click="scan.backToSetup()">
          <template #icon>
            <span class="i-lucide-arrow-left icon-sm" aria-hidden="true" />
          </template>
          返回
        </n-button>
        <span class="min-w-0 truncate text-sm text-secondary" :title="sourceSummary">{{ sourceSummary }}</span>
        <div class="ml-auto flex items-center gap-3 flex-wrap">
          <span v-if="scan.scanning" class="text-sm text-tertiary">正在扫描目录…</span>
          <span v-else-if="scan.searching" class="text-sm text-tertiary">
            {{ searchLabel }} {{ scan.searched }}/{{ scan.count }}…
          </span>
          <span v-else-if="scan.detailing" class="text-sm text-tertiary">
            获取详情 {{ scan.detailed }}/{{ scan.detailTotal }}…
          </span>
          <span v-else-if="scan.matches.length" class="text-sm text-tertiary">
            匹配 {{ scan.matchedCount }}/{{ scan.count }}
            <template v-if="scan.matches.length"> · 主源 {{ sourceLabelOf(scan.mainSource) }}</template>
            <template v-if="failedCount"> · 失败 {{ failedCount }}</template>
          </span>
          <n-button v-if="scan.searching || scan.detailing" quaternary size="small" @click="scan.stopSearch()">
            停止
          </n-button>
          <n-button
            v-if="failedCount && !scan.searching && !scan.detailing && !scan.scanning"
            text
            type="primary"
            size="small"
            :disabled="scan.storingAll"
            @click="retryFailed"
          >
            重试失败项
          </n-button>
        </div>
      </div>

      <span v-if="scan.status" class="shrink-0 text-xs text-tertiary">{{ scan.status }}</span>

      <!-- 批量入库：一键全部（只入主源行） / 勾选部分 -->
      <div
        v-if="scan.mainStorableCount || scan.selectedCount"
        class="flex shrink-0 items-center gap-3 flex-wrap"
      >
      <label class="flex items-center gap-2 text-sm text-secondary cursor-pointer select-none">
        <n-checkbox
          size="large"
          :checked="scan.allSelected"
          :disabled="scan.storingAll || scan.searching || scan.detailing"
          @update:checked="(value: boolean) => scan.toggleSelectAll(value)"
        />
        全选
      </label>
      <n-button
        size="large"
        round
        :disabled="scan.storingAll || scan.searching || scan.detailing || !scan.mainStorableCount"
        @click="storeAll"
      >
        {{ scan.storingAll ? `入库中 ${scan.storeProgress}/${scan.storeTotal}` : `全部入库（${scan.mainStorableCount}）` }}
      </n-button>
      <n-button
        size="large"
        round
        type="primary"
        :disabled="scan.storingAll || scan.searching || !scan.selectedCount"
        @click="storeSelected"
      >
        入库所选（{{ scan.selectedCount }}）
      </n-button>
    </div>

      <!-- 搜索结果：只渲染已匹配的行（含已入库），搜索中 / 无匹配 / 失败等占位行不显示；
           行随匹配返回逐条追加，失败数由顶部汇总并统一重试。按扫描顺序排列，一个扫描条目 = 每个来源一行（主源行带徽标） -->
      <div
        v-if="visibleMatches.length"
        class="min-h-0 flex-1 overflow-y-auto scrollbar-theme rounded-[10px] border-theme bg-card"
      >
      <ul class="list-none m-0 p-0">
        <li
          v-for="match in visibleMatches"
          :key="match.entryIndex + ':' + match.source"
          class="flex items-center gap-3 px-4 py-3 border-b-theme-light last:border-none"
        >
          <!-- 勾选框：只有「未入库」的行可勾；已入库的行留同宽占位保证封面左对齐 -->
          <div v-if="!scan.isStored(match)" class="w-[20px] shrink-0 flex-center">
            <n-checkbox
              size="large"
              :checked="match.selected"
              :disabled="scan.storingAll || match.storing"
              :aria-label="`选择「${match.workName || match.entry.name}」（${sourceLabel(match)}）`"
              @update:checked="() => scan.toggleSelect(match)"
            />
          </div>
          <span v-else class="w-[20px] shrink-0" aria-hidden="true" />

          <MetaCover :src="match.cover" :alt="match.workName" size="row" />

          <div class="flex-1 min-w-0">
            <p class="m-0 text-[15px] font-medium text-primary truncate" :title="match.message || matchTitle(match)">
              {{ matchTitle(match) }}
            </p>
            <p class="m-0 mt-1 text-xs text-tertiary truncate">
              <!-- 来源：图标 + 名称（图标来自本地打包的 SVG/PNG） -->
              <span class="src-label">
                <SourceIcon :source="match.source" :size="13" />
                {{ sourceLabel(match) }}
              </span>
              <span v-if="match.source === scan.mainSource" class="src-main">主源</span>
              <template v-if="match.state === 'matched'">
                <span class="font-mono ml-1.5">{{ match.workId }}</span>
                <span class="mx-1">·</span>
              </template>
              <span>{{ match.entry.name }}</span>
            </p>
            <!-- 入库后回填的作品信息（社团 · 形式 · 发售日 · 容量） -->
            <p v-if="match.info" class="m-0 mt-0.5 text-xs text-tertiary truncate" :title="match.info">{{ match.info }}</p>
            <p v-if="match.message" class="m-0 mt-0.5 text-xs text-warning truncate" :title="match.message">{{ match.message }}</p>
            <p v-if="match.storeError" class="m-0 mt-0.5 text-xs text-danger truncate" :title="match.storeError">{{ match.storeError }}</p>
          </div>

          <n-tag v-if="scan.isStored(match)" size="small" type="success" :bordered="true" class="shrink-0">
            已入库
          </n-tag>
          <n-button v-else text type="primary" size="small" class="shrink-0" @click="openDetail(match)">
            详情
          </n-button>
        </li>
      </ul>
      </div>
      <!-- 扫描/搜索进行中且还没有匹配结果：铺骨架屏 -->
      <div
        v-else-if="scan.scanning || scan.searching || scan.detailing"
        class="flex min-h-0 flex-1 flex-col gap-2 overflow-hidden rounded-[10px] border-theme bg-card p-4"
        aria-busy="true"
      >
        <n-skeleton v-for="i in 5" :key="`scan-skeleton-${i}`" height="48px" :sharp="true" />
      </div>
      <p v-else-if="scan.error" class="m-0 text-sm text-danger">{{ scan.error }}</p>
      <!-- 空态只覆盖「扫描没扫到任何条目」（没有 exe / 文件夹）；扫到了条目但一个都没匹配时由顶部「匹配 0/N」说明 -->
      <p v-else-if="scan.done && !scan.count" class="m-0 text-sm text-tertiary">
        {{ emptyHint }}
      </p>
      <p v-else-if="scan.done" class="m-0 text-sm text-tertiary">没有匹配到作品。</p>
    </template>

    <!-- ── 主数据源选择弹窗（扫描前弹出）────────────────────────────────────
         主数据源是互斥选项，用大卡片按钮；查询数据源不互斥，用「左侧圆孔胶囊 + 选中品牌色填充」。
         列表直接来自 LIBRARY_SOURCES（统一注册表），加数据源时自动出现。 -->
    <n-modal
      v-model:show="sourceModalOpen"
      preset="card"
      title="选择主数据源"
      :mask-closable="false"
      :style="{ width: 'min(640px, 92vw)' }"
      :mask-style="{ backdropFilter: 'blur(8px)' }"
    >
      <div class="flex flex-col gap-5">
        <p class="m-0 text-sm text-secondary leading-relaxed">
          选择主要给 <b class="text-primary font-medium">work 界面</b> 提供信息的数据源；
          其余来源只用来补齐主源缺失的字段，不会覆盖主源已有的内容。
        </p>

        <!-- 互斥的主数据源：大卡片按钮（图标 + 名称 + 说明） -->
        <div class="grid grid-cols-3 gap-3 max-[520px]:grid-cols-1" role="radiogroup" aria-label="主数据源">
          <button
            v-for="item in LIBRARY_SOURCES"
            :key="item.value"
            type="button"
            class="source-card"
            :class="{ 'source-card--on': dialogMain === item.value }"
            role="radio"
            :aria-checked="dialogMain === item.value"
            @click="dialogMain = item.value"
          >
            <span class="source-card-icon">
              <SourceIcon :source="item.value" :size="26" />
            </span>
            <span class="source-card-title">{{ item.label }}</span>
            <span class="source-card-desc">{{ item.description }}</span>
            <span v-if="dialogMain === item.value" class="source-card-check" aria-hidden="true">
              <span class="i-lucide-check icon-xs" />
            </span>
          </button>
        </div>

        <!-- 不互斥的查询数据源：胶囊 + 左侧圆孔 + 选中品牌色填充 -->
        <div class="flex flex-col gap-2">
          <span class="text-sm text-secondary">同时查询的数据源（默认全部，用于补缺）</span>
          <div class="flex flex-wrap gap-2.5" role="group" aria-label="查询数据源">
            <button
              v-for="item in LIBRARY_SOURCES"
              :key="item.value"
              type="button"
              class="src-pill"
              :class="{ 'src-pill--on': dialogQuery.includes(item.value) }"
              :aria-pressed="dialogQuery.includes(item.value)"
              @click="toggleQuerySource(item.value)"
            >
              <span class="src-pill-hole" aria-hidden="true">
                <span v-if="dialogQuery.includes(item.value)" class="i-lucide-check" />
              </span>
              <SourceIcon :source="item.value" :size="15" />
              <span>{{ item.label }}</span>
            </button>
          </div>
          <p class="m-0 text-xs text-tertiary">至少保留一个查询数据源。</p>
        </div>

        <div class="flex justify-end gap-2">
          <n-button size="large" round @click="sourceModalOpen = false">取消</n-button>
          <n-button size="large" round type="primary" @click="confirmScan">
            <template #icon>
              <span class="i-lucide-search icon-sm" aria-hidden="true" />
            </template>
            开始扫描
          </n-button>
        </div>
      </div>
    </n-modal>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { NButton, NCheckbox, NInput, NModal, NSkeleton, NTag } from 'naive-ui'
import { useScanStore } from '../../stores/scanStore'
import type { FolderScanDepthMode, FolderScanMode, ScanMatch, ScanStoreResult } from '../../stores/scanStore'
import { toastError, toastWarning } from '../../utils/toast'
import type { LibrarySource } from '../../services/libraryService'
import { LIBRARY_SOURCES, sourceLabelOf } from '../../services/sources'
import SegmentedControl from '../ui/SegmentedControl.vue'
import SourceIcon from '../ui/SourceIcon.vue'
import MetaCover from '../meta/MetaCover.vue'

const scan = useScanStore()

/** 结果区只渲染已匹配的行（含已入库）；其余状态只参与顶部汇总与重试 */
const visibleMatches = computed(() => scan.matches.filter((match) => match.state === 'matched'))

/** 结果视图顶部显示本次扫描的来源摘要（拖入的 exe / 文件夹路径 / Steam 库） */
const sourceSummary = computed(() => {
  if (scan.dropped) return `拖入的 exe（${scan.count} 个）`
  if (scan.source === 'steam') return `Steam 库 · 主源 ${sourceLabelOf(scan.mainSource)}`
  return `${scan.folderPath || '游戏目录'} · 主源 ${sourceLabelOf(scan.mainSource)}`
})
/** 搜索失败或被停止的行：用于顶部失败数汇总与批量重试 */
const failedMatches = computed(() =>
  scan.matches.filter((match) => match.state === 'error' || match.state === 'stopped'),
)
const failedCount = computed(() => failedMatches.value.length)

/** 重试所有失败项：同一条目只重搜一次（retryMatch 会重搜该条目的全部来源行） */
function retryFailed() {
  const seen = new Set<number>()
  for (const match of failedMatches.value) {
    if (seen.has(match.entryIndex)) continue
    seen.add(match.entryIndex)
    void scan.retryMatch(match)
  }
}

/** 详情要带上来源：同一个编号在 dlsite / steam 里是两条库记录 */
const emit = defineEmits<{ detail: [workId: string, source: LibrarySource] }>()

/** 只有查询 Steam 一个来源时，说法上不叫「搜索」 */
const searchLabel = computed(() =>
  scan.querySources.length === 1 && scan.querySources[0] === 'steam' ? '获取信息' : '搜索中',
)

const MODE_OPTIONS = [
  { value: 'exe', label: '按 exe 识别' },
  { value: 'folder', label: '按文件夹名' },
]

/** 三档级数：一级 / 按层（严格第 N 层）/ 无限递归 */
const DEPTH_OPTIONS = [
  { value: 'one', label: '一级' },
  { value: 'level', label: '按层' },
  { value: 'recursive', label: '无限递归' },
]

function onModeChange(value: string | number | boolean) {
  scan.setMode(value as FolderScanMode)
}

function onDepthModeChange(value: string | number | boolean) {
  scan.setDepthMode(value as FolderScanDepthMode)
}

/** 左右按钮调层数：下限 1，上限不设（超深由后端「碰底报错」告诉用户） */
function stepDepth(delta: number) {
  scan.setDepth(scan.depth + delta)
}

/** 两种识别方式的差别（多源匹配 + 主源在扫描前弹窗里选） */
const modeHint = computed(() =>
  scan.mode === 'exe'
    ? '扫描每个一级子文件夹里的 .exe，用 exe 文件名当游戏名；不递归，也不含根目录自己的 .exe。扫描前会让你选择主数据源，默认查询全部数据源。'
    : '只读目录第一层，直接用子文件夹名当游戏名。扫描前会让你选择主数据源，默认查询全部数据源；其他来源的结果只用来补缺。',
)

/** 级数说明：按层严格只取第 N 层，递归会钻到底（找到 exe 的文件夹不再往下钻） */
const depthHint = computed(() => {
  if (scan.depthMode === 'recursive') {
    return scan.mode === 'exe'
      ? '无限递归：任何一层直接含 .exe 的文件夹都算一个游戏；找到 exe 后不再往它的子目录找。'
      : '无限递归：列出所有层级的文件夹，用文件夹名当游戏名。'
  }
  if (scan.depthMode === 'level') {
    return scan.mode === 'exe'
      ? `严格取第 ${scan.depth} 层文件夹里的 .exe；中间层的 exe 不算。层数超过目录深度会报错。`
      : `严格取第 ${scan.depth} 层的文件夹名当游戏名；层数超过目录深度会报错。`
  }
  return scan.mode === 'exe'
    ? '只扫描一级子文件夹里的 .exe（原有行为）。'
    : '只读一级子文件夹名（原有行为）。'
})

const emptyHint = computed(() => {
  if (scan.source === 'steam') {
    return '没有读到已安装的 Steam 游戏（steamapps\\appmanifest_*.acf）。没装 Steam 的话，换成「本地文件夹」扫本地库。'
  }
  if (scan.mode === 'exe') return '这些子文件夹里没有发现 .exe（根目录自己的 exe 不算）。'
  return '该目录下没有一级子文件夹。'
})

// ===== 主数据源选择弹窗 =====
const sourceModalOpen = ref(false)
const dialogMain = ref<LibrarySource>(scan.mainSource)
const dialogQuery = ref<LibrarySource[]>([...scan.querySources])

/** 点「扫描」：先校验路径，再弹出主数据源选择 */
function requestScan() {
  if (scan.scanning) return
  if (!scan.dropped && scan.source === 'folder' && !scan.folderPath.trim()) {
    toastError('请先选择或填写游戏文件夹')
    return
  }
  dialogMain.value = scan.mainSource
  dialogQuery.value = [...scan.querySources]
  sourceModalOpen.value = true
}

/** 多选查询数据源：至少保留一个（取消最后一个时忽略） */
function toggleQuerySource(source: LibrarySource) {
  const index = dialogQuery.value.indexOf(source)
  if (index >= 0) {
    if (dialogQuery.value.length <= 1) return
    dialogQuery.value = dialogQuery.value.filter((item) => item !== source)
  } else {
    dialogQuery.value = [...dialogQuery.value, source]
  }
}

/** 确认：写入主源 / 查询源 → 开始扫描 */
function confirmScan() {
  scan.setMainSource(dialogMain.value)
  scan.setQuerySources(dialogQuery.value)
  sourceModalOpen.value = false
  void scan.scan()
}

/** 一行的来源文字 */
function sourceLabel(match: ScanMatch): string {
  return sourceLabelOf(match.source)
}

function matchTitle(match: ScanMatch): string {
  if (match.state === 'matched') return match.workName || match.entry.name
  if (match.state === 'searching') return searchLabel.value + '…'
  if (match.state === 'error') return `${sourceLabelOf(match.source)} 获取信息失败`
  if (match.state === 'stopped') return '未搜索（已停止）'
  if (match.state === 'empty') return match.message ? '已跳过' : '未找到匹配作品'
  return match.entry.name
}

/** 点「详情」：带上这一行的来源进 /works 核对 */
function openDetail(match: ScanMatch) {
  emit('detail', match.workId, match.source)
}

/**
 * 批量入库的收尾提示：成功不弹 toast（行内已有「已入库」状态、游戏库网格也会多出卡片），
 * 只保留失败、未找到程序、未找到存档位置这类需要用户处理的提示。
 */
function reportStoreResult(result: ScanStoreResult) {
  if (result.failed > 0) {
    toastError(`${result.failed} 款入库失败`, {
      description: scan.storeError || '展开结果行可以看到具体原因',
    })
  }
  if (result.exeMissing > 0) {
    toastWarning(`${result.exeMissing} 款未找到游戏程序`, {
      description: '未自动匹配到用于监控/计时的 exe，请到作品页点「选择游戏程序」手动指定',
    })
  }
  if (result.saveMissing > 0) {
    toastWarning(`${result.saveMissing} 款未找到存档位置`, {
      description: '可到作品页点「打开存档」，在存档管理里重新搜索或手动选择',
    })
  }
}

async function storeAll() {
  reportStoreResult(await scan.storeAll())
}

async function storeSelected() {
  reportStoreResult(await scan.storeSelected())
}
</script>

<style scoped>
/* ===== 层数选择：左减 / 右加 + 淡色单色背景 ===== */
.depth-stepper {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding: 2px;
  border-radius: 10px;
  background: var(--color-bg-secondary);
}

.depth-stepper-btn {
  --n-width: 36px;
  --n-height: 36px;
  --n-color: var(--color-bg-secondary);
  --n-color-hover: var(--color-bg-tertiary);
  --n-color-pressed: var(--color-bg-tertiary);
  --n-color-focus: var(--color-bg-secondary);
  --n-text-color: var(--color-text-primary);
  --n-text-color-hover: var(--color-text-primary);
  --n-text-color-pressed: var(--color-text-primary);
  --n-text-color-focus: var(--color-text-primary);
  --n-border: none;
  --n-border-hover: none;
  --n-border-pressed: none;
  --n-border-focus: none;
}

.depth-stepper-value {
  min-width: 34px;
  text-align: center;
  font-size: 15px;
  font-weight: 600;
  color: var(--color-text-primary);
}

/* 来源文字：图标 + 名称同一行，和行内编号一样是辅助信息 */
.src-label {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-weight: 500;
  color: var(--color-text-secondary);
}

/* 「主源」徽标：品牌色淡底 + 品牌文字 */
.src-main {
  display: inline-block;
  margin-left: 6px;
  padding: 0 6px;
  border-radius: 999px;
  background: var(--color-primary-light);
  color: var(--color-brand-text);
  font-size: 10px;
  font-weight: 600;
  line-height: 16px;
  vertical-align: 1px;
}

/* ===== 主数据源大卡片 ===== */
.source-card {
  position: relative;
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 6px;
  padding: 16px 14px;
  border-radius: 14px;
  border: 1px solid var(--color-border);
  background: var(--color-bg-card);
  color: var(--color-text-primary);
  text-align: left;
  font-family: inherit;
  cursor: pointer;
  transition:
    border-color var(--motion-fast) var(--ease-enter),
    background-color var(--motion-fast) var(--ease-enter),
    transform var(--motion-fast) var(--ease-enter);
}

.source-card:hover {
  border-color: var(--color-primary);
  background: var(--color-bg-hover);
}

.source-card:active {
  transform: scale(0.98);
}

.source-card--on {
  border-color: var(--color-primary);
  background: color-mix(in srgb, var(--color-primary) 12%, var(--color-bg-card));
}

.source-card-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 44px;
  height: 44px;
  border-radius: 12px;
  background: var(--color-bg-secondary);
  color: var(--color-brand-text);
}

.source-card-title {
  font-size: 15px;
  font-weight: 600;
  line-height: 1.3;
}

.source-card-desc {
  font-size: 12px;
  line-height: 1.45;
  color: var(--color-text-tertiary);
}

.source-card-check {
  position: absolute;
  top: 10px;
  right: 10px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 20px;
  height: 20px;
  border-radius: 50%;
  background: var(--color-primary);
  color: var(--color-text-on-brand);
  font-size: 12px;
}

/* ===== 多选数据源胶囊：左侧圆孔 + 选中品牌色填充 ===== */
.src-pill {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  height: 40px;
  padding: 0 16px 0 8px;
  border-radius: 999px;
  border: 1px solid var(--color-border);
  background: var(--color-bg-card);
  color: var(--color-text-secondary);
  font-family: inherit;
  font-size: 14px;
  font-weight: 500;
  cursor: pointer;
  transition:
    background-color var(--motion-fast) var(--ease-enter),
    border-color var(--motion-fast) var(--ease-enter),
    color var(--motion-fast) var(--ease-enter),
    transform var(--motion-fast) var(--ease-enter);
}

.src-pill:hover {
  border-color: var(--color-primary);
  color: var(--color-text-primary);
}

.src-pill:active {
  transform: scale(0.97);
}

.src-pill-hole {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 20px;
  height: 20px;
  border-radius: 50%;
  border: 1.5px solid currentColor;
  opacity: 0.7;
  font-size: 12px;
  flex-shrink: 0;
  transition:
    background-color var(--motion-fast) var(--ease-enter),
    border-color var(--motion-fast) var(--ease-enter),
    opacity var(--motion-fast) var(--ease-enter);
}

.src-pill--on {
  background: var(--color-primary);
  border-color: var(--color-primary);
  color: var(--color-text-on-brand);
}

.src-pill--on .src-pill-hole {
  background: var(--color-text-on-brand);
  border-color: var(--color-text-on-brand);
  color: var(--color-primary);
  opacity: 1;
}
</style>
