<!-- frontend/src/components/works/WorkDataSourceCard.vue
     编辑页「数据源」卡片（#58 / #67 / 2026-12-20 用户口径）：
       ① 显示当前数据源 + 编号，可手改来源/编号后「应用并重新抓取」（#58）；
       ② 按名称搜索当前选择的新来源候选，点候选填入编号再应用；
       ③ 手动补全缺失字段：选补源 + 搜候选 + 点「应用补全」确认后落库（#67 的候选确认路径）；
       ④ 显示当前已补上的字段及来源（raw_json.filledFrom）。
     抓取字段以新源为准；游玩记录 / 我的评分 / 短评 / 手动改过的字段 / 本地封面由后端保留。 -->
<template>
  <n-card size="small">
    <template #header>
      <div class="src-card-head">
        <span class="i-lucide-database icon-sm text-brand" aria-hidden="true" />
        <span class="work-editor-card-title">数据源</span>
        <span class="text-[11px] text-tertiary">
          当前：{{ currentSourceLabel }} · {{ work?.id || '—' }}
        </span>
      </div>
    </template>

    <div v-if="!meta.stored" class="text-xs text-tertiary">
      作品还没入库 —— 入库后可在这里更换数据源或补全缺失字段。
    </div>

    <div v-else class="src-body">
      <p class="m-0 text-[11px] text-tertiary leading-relaxed">
        改来源或编号后点「应用并重新抓取」：抓取字段以新源为准；游玩记录、我的评分、短评、
        手动改过的字段、本地封面保留。也可以在下面按名称搜索新源候选。
      </p>

      <div class="src-row">
        <SourceSelect
          class="src-select"
          :value="draftSource"
          :disabled="busy"
          aria-label="新的数据源"
          @update:value="(value: string) => draftSource = value as LibrarySource"
        />
        <n-input
          v-model:value="draftWorkId"
          size="small"
          class="src-id-input"
          placeholder="作品编号（如 RJ…… / appid / v17）"
          :disabled="busy"
          @keyup.enter="applyChange"
        />
        <n-button
          size="small"
          type="primary"
          :loading="changing"
          :disabled="busy || !canApply"
          @click="applyChange"
        >
          {{ isSameIdentity ? '重新抓取' : '应用并重新抓取' }}
        </n-button>
      </div>

      <div class="src-row">
        <n-input
          v-model:value="searchKeyword"
          size="small"
          class="src-search-input"
          placeholder="按名称搜索当前选择的数据源"
          :disabled="busy"
          @keyup.enter="searchForChange"
        />
        <n-button
          size="small"
          :loading="searching"
          :disabled="busy || !searchKeyword.trim()"
          @click="searchForChange"
        >
          搜索候选
        </n-button>
      </div>
      <p v-if="searchMessage" class="m-0 text-[11px] text-tertiary">{{ searchMessage }}</p>
      <ul v-if="changeCandidates.length" class="src-candidates">
        <li v-for="item in changeCandidates" :key="item.id">
          <button
            type="button"
            class="src-candidate"
            :disabled="busy"
            @click="openCandidateDetail(item, 'change')"
          >
            <span class="src-cand-name">{{ item.name || item.id }}</span>
            <span class="src-cand-id">{{ item.id }}</span>
            <span class="src-cand-action">详情</span>
          </button>
        </li>
      </ul>

      <!-- 手动补全缺失字段：先给候选 → 用户点「应用补全」确认 -->
      <div class="src-supplement">
        <div class="src-supplement-head">
          <span class="text-xs font-medium text-primary">补全缺失字段</span>
          <span class="text-[11px] text-tertiary">
            只补空值、不覆盖已有内容与用户改过的字段；已补 {{ filledList.length }} 项
          </span>
        </div>
        <div class="src-row">
          <SourceSelect
            class="src-select src-select--small"
            :value="supplementSource"
            :disabled="busy || searchingSupplement"
            aria-label="补源"
            @update:value="(value: string) => supplementSource = value as LibrarySource"
          />
          <n-input
            v-model:value="supplementKeyword"
            size="small"
            class="src-search-input"
            placeholder="搜索补源候选（默认作品名）"
            :disabled="busy || searchingSupplement"
            @keyup.enter="searchSupplements"
          />
          <n-button
            size="small"
            :loading="searchingSupplement"
            :disabled="busy || searchingSupplement || !supplementKeyword.trim() || supplementSource === currentSourceValue"
            @click="searchSupplements"
          >
            搜索补源
          </n-button>
        </div>
        <p v-if="supplementMessage" class="m-0 text-[11px] text-tertiary">{{ supplementMessage }}</p>
        <ul v-if="supplementCandidates.length" class="src-candidates">
          <li v-for="item in supplementCandidates" :key="item.id">
            <button
              type="button"
              class="src-candidate"
              :disabled="busy"
              @click="openCandidateDetail(item, 'supplement')"
            >
              <span class="src-cand-name">{{ item.name || item.id }}</span>
              <span class="src-cand-id">{{ item.id }}</span>
              <span class="src-cand-action">详情 / 补全</span>
            </button>
          </li>
        </ul>
        <ul v-if="filledList.length" class="src-filled">
          <li v-for="row in filledList" :key="row.field">
            <code>{{ row.field }}</code>
            <span>← {{ sourceLabelOf(row.source) }}</span>
          </li>
        </ul>
      </div>
    </div>

    <!-- #73（2026-12-21）：候选详情预览弹窗 —— 确认后才填入编号 / 应用补全。
         补源模式会同时列出「将补上的字段」与「不会覆盖的字段及原因」，避免盲点候选直接改库。 -->
    <n-modal
      v-model:show="detailOpen"
      preset="card"
      :title="detailTitle"
      :style="{ width: 'min(680px, calc(100vw - 48px))' }"
      :mask-closable="true"
    >
      <div class="cand-detail">
        <p v-if="detailLoading" class="m-0 text-xs text-tertiary py-3">读取候选详情中…</p>
        <p v-else-if="detailError" class="cand-detail-error m-0 text-xs">{{ detailError }}</p>
        <template v-else-if="detailWork">
          <div class="cand-detail-head">
            <img
              v-if="detailCoverSrc || detailWork.coverUrl"
              class="cand-detail-cover"
              :src="detailCoverSrc || detailWork.coverUrl"
              alt=""
              referrerpolicy="no-referrer"
            />
            <div class="cand-detail-info">
              <span class="cand-detail-name">{{ detailWork.name || detailItem?.name || detailItem?.id }}</span>
              <span class="cand-detail-meta">
                {{ sourceLabelOf(detailTargetSource) }} · {{ detailWork.id || detailItem?.id }}
                <template v-if="detailWork.maker"> · {{ detailWork.maker }}</template>
                <template v-if="detailWork.releaseDate"> · {{ detailWork.releaseDate }}</template>
                <template v-if="detailWork.workType"> · {{ detailWork.workType }}</template>
              </span>
              <div v-if="detailWork.tags?.length" class="cand-detail-tags">
                <span v-for="tag in detailWork.tags.slice(0, 12)" :key="tag" class="cand-detail-tag">{{ tag }}</span>
              </div>
            </div>
          </div>

          <p class="cand-detail-summary">
            {{ detailWork.summary || '（候选没有简介）' }}
          </p>

          <template v-if="detailMode === 'supplement' && detailPreview">
            <div class="cand-detail-section">
              <span class="cand-detail-section-title">
                将补全的字段（{{ detailPreview.willFill?.length ?? 0 }}）
              </span>
              <ul v-if="detailPreview.willFill?.length" class="cand-detail-field-list">
                <li v-for="field in detailPreview.willFill" :key="field.field">
                  <code>{{ fieldLabel(field.field) }}</code>
                  <span>{{ formatPreviewValue(field) }}</span>
                </li>
              </ul>
              <p v-else class="m-0 text-[11px] text-tertiary">主记录没有需要补的空字段。</p>
            </div>

            <div v-if="detailPreview.skipped?.length" class="cand-detail-section">
              <span class="cand-detail-section-title">
                不会覆盖的字段（{{ detailPreview.skipped.length }}）
              </span>
              <ul class="cand-detail-field-list cand-detail-field-list--skipped">
                <li v-for="field in detailPreview.skipped" :key="field.field">
                  <code>{{ fieldLabel(field.field) }}</code>
                  <span>{{ skippedReason(field.reason) }}</span>
                </li>
              </ul>
            </div>
          </template>
          <p v-else class="m-0 text-[11px] text-tertiary leading-relaxed">
            确认「填入编号」后，还需要点上方「应用并重新抓取」才会换源（会保留游玩记录、我的评分、短评、
            手动改过的字段与本地封面）。
          </p>
        </template>
      </div>
      <template #footer>
        <div class="cand-detail-footer">
          <n-button size="small" @click="detailOpen = false">取消</n-button>
          <n-button
            size="small"
            type="primary"
            :loading="detailApplying"
            :disabled="detailLoading || !!detailError || !detailWork"
            @click="confirmDetail"
          >
            {{ detailMode === 'supplement' ? '应用补全' : '填入编号' }}
          </n-button>
        </div>
      </template>
    </n-modal>
  </n-card>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { NButton, NCard, NInput, NModal } from 'naive-ui'
import SourceSelect from '../ui/SourceSelect.vue'
import { useMetaStore } from '../../stores/metaStore'
import { useLibraryStore } from '../../stores/libraryStore'
import { libraryApi, type LibrarySource, type SupplementPreview, type SupplementPreviewField } from '../../services/libraryService'
import { metaApi, type SourceMatchItem, type WorkMeta } from '../../services/metaService'
import { settingsApi } from '../../services/settingsService'
import { LIBRARY_SOURCE_VALUES, sourceLabelOf } from '../../services/sources'
import { toastError, toastSuccess } from '../../utils/toast'

const meta = useMetaStore()
const library = useLibraryStore()

const work = computed(() => meta.work)
const currentSourceValue = computed<LibrarySource>(() => (meta.source as LibrarySource) || 'dlsite')
const currentSourceLabel = computed(() => sourceLabelOf(currentSourceValue.value))

const draftSource = ref<LibrarySource>(currentSourceValue.value)
const draftWorkId = ref('')
const searchKeyword = ref('')
const searchMessage = ref('')
const changeCandidates = ref<SourceMatchItem[]>([])

const supplementSource = ref<LibrarySource>(
  LIBRARY_SOURCE_VALUES.find((item) => item !== currentSourceValue.value) ?? 'steam',
)
const supplementKeyword = ref('')
const supplementMessage = ref('')
const supplementCandidates = ref<SourceMatchItem[]>([])

const changing = ref(false)
const searching = ref(false)
const searchingSupplement = ref(false)
const supplementApplying = ref(false)

// ===== #73 候选详情预览（2026-12-21）=====
const detailOpen = ref(false)
const detailLoading = ref(false)
const detailApplying = ref(false)
const detailMode = ref<'change' | 'supplement'>('supplement')
const detailItem = ref<SourceMatchItem | null>(null)
const detailTargetSource = ref<LibrarySource>('steam')
const detailWork = ref<WorkMeta | null>(null)
/** 候选详情封面：优先用后端 cache/ 缓存转出的 data URL（与作品页同一条链路），失败再退回直链 */
const detailCoverSrc = ref('')
const detailPreview = ref<SupplementPreview | null>(null)
const detailError = ref('')
let detailToken = 0

const detailTitle = computed(() =>
  detailMode.value === 'supplement' ? '补源候选详情' : '候选详情',
)

const busy = computed(
  () =>
    changing.value ||
    searching.value ||
    searchingSupplement.value ||
    supplementApplying.value ||
    detailApplying.value,
)
const canApply = computed(() => draftWorkId.value.trim() !== '')
const isSameIdentity = computed(
  () =>
    draftSource.value === currentSourceValue.value &&
    draftWorkId.value.trim().toUpperCase() === (work.value?.id ?? '').toUpperCase(),
)

/** 已由其他来源补上的字段（raw_json.filledFrom） */
const filledList = computed<Array<{ field: string; source: string }>>(() => {
  const raw = meta.work as Record<string, unknown> | null
  const value = raw?.filledFrom
  if (!value || typeof value !== 'object' || Array.isArray(value)) return []
  return Object.entries(value as Record<string, unknown>)
    .filter((entry): entry is [string, string] => typeof entry[1] === 'string' && entry[1].trim() !== '')
    .map(([field, source]) => ({ field, source: source.trim() }))
})

watch(
  () => [meta.work?.id, meta.source] as const,
  () => {
    draftSource.value = currentSourceValue.value
    draftWorkId.value = work.value?.id ?? ''
    searchKeyword.value = work.value?.name ?? ''
    supplementKeyword.value = work.value?.name ?? ''
    changeCandidates.value = []
    supplementCandidates.value = []
    searchMessage.value = ''
    supplementMessage.value = ''
    if (supplementSource.value === currentSourceValue.value) {
      supplementSource.value =
        LIBRARY_SOURCE_VALUES.find((item) => item !== currentSourceValue.value) ?? 'steam'
    }
  },
  { immediate: true },
)

onMounted(async () => {
  try {
    const rows = await settingsApi.getSourceSettings()
    const candidate = rows.find(
      (row) => row.enabled && row.supplement && row.id !== currentSourceValue.value,
    )
    if (candidate && LIBRARY_SOURCE_VALUES.includes(candidate.id as LibrarySource)) {
      supplementSource.value = candidate.id as LibrarySource
    }
  } catch {
    // 读不到设置时沿用默认补源
  }
})

async function applyChange() {
  const current = work.value
  if (!current || changing.value || !canApply.value) return
  const oldSource = currentSourceValue.value
  const oldId = current.id
  const newSource = draftSource.value
  const newId = draftWorkId.value.trim()
  changing.value = true
  try {
    if (isSameIdentity.value) {
      await meta.loadById(oldId, true, oldSource)
      toastSuccess('已重新抓取元数据', { description: oldId })
      return
    }
    await libraryApi.changeSource(oldSource, oldId, newSource, newId)
    await meta.loadById(newId, false, newSource)
    void library.refresh()
    toastSuccess('数据源已更换并重新抓取', {
      description: `${sourceLabelOf(newSource)} · ${newId}`,
    })
  } catch (err) {
    toastError('更换数据源失败', {
      description: err instanceof Error ? err.message : String(err),
    })
  } finally {
    changing.value = false
  }
}

async function searchForChange() {
  if (searching.value) return
  const keyword = searchKeyword.value.trim()
  if (!keyword) return
  searching.value = true
  searchMessage.value = ''
  changeCandidates.value = []
  try {
    const resp = await metaApi.searchSource(draftSource.value, keyword, 1)
    changeCandidates.value = resp.results ?? []
    searchMessage.value = changeCandidates.value.length
      ? `${sourceLabelOf(draftSource.value)}：找到 ${changeCandidates.value.length} 个候选`
      : '没有搜索到结果'
  } catch (err) {
    searchMessage.value = `搜索失败：${err instanceof Error ? err.message : String(err)}`
  } finally {
    searching.value = false
  }
}

function pickCandidate(item: SourceMatchItem) {
  draftWorkId.value = item.id
  changeCandidates.value = []
  searchMessage.value = `已填入「${item.name || item.id}」，点「应用并重新抓取」生效`
}

async function searchSupplements() {
  if (searchingSupplement.value) return
  const keyword = supplementKeyword.value.trim()
  if (!keyword) return
  searchingSupplement.value = true
  supplementMessage.value = ''
  supplementCandidates.value = []
  try {
    const resp = await metaApi.searchSource(supplementSource.value, keyword, 1)
    supplementCandidates.value = resp.results ?? []
    supplementMessage.value = supplementCandidates.value.length
      ? `${sourceLabelOf(supplementSource.value)}：找到 ${supplementCandidates.value.length} 个候选，点一个确认应用`
      : '没有搜索到结果'
  } catch (err) {
    supplementMessage.value = `搜索失败：${err instanceof Error ? err.message : String(err)}`
  } finally {
    searchingSupplement.value = false
  }
}

/**
 * 打开候选详情预览（#73）：换源候选按编号抓一份详情；补源候选走 PreviewSupplement，
 * 一次拿到候选详情 + 将补上的字段 + 不会覆盖的字段。只读，不改库、不改草稿。
 */
async function openCandidateDetail(item: SourceMatchItem, mode: 'change' | 'supplement') {
  const current = work.value
  if (!current) return
  const token = ++detailToken
  detailMode.value = mode
  detailItem.value = item
  detailTargetSource.value = mode === 'supplement' ? supplementSource.value : draftSource.value
  detailWork.value = null
  detailCoverSrc.value = ''
  detailPreview.value = null
  detailError.value = ''
  detailOpen.value = true
  detailLoading.value = true
  try {
    if (mode === 'supplement') {
      const preview = await libraryApi.previewSupplement({
        workId: current.id,
        source: currentSourceValue.value,
        supplementSource: detailTargetSource.value,
        supplementWorkId: item.id,
      })
      if (token !== detailToken) return
      detailPreview.value = preview
      detailWork.value = (preview.work as WorkMeta) ?? null
    } else {
      const detail = await libraryApi.fetch(item.name || item.id, item.id, false, detailTargetSource.value)
      if (token !== detailToken) return
      detailWork.value = detail
    }
    if (detailWork.value) {
      void loadDetailCover(
        token,
        detailTargetSource.value,
        detailWork.value.id || item.id,
        detailWork.value.coverUrl,
      )
    }
  } catch (err) {
    if (token !== detailToken) return
    detailError.value = `读取候选详情失败：${err instanceof Error ? err.message : String(err)}`
  } finally {
    if (token === detailToken) detailLoading.value = false
  }
}

async function loadDetailCover(token: number, source: LibrarySource, workId: string, coverUrl?: string) {
  const url = (coverUrl ?? '').trim()
  if (!url || !workId) return
  try {
    const data = await metaApi.cacheCover(workId, url, source)
    if (token === detailToken && data) detailCoverSrc.value = data
  } catch {
    // 缓存失败就保持直链兜底
  }
}

/** 预览弹窗底部主按钮：换源候选只是填入编号；补源候选直接应用补全（只补空值）。 */
async function confirmDetail() {
  const item = detailItem.value
  if (!item || detailLoading.value || detailError.value || !detailWork.value) return
  if (detailMode.value === 'change') {
    pickCandidate(item)
    detailOpen.value = false
    return
  }
  if (detailApplying.value || supplementApplying.value) return
  detailApplying.value = true
  try {
    await applyCandidate(item, detailTargetSource.value)
  } finally {
    detailApplying.value = false
  }
}

async function applyCandidate(item: SourceMatchItem, targetSource: LibrarySource = supplementSource.value) {
  const current = work.value
  if (!current || supplementApplying.value) return
  supplementApplying.value = true
  try {
    await libraryApi.applySupplement({
      workId: current.id,
      source: currentSourceValue.value,
      supplementSource: targetSource,
      supplementWorkId: item.id,
    })
    await meta.loadById(current.id, false, currentSourceValue.value)
    supplementCandidates.value = []
    supplementMessage.value = '已应用补全（只补空字段）'
    detailOpen.value = false
    toastSuccess('已应用补全', {
      description: `${sourceLabelOf(targetSource)} · ${item.name || item.id}`,
    })
  } catch (err) {
    toastError('应用补全失败', {
      description: err instanceof Error ? err.message : String(err),
    })
  } finally {
    supplementApplying.value = false
  }
}

// ===== 预览字段的中文标签与展示格式（#73）=====
const FIELD_LABELS: Record<string, string> = {
  name: '标题',
  maker: '社团 / 开发商',
  makerId: '厂商编号',
  series: '系列',
  seriesId: '系列编号',
  workType: '作品形式',
  ageRating: '年龄分级',
  releaseDate: '发售日',
  price: '价格',
  currency: '货币',
  coverUrl: '封面图',
  summary: '简介',
  tags: '标签',
  previewImages: '预览图',
  outline: '作品信息表',
  webRating: '网上评分',
  vndb: 'VNDB 数据',
  vndbReleases: '发行版本',
  vndbCharacters: '出场角色',
  hikarinagi: 'Hikarinagi 数据',
  hikarinagiCharacters: '出场角色',
  hikarinagiStaff: '制作人员',
  hikarinagiRelations: '关联作品',
  hikarinagiDevelopers: '开发商',
  hikarinagiProducers: '发行商',
}

function fieldLabel(field: string): string {
  return FIELD_LABELS[field] ?? field
}

function skippedReason(reason?: string): string {
  if (reason === 'userEdited') return '用户手动改过，不覆盖'
  if (reason === 'exists') return '主记录已有值，不覆盖'
  return '不补'
}

function formatPreviewValue(field: SupplementPreviewField): string {
  const value = field.value
  if (field.field === 'webRating') {
    return `${value} 分${field.count ? `（${field.count} 人评价）` : ''}`
  }
  if (Array.isArray(value)) {
    const strings = value.filter((item): item is string => typeof item === 'string')
    if (strings.length === value.length) {
      const text = strings.join('、')
      return text.length > 180 ? `${text.slice(0, 180)}…` : text
    }
    return `共 ${value.length} 项`
  }
  if (value && typeof value === 'object') return '已抓取（结构化数据）'
  const text = String(value ?? '')
  return text.length > 180 ? `${text.slice(0, 180)}…` : text
}
</script>

<style scoped>
.src-card-head {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.src-body {
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-width: 0;
}

.src-row {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.src-select {
  width: 150px;
}

.src-select--small {
  width: 130px;
}

.src-id-input {
  flex: 1 1 180px;
  min-width: 160px;
}

.src-search-input {
  flex: 1 1 200px;
  min-width: 160px;
}

.src-candidates {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 4px;
  max-height: 220px;
  overflow-y: auto;
}

.src-candidate {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  text-align: left;
  padding: 6px 8px;
  border: 1px solid var(--color-border-light);
  border-radius: 8px;
  background: var(--color-bg-tertiary);
  color: var(--color-text-primary);
  font-size: 12px;
  cursor: pointer;
}

.src-candidate:hover {
  border-color: var(--color-brand);
}

.src-candidate:disabled {
  opacity: 0.6;
  cursor: default;
}

.src-cand-name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.src-cand-id {
  flex-shrink: 0;
  font-size: 11px;
  color: var(--color-text-tertiary);
  font-family: monospace;
}

.src-cand-action {
  flex-shrink: 0;
  font-size: 11px;
  color: var(--color-brand);
}

/* ===== 候选详情预览弹窗（#73）===== */
.cand-detail {
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-width: 0;
}

.cand-detail-error {
  color: var(--color-danger);
}

.cand-detail-head {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  min-width: 0;
}

.cand-detail-cover {
  width: 84px;
  height: 112px;
  object-fit: cover;
  border-radius: 10px;
  flex-shrink: 0;
  background: var(--color-bg-tertiary);
}

.cand-detail-info {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}

.cand-detail-name {
  font-size: 15px;
  font-weight: 600;
  color: var(--color-text-primary);
  line-height: 1.4;
  word-break: break-word;
}

.cand-detail-meta {
  font-size: 12px;
  color: var(--color-text-secondary);
  line-height: 1.5;
}

.cand-detail-tags {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}

.cand-detail-tag {
  padding: 0 7px;
  border-radius: 999px;
  background: var(--color-bg-tertiary);
  color: var(--color-text-secondary);
  font-size: 11px;
  line-height: 20px;
}

.cand-detail-summary {
  margin: 0;
  font-size: 12px;
  line-height: 1.7;
  color: var(--color-text-secondary);
  white-space: pre-wrap;
  word-break: break-word;
  max-height: 140px;
  overflow-y: auto;
  scrollbar-width: thin;
}

.cand-detail-section {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
}

.cand-detail-section-title {
  font-size: 12px;
  font-weight: 600;
  color: var(--color-text-primary);
}

.cand-detail-field-list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 4px;
  max-height: 160px;
  overflow-y: auto;
  scrollbar-width: thin;
}

.cand-detail-field-list li {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 5px 8px;
  border-radius: 8px;
  background: var(--color-bg-secondary);
  font-size: 12px;
  color: var(--color-text-secondary);
  line-height: 1.5;
}

.cand-detail-field-list code {
  flex-shrink: 0;
  min-width: 84px;
  font-size: 11px;
  color: var(--color-text-primary);
  background: transparent;
}

.cand-detail-field-list--skipped li {
  opacity: 0.8;
}

.cand-detail-footer {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}

.src-supplement {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding-top: 10px;
  border-top: 1px solid var(--color-border-light);
}

.src-supplement-head {
  display: flex;
  align-items: baseline;
  gap: 8px;
  flex-wrap: wrap;
}

.src-filled {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-wrap: wrap;
  gap: 4px 12px;
  font-size: 11px;
  color: var(--color-text-tertiary);
}
</style>
