<!-- frontend/src/components/works/WorkImageCropModal.vue
     作品图像裁剪弹窗（2026-12-19 用户需求③「hero裁剪功能 添加 对现有hero或cover进行裁剪」）。

     三个入口共用这一个弹窗：
       · /works hero 右键菜单「裁剪 hero 图像」；
       · /works 编辑 tab 封面 / hero 两行的「裁剪」按钮；
       · 游戏库封面右键菜单「裁剪封面」。
     裁剪交互用 vue-advanced-cropper 2.8.9（Vue 3 无头组件，MIT，无 UI 库依赖）：
       · 封面固定 2:3（与游戏库卡片 / hero 右侧封面的显示比例一致）；
       · hero 默认自由裁剪，可选 16:9 / 2:1 / 3:1 快捷比例；
       · 确认时把 getResult().canvas 导出成 data URL（优先 WebP 质量 0.9，内核不支持时
         浏览器会自动回落 PNG），交给父组件调 meta.setWorkImageData 落盘；
         后端负责把当前原图备份成 covers/*.orig 并把新图写入规范文件名。
     弹窗外壳、按钮、下拉全部用 naive-ui，外观跟现有主题走。 -->
<template>
  <n-modal
    :show="show"
    preset="card"
    :title="title"
    :mask-closable="false"
    :style="{ width: kind === 'cover' ? 'min(560px, 94vw)' : 'min(860px, 94vw)' }"
    :mask-style="{ backdropFilter: 'blur(8px)' }"
    @update:show="(value: boolean) => emit('update:show', value)"
  >
    <div class="crop-body">
      <div class="crop-toolbar">
        <div class="crop-controls">
          <!-- 裁剪源（2026-12-19 用户「使用原图裁剪功能 没有在前端看到接口」）：
               显式提供「原图 / 当前图」二选一。有 .orig 备份时默认选原图（多次裁剪也始终
               从裁剪前原图开始）；还没有备份时「原图」置灰，首次裁剪保存后自动备份。 -->
          <div class="crop-control">
            <span class="crop-control-label">裁剪源</span>
            <SegmentedControl
              :model-value="sourceMode"
              :options="sourceOptions"
              aria-label="裁剪源"
              size="medium"
              :disabled="saving"
              @update:model-value="setSourceMode"
            />
          </div>
          <div v-if="kind === 'hero'" class="crop-control">
            <span class="crop-control-label">比例</span>
            <AppSelect
              v-model:value="ratioKey"
              size="small"
              class="w-[124px]"
              :options="ratioOptions"
              :disabled="saving"
            />
          </div>
        </div>
        <p class="crop-hint">
          <template v-if="usingOriginal">
            <span class="crop-original-tag">
              <span class="i-lucide-history icon-xs" aria-hidden="true" />
              使用原图裁剪
            </span>
            当前裁的是裁剪前的原图备份（.orig）；可切换到「当前图」。
          </template>
          <template v-else-if="hasOriginal">
            当前裁的是当前显示图（可能是上次裁剪结果）；选「原图」可回到裁剪前版本重裁。
            <template v-if="kind === 'cover'">封面固定为 2:3 比例。</template>
          </template>
          <template v-else>
            尚无原图备份：首次裁剪保存后会自动备份原图（covers/*.orig），之后可切回「原图」重裁。
            <template v-if="kind === 'cover'">封面固定为 2:3 比例。</template>
          </template>
        </p>
      </div>

      <div class="crop-stage" :class="{ 'crop-stage--cover': kind === 'cover' }">
        <Cropper
          v-if="activeSrc"
          :key="`${openKey}:${ratioKey}:${sourceMode}`"
          ref="cropperRef"
          class="crop-canvas"
          :src="activeSrc"
          :stencil-props="stencilProps"
          :canvas="canvasOptions"
          :debounce="120"
          :transitions="false"
          :auto-zoom="true"
          @ready="ready = true"
          @error="onError"
          @change="onChange"
        />
        <div v-if="error" class="crop-state">
          <span class="i-lucide-image-off icon-lg text-tertiary" aria-hidden="true" />
          <p class="m-0 text-xs text-tertiary">{{ error }}</p>
        </div>
        <div v-else-if="!ready" class="crop-state">
          <span class="i-lucide-loader-circle icon-md crop-spin text-tertiary" aria-hidden="true" />
          <p class="m-0 text-xs text-tertiary">正在载入图片…</p>
        </div>
      </div>

      <div class="crop-foot">
        <span v-if="resultSize" class="crop-size text-[11px] text-tertiary tabular-nums">
          裁剪结果约 {{ resultSize.width }} × {{ resultSize.height }} px
        </span>
        <span v-else class="crop-size" />
        <div class="flex items-center gap-2">
          <n-button size="small" :disabled="saving" @click="emit('update:show', false)">取消</n-button>
          <n-button
            size="small"
            type="primary"
            :loading="saving"
            :disabled="saving || !ready || Boolean(error)"
            @click="confirmCrop"
          >
            保存裁剪
          </n-button>
        </div>
      </div>
    </div>
  </n-modal>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { NButton, NModal } from 'naive-ui'
import AppSelect from '../ui/AppSelect.vue'
import { Cropper } from 'vue-advanced-cropper'
import 'vue-advanced-cropper/dist/style.css'
import { toastError } from '../../utils/toast'
import SegmentedControl from '../ui/SegmentedControl.vue'

const props = withDefaults(
  defineProps<{
    show?: boolean
    /** 要裁剪的是封面还是 hero 大图 */
    kind?: 'cover' | 'hero'
    /** 当前图（data URL；没有图时按钮本身应禁用） */
    src?: string
    /** 裁剪前原图备份（.orig 的 data URL；空串 = 还没有备份，弹窗里「原图」选项置灰） */
    originalSrc?: string
    /** 正在写库（保存按钮转圈并禁用） */
    saving?: boolean
  }>(),
  { show: false, kind: 'cover', src: '', originalSrc: '', saving: false },
)

const emit = defineEmits<{
  'update:show': [value: boolean]
  /** 裁剪后的 data URL（webp 优先；不支持时是 png） */
  confirm: [dataUrl: string]
}>()

/** 裁剪比例：封面固定 2:3；hero 可选自由 / 16:9 / 2:1 / 3:1 */
type RatioKey = 'free' | '16:9' | '2:1' | '3:1'
const ratioKey = ref<RatioKey>('free')
const ratioOptions: Array<{ label: string; value: RatioKey }> = [
  { label: '自由裁剪', value: 'free' },
  { label: '16 : 9', value: '16:9' },
  { label: '2 : 1', value: '2:1' },
  { label: '3 : 1', value: '3:1' },
]
const RATIO_VALUES: Record<Exclude<RatioKey, 'free'>, number> = {
  '16:9': 16 / 9,
  '2:1': 2,
  '3:1': 3,
}

const title = computed(() => (props.kind === 'cover' ? '裁剪封面' : '裁剪 hero 图像'))

/* ===== 裁剪源：原图（.orig 备份）/ 当前图（显式接口，2026-12-19 用户要求）===== */
type SourceMode = 'original' | 'current'
const sourceMode = ref<SourceMode>('current')
const hasOriginal = computed(() => Boolean(props.originalSrc))
const usingOriginal = computed(() => sourceMode.value === 'original' && hasOriginal.value)
/** 当前实际交给 Cropper 的图：选了原图且有备份就用原图，否则用当前图 */
const activeSrc = computed(() => (usingOriginal.value ? props.originalSrc : props.src))
const sourceOptions = computed<
  Array<{ value: SourceMode; label: string; icon?: string; disabled?: boolean }>
>(() => [
  {
    value: 'original',
    label: '原图',
    icon: 'i-lucide-history',
    disabled: !hasOriginal.value,
  },
  { value: 'current', label: '当前图', icon: 'i-lucide-image' },
])

function setSourceMode(value: string | number | boolean) {
  sourceMode.value = value === 'original' ? 'original' : 'current'
}

const stencilProps = computed<{ aspectRatio?: number }>(() => {
  if (props.kind === 'cover') return { aspectRatio: 2 / 3 }
  if (ratioKey.value === 'free') return {}
  return { aspectRatio: RATIO_VALUES[ratioKey.value] }
})

/** 输出画布上限：4K 以内，避免超大原图导出的 data URL 超过后端 16MB 上限 */
const canvasOptions = { maxWidth: 4096, maxHeight: 4096, maxArea: 4096 * 4096 }

const cropperRef = ref<InstanceType<typeof Cropper> | null>(null)
const ready = ref(false)
const error = ref('')
const resultSize = ref<{ width: number; height: number } | null>(null)
/** 每次打开 / 换比例都让 Cropper 重新挂载（重置选区并重新触发 ready） */
const openKey = ref(0)

watch(
  () => props.show,
  (visible) => {
    if (!visible) return
    ready.value = false
    error.value = ''
    resultSize.value = null
    ratioKey.value = 'free'
    // 有原图备份时默认用原图裁剪（多次裁剪也从原图开始），没有就只能是当前图
    sourceMode.value = hasOriginal.value ? 'original' : 'current'
    openKey.value += 1
  },
)

// 打开期间换了图（或换作品 / 原图备份有了变化）也要重新载入
watch(
  () => [props.src, props.originalSrc] as const,
  () => {
    if (!props.show) return
    if (sourceMode.value === 'original' && !hasOriginal.value) sourceMode.value = 'current'
    ready.value = false
    error.value = ''
    resultSize.value = null
    openKey.value += 1
  },
)

// 比例 / 裁剪源变化会让 Cropper 重新挂载（key 里带 ratioKey + sourceMode），这里重置 ready / 尺寸
watch([ratioKey, sourceMode], () => {
  ready.value = false
  error.value = ''
  resultSize.value = null
})

function onError() {
  ready.value = false
  error.value = '图片加载失败，无法裁剪（可能是外部图片不可读取）'
}

function onChange(payload: {
  coordinates?: { width: number; height: number } | null
  canvas?: HTMLCanvasElement | null
}) {
  const size = payload.coordinates ?? payload.canvas
  if (!size) return
  resultSize.value = {
    width: Math.max(1, Math.round(size.width)),
    height: Math.max(1, Math.round(size.height)),
  }
}

function confirmCrop() {
  if (props.saving || !ready.value || error.value) return
  let canvas: HTMLCanvasElement | null = null
  try {
    const result = cropperRef.value?.getResult()
    canvas = result?.canvas ?? null
  } catch {
    canvas = null
  }
  if (!canvas) {
    toastError('裁剪失败', { description: '没有拿到裁剪画布，请重试' })
    return
  }
  let dataUrl = ''
  try {
    // 优先 WebP（体积小，项目口径「所有图片尽量改为 webp」）；内核不支持时浏览器回落 PNG
    dataUrl = canvas.toDataURL('image/webp', 0.9)
    if (!dataUrl.startsWith('data:image/')) dataUrl = canvas.toDataURL('image/png')
  } catch (err) {
    toastError('导出裁剪结果失败', { description: err instanceof Error ? err.message : String(err) })
    return
  }
  emit('confirm', dataUrl)
}
</script>

<style scoped>
.crop-body {
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-width: 0;
}

.crop-toolbar {
  display: flex;
  flex-direction: column;
  align-items: stretch;
  gap: 8px;
}

.crop-controls {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 10px 16px;
}

.crop-control {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.crop-control-label {
  font-size: 12px;
  color: var(--color-text-tertiary);
  white-space: nowrap;
}

.crop-hint {
  margin: 0;
  min-width: 0;
  font-size: 12px;
  line-height: 1.5;
  color: var(--color-text-tertiary);
}

.crop-original-tag {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  margin-right: 6px;
  padding: 1px 7px;
  border-radius: 999px;
  background: color-mix(in srgb, var(--color-primary) 14%, transparent);
  color: var(--color-primary);
  font-size: 11px;
  font-weight: 500;
  vertical-align: middle;
}

/* 裁剪舞台：桌面端给一个稳定的高度（视口矮时自动缩），内部是深色底以便看清选区边缘。
   Cropper 需要父容器有明确尺寸，否则会试图铺满一切（官方文档提示）。 */
.crop-stage {
  position: relative;
  width: 100%;
  height: clamp(260px, 46vh, 520px);
  overflow: hidden;
  border-radius: 10px;
  background: #0d0f13;
}

.crop-stage--cover {
  height: clamp(260px, 52vh, 560px);
}

.crop-canvas {
  width: 100%;
  height: 100%;
}

.crop-state {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  background: color-mix(in srgb, #0d0f13 86%, transparent);
  pointer-events: none;
}

.crop-spin {
  animation: crop-spin 0.9s linear infinite;
}

@keyframes crop-spin {
  to {
    transform: rotate(360deg);
  }
}

.crop-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.crop-size {
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

@media (prefers-reduced-motion: reduce) {
  .crop-spin {
    animation: none;
  }
}
</style>
