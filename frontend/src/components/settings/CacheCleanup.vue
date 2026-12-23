<!-- frontend/src/components/settings/CacheCleanup.vue
     设置页「清理缓存」控件：onMounted 统计 cache/ 占用，清理（只删 cache/ 内文件，covers/ 不动）后重扫。
     结果用一行小字反馈，4 秒后消失；关联：frontend/src/components/settings/SettingsItem.vue（默认插槽）、frontend/src/services/metaService.ts。 -->
<template>
  <div class="flex flex-col items-end gap-1">
    <div class="flex items-center gap-3">
      <!-- 占用：进页面时统计一次；hover 显示缓存目录绝对路径，省得用户去猜在哪 -->
      <span class="cache-size" :title="cache.dir ? `缓存目录：${cache.dir}` : undefined">
        {{ sizeText }}
      </span>

      <n-button
        size="small"
        quaternary
        type="error"
        :disabled="!canClear"
        :loading="busy"
        :aria-label="busy ? '正在清理缓存' : '清理缓存'"
        @click="clearCache"
      >
        <template #icon>
          <span class="i-lucide-trash-2 icon-xs" aria-hidden="true" />
        </template>
        {{ busy ? '清理中…' : '清理缓存' }}
      </n-button>
    </div>

    <!-- 一次性反馈：4 秒后自己消失，不占常驻空间 -->
    <span v-if="note" class="cache-note" :class="noteTone === 'error' ? 'is-error' : 'is-success'">
      {{ note }}
    </span>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { NButton } from 'naive-ui'
import { metaApi, type CacheInfo } from '../../services/metaService'
import { formatBytes, toMessage } from '../../utils/metaFormat'

const cache = ref<CacheInfo>({ dir: '', files: 0, bytes: 0 })
/** 首次/重新统计中（按钮要禁用，避免拿旧数字点下去） */
const loading = ref(false)
/** 正在删除 */
const busy = ref(false)
const note = ref('')
const noteTone = ref<'success' | 'error'>('success')
let noteTimer: ReturnType<typeof setTimeout> | undefined

const sizeText = computed(() => {
  if (loading.value) return '统计中…'
  if (cache.value.files === 0) return '当前无缓存'
  return `占用 ${formatBytes(cache.value.bytes)}（${cache.value.files} 个文件）`
})

/** 没有缓存、正在统计、正在删除时都不能点 */
const canClear = computed(() => !loading.value && !busy.value && cache.value.files > 0)

function flashNote(text: string, tone: 'success' | 'error' = 'success') {
  note.value = text
  noteTone.value = tone
  if (noteTimer) clearTimeout(noteTimer)
  noteTimer = setTimeout(() => {
    note.value = ''
  }, 4000)
}

/** 读一次真实占用（进页面、删完之后各调一次） */
async function refresh() {
  loading.value = true
  try {
    cache.value = await metaApi.cacheInfo()
  } catch (err) {
    flashNote(toMessage(err), 'error')
  } finally {
    loading.value = false
  }
}

async function clearCache() {
  if (!canClear.value) return
  busy.value = true
  try {
    const result = await metaApi.clearCache()
    if (result.files > 0) {
      flashNote(`已清理 ${formatBytes(result.bytes)}（${result.files} 个文件）`)
    } else {
      flashNote('缓存已经是空的')
    }
    // 以重新统计的结果为准：有文件删不掉时（rest > 0）用户能立刻看到还剩多少
    await refresh()
  } catch (err) {
    flashNote(toMessage(err), 'error')
  } finally {
    busy.value = false
  }
}

onMounted(refresh)
onBeforeUnmount(() => {
  if (noteTimer) clearTimeout(noteTimer)
})
</script>

<style scoped>
/* 占用文案：小字、等宽数字（跳动时不抖宽度） */
.cache-size {
  font-size: 12px;
  line-height: 1;
  color: var(--color-text-tertiary);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

/* 清理按钮：与项目里其他破坏性按钮同一套颜色语言 ——
   透明底 + danger 红描边红图标 → hover 填红 + 随主题翻转的深色文字（--color-text-on-danger）。
   形状（圆角/内边距/字号）跟设置页里的紧凑控件一致，不用 btn-brand（那是 35.2px 的大按钮）。 */
/* 结果反馈：成功用 success、失败用 danger，都是 token 色 */
.cache-note {
  font-size: 11px;
  line-height: 1.2;
}

.cache-note.is-success {
  color: var(--color-success);
}

.cache-note.is-error {
  color: var(--color-danger);
}
</style>
