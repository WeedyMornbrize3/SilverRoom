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
          <button type="button" class="src-candidate" :disabled="busy" @click="pickCandidate(item)">
            <span class="src-cand-name">{{ item.name || item.id }}</span>
            <span class="src-cand-id">{{ item.id }}</span>
            <span class="src-cand-action">填入编号</span>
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
            <button type="button" class="src-candidate" :disabled="busy" @click="applyCandidate(item)">
              <span class="src-cand-name">{{ item.name || item.id }}</span>
              <span class="src-cand-id">{{ item.id }}</span>
              <span class="src-cand-action">应用补全</span>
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
  </n-card>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { NButton, NCard, NInput } from 'naive-ui'
import SourceSelect from '../ui/SourceSelect.vue'
import { useMetaStore } from '../../stores/metaStore'
import { useLibraryStore } from '../../stores/libraryStore'
import { libraryApi, type LibrarySource } from '../../services/libraryService'
import { metaApi, type SourceMatchItem } from '../../services/metaService'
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

const busy = computed(
  () => changing.value || searching.value || searchingSupplement.value || supplementApplying.value,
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

async function applyCandidate(item: SourceMatchItem) {
  const current = work.value
  if (!current || supplementApplying.value) return
  supplementApplying.value = true
  try {
    await libraryApi.applySupplement({
      workId: current.id,
      source: currentSourceValue.value,
      supplementSource: supplementSource.value,
      supplementWorkId: item.id,
    })
    await meta.loadById(current.id, false, currentSourceValue.value)
    supplementCandidates.value = []
    supplementMessage.value = '已应用补全（只补空字段）'
    toastSuccess('已应用补全', {
      description: `${sourceLabelOf(supplementSource.value)} · ${item.name || item.id}`,
    })
  } catch (err) {
    toastError('应用补全失败', {
      description: err instanceof Error ? err.message : String(err),
    })
  } finally {
    supplementApplying.value = false
  }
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
