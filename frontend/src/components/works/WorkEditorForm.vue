<!-- frontend/src/components/works/WorkEditorForm.vue
     作品详情页「编辑」页里的元数据表单（2026-11-24 用户要求：
     「编辑界面中所有数据库数据都可以改变」「日期选择等信息可以用组件中的日历等组件修改」）。
     覆盖 library_works 里所有**人可读**的元数据字段：名称 / 社团 / 系列 / 形式 / 年龄 /
     文件格式 / 容量 / 发售日 / 价格与有效期 / 评分 / 简介 / 链接 / 封面 URL / Outline。
     预览图、Steam 平台原始数据、抓取时间属于抓取产物，不在这里改（改了也没有意义）。

     交互约定：
       - 表单先攒在本地 draft 里，点「保存」才写库（与标签编辑同一套口径），另有「还原」；
       - 日期用 n-date-picker（带日历），保存统一成 yyyy-MM-dd；原来不是标准日期的
         旧值不会被吞掉 —— 不动它就不提交这个字段，避免一次无关编辑把日期改坏；
       - 只提交**改过的字段**（打补丁），空值 = 清空这一项（后端会连 raw_json 一起清）。
     请求在 stores/metaStore.ts 的 saveMeta()，本组件只管长相与草稿。 -->
<template>
  <div class="flex flex-col gap-4">
    <n-card size="small" class="work-editor-bar-card">
      <div class="work-editor-bar">
        <span class="i-lucide-square-pen icon-sm text-brand" aria-hidden="true" />
        <h3 class="m-0 text-sm font-medium text-primary">元数据</h3>
        <span class="text-xs text-tertiary">
          {{ dirty ? '有未保存的改动' : '改完点右侧「保存」写回数据库' }}
        </span>

        <div class="ml-auto flex items-center gap-2">
          <n-button size="tiny" :disabled="!canEdit || !dirty || meta.metaSaving" @click="resetDraft">
            还原
          </n-button>
          <n-button
            size="tiny"
            type="primary"
            :disabled="!canEdit || !dirty || meta.metaSaving"
            :loading="meta.metaSaving"
            @click="save"
          >
            <template #icon>
              <span class="i-lucide-save icon-xs" aria-hidden="true" />
            </template>
            保存
          </n-button>
        </div>
      </div>

      <p v-if="!canEdit" class="m-0 mt-3 text-xs text-tertiary">
        作品还没入库 —— 先点顶部动作栏的「入库」，之后才能编辑并保存元数据。
      </p>
      <p v-else class="m-0 mt-3 text-[11px] text-tertiary">
        编号 <code class="font-mono">{{ work.id }}</code> 是库记录的定位键，不可修改；
        预览图、Steam 平台原始数据属于抓取产物，不在这里编辑。
      </p>
    </n-card>

    <template v-if="canEdit">
      <n-card size="small">
        <template #header>
          <span class="work-editor-card-title">基本信息</span>
        </template>
        <div class="grid grid-cols-1 md:grid-cols-2 gap-x-4 gap-y-3">
        <label class="work-field md:col-span-2">
          <span class="work-field-label">名称 <span class="text-danger">*</span></span>
          <n-input v-model:value="draft.name" size="small" placeholder="作品名称" />
        </label>

        <label class="work-field">
          <span class="work-field-label">社团 / 开发商</span>
          <n-input v-model:value="draft.maker" size="small" placeholder="社团名 / 开发商" />
        </label>
        <label class="work-field">
          <span class="work-field-label">社团编号</span>
          <n-input v-model:value="draft.makerId" size="small" placeholder="如 RG51931" />
        </label>

        <label class="work-field">
          <span class="work-field-label">系列</span>
          <n-input v-model:value="draft.series" size="small" placeholder="系列名" />
        </label>
        <label class="work-field">
          <span class="work-field-label">系列编号</span>
          <n-input v-model:value="draft.seriesId" size="small" placeholder="如 SRI0000043774" />
        </label>

        <label class="work-field">
          <span class="work-field-label">作品形式</span>
          <n-input v-model:value="draft.workType" size="small" placeholder="如 游戏 / ボイス・ASMR" />
        </label>
        <label class="work-field">
          <span class="work-field-label">年龄指定</span>
          <n-input v-model:value="draft.ageRating" size="small" placeholder="如 R18 / 全年龄" />
        </label>

        <label class="work-field">
          <span class="work-field-label">文件容量</span>
          <n-input v-model:value="draft.fileSize" size="small" placeholder="如 1.2GB" />
        </label>
        <div class="work-field">
          <span class="work-field-label">文件格式（可增删）</span>
          <n-dynamic-tags v-model:value="draft.fileFormats" size="small" :max="32" />
        </div>

        </div>
      </n-card>

      <n-card size="small">
        <template #header>
          <span class="work-editor-card-title">发售与价格</span>
        </template>
        <div class="grid grid-cols-1 md:grid-cols-2 gap-x-4 gap-y-3">
        <label class="work-field">
          <span class="work-field-label">发售日</span>
          <AppDatePicker
            v-model:formatted-value="draft.releaseDate"
            type="date"
            value-format="yyyy-MM-dd"
            size="small"
            clearable
            placeholder="选择发售日"
          />
          <span v-if="rawReleaseDate && !initialReleaseDate" class="work-field-hint">
            原值「{{ rawReleaseDate }}」不是标准日期；重新选一次才会覆盖它
          </span>
        </label>
        <label class="work-field">
          <span class="work-field-label">价格有效期至</span>
          <AppDatePicker
            v-model:formatted-value="draft.priceUntil"
            type="date"
            value-format="yyyy-MM-dd"
            size="small"
            clearable
            placeholder="没有则留空"
          />
          <span v-if="rawPriceUntil && !initialPriceUntil" class="work-field-hint">
            原值「{{ rawPriceUntil }}」不是标准日期；重新选一次才会覆盖它
          </span>
        </label>

        <label class="work-field">
          <span class="work-field-label">价格</span>
          <n-input v-model:value="draft.price" size="small" placeholder="如 1540" />
        </label>
        <label class="work-field">
          <span class="work-field-label">币种</span>
          <n-input v-model:value="draft.currency" size="small" placeholder="如 JPY" />
        </label>

        <label class="work-field">
          <span class="work-field-label">评分</span>
          <n-input v-model:value="draft.rating" size="small" placeholder="如 4.43" />
        </label>
        <label class="work-field">
          <span class="work-field-label">评价数</span>
          <n-input v-model:value="draft.ratingCount" size="small" placeholder="如 1484" />
        </label>

        </div>
      </n-card>

      <n-card size="small">
        <template #header>
          <span class="work-editor-card-title">内容与链接</span>
        </template>
        <div class="grid grid-cols-1 md:grid-cols-2 gap-x-4 gap-y-3">
        <label class="work-field md:col-span-2">
          <span class="work-field-label">原始页面链接</span>
          <n-input v-model:value="draft.sourceUrl" size="small" placeholder="https://…" />
        </label>

        <label class="work-field md:col-span-2">
          <span class="work-field-label">封面 URL</span>
          <n-input v-model:value="draft.coverUrl" size="small" placeholder="https://…" />
          <span class="work-field-hint">只改元数据里的地址；covers/ 里已下载的封面文件不会自动替换。</span>
        </label>

        <label class="work-field md:col-span-2">
          <span class="work-field-label">简介（summary）</span>
          <n-input
            v-model:value="draft.summary"
            type="textarea"
            size="small"
            :autosize="{ minRows: 4, maxRows: 12 }"
            placeholder="作品简介"
          />
        </label>

        <!-- 短评（2026-12-02 用户要求「下短评」）：自己写的一句话评价，
             与抓取来的 rating / ratingCount 无关；存在 raw_json 的 review 键里，
             重新抓取不会覆盖。作品信息页的右下角就是显示这一格。 -->
        <label class="work-field md:col-span-2">
          <span class="work-field-label">短评（自己的评价，作品信息页右下角显示）</span>
          <n-input
            v-model:value="draft.review"
            type="textarea"
            size="small"
            :autosize="{ minRows: 3, maxRows: 10 }"
            placeholder="如：剧情推进很稳，OST 值回票价；后期刷素材偏枯燥。留空即清空。"
          />
        </label>

        <label class="work-field md:col-span-2">
          <span class="work-field-label">Outline 作品信息表（每行「标签 | 值」，留空即清空）</span>
          <n-input
            v-model:value="draft.outlineText"
            type="textarea"
            size="small"
            :autosize="{ minRows: 4, maxRows: 14 }"
            placeholder="販売日 | 2026年06月18日&#10;作品形式 | ゲーム"
          />
        </label>
        </div>
      </n-card>

      <n-card size="small">
        <template #header>
          <span class="work-editor-card-title">图像</span>
        </template>
        <!-- ── 图像（2026-12-13 用户需求①：「hero图像 cover图像可以自定义 使用naive ui的
             文件选择或者直接使用绝对路径获得图像 选择完成后询问使用者是否将选中图片保存在
             当前目录covers文件夹中」）────────────────────────────────────────────────

             为什么单独一小块、而且不走 draft/保存流程：这两张图是**库记录上的指针**
             （cover_* / hero_*），不是 raw_json 里的元数据 —— 与上面那些打字进表单的字段
             完全是两回事。选完就立刻写库（后端一次做完"校验 → 落盘/记账 → 清旧图"），
             没有"改了但没保存"的中间态，也就没有草稿。

             落法有两种（用户拍板），选完文件后必须问一次：
               · 保存到 covers/ —— 复制一份进去，原图之后怎么挪都不影响显示；
               · 只记录路径   —— 不复制，库里存绝对路径当指针；原图移走就失效，要重选。 -->
        <div class="work-field md:col-span-2">
          <span class="work-field-label">图像（封面 / hero 大图）</span>
          <p class="work-field-hint m-0">
            选一张本机图片替换当前图。选完会问一次「是否保存到 covers/」：
            <strong>保存</strong>会复制进 covers/ 并替换旧图；<strong>只记录路径</strong>不复制，
            但那张图被移走 / 改名后需要重新选。
          </p>

          <div class="work-image-rows">
            <!-- 封面：游戏库卡片与详情页 hero 右侧那张竖版小图 -->
            <div class="work-image-row">
              <div class="work-image-thumb">
                <img v-if="coverPreview" :src="coverPreview" alt="当前封面" />
                <span v-else class="i-lucide-image icon-sm text-tertiary" aria-hidden="true" />
              </div>
              <div class="work-image-main">
                <div class="work-image-title">封面</div>
                <n-input
                  v-model:value="coverPath"
                  size="small"
                  placeholder="图片绝对路径（可直接粘贴），或用左侧「选择图片…」"
                  :disabled="meta.imageSaving"
                />
                <span v-if="coverIsExternal" class="work-field-hint">
                  当前是外部路径（不复制）：原图移走后封面会消失
                </span>
              </div>
              <div class="work-image-actions">
                <n-button size="tiny" :loading="meta.imageSaving" @click="pick('cover')">
                  选择图片…
                </n-button>
                <n-button
                  size="tiny"
                  :disabled="meta.imageSaving || !coverPreview"
                  @click="startCrop('cover')"
                >
                  裁剪
                </n-button>
                <!-- 手填/粘贴路径之后要有个明确的提交口：系统文件框是可选路径，不是唯一路径
                     （用户要求「或者直接使用绝对路径获得图像」）。
                     这一路默认按「只记路径」走，不复制 —— 用户既然手输了外部路径，
                     多半就是想拿它当指针；想复制进 covers 的话走左边那个选择按钮即可。 -->
                <n-button
                  size="tiny"
                  quaternary
                  :disabled="meta.imageSaving || !coverPath.trim()"
                  @click="submitManual('cover')"
                >
                  使用此路径
                </n-button>
              </div>
            </div>

            <!-- hero：详情页整幅背景大图（模糊遮罩也由它生成） -->
            <div class="work-image-row">
              <div class="work-image-thumb">
                <img v-if="meta.heroSrc" :src="meta.heroSrc" alt="当前 hero 大图" />
                <span v-else class="i-lucide-image icon-sm text-tertiary" aria-hidden="true" />
              </div>
              <div class="work-image-main">
                <div class="work-image-title">hero 大图</div>
                <n-input
                  v-model:value="heroPath"
                  size="small"
                  placeholder="图片绝对路径（可直接粘贴），或用左侧「选择图片…」"
                  :disabled="meta.imageSaving"
                />
                <span v-if="heroIsExternal" class="work-field-hint">
                  当前是外部路径（不复制）：原图移走后 hero 会消失
                </span>
              </div>
              <div class="work-image-actions">
                <n-button size="tiny" :loading="meta.imageSaving" @click="pick('hero')">
                  选择图片…
                </n-button>
                <n-button
                  size="tiny"
                  :disabled="meta.imageSaving || !meta.heroSrc"
                  @click="startCrop('hero')"
                >
                  裁剪
                </n-button>
                <n-button
                  size="tiny"
                  quaternary
                  :disabled="meta.imageSaving || !heroPath.trim()"
                  @click="submitManual('hero')"
                >
                  使用此路径
                </n-button>
              </div>
            </div>
          </div>
        </div>
      </n-card>
    </template>

    <!-- 选完图之后的「要不要保存到 covers/」确认（用户原话：「选择完成后询问使用者是否
         将选中图片保存在当前目录covers文件夹中」）。
         用 n-modal 而不是 n-popconfirm：这是三选一的决策（保存 / 只记路径 / 取消），
         气泡确认只有"确定/取消"两个出口，表达不了第二种落法。
         不写进表单 draft 的 dirty 判断里：换图是立刻写库的动作，与「保存」按钮无关。 -->
    <n-modal
      v-model:show="confirmOpen"
      preset="card"
      :title="'是否保存到 covers/？'"
      :mask-closable="false"
      :style="{ width: 'min(520px, 92vw)' }"
      :mask-style="{ backdropFilter: 'blur(8px)' }"
    >
      <div class="flex flex-col gap-3">
        <p class="m-0 text-xs text-tertiary">
          已选中「{{ selectedName }}」（{{ confirmKindLabel }}）。
        </p>
        <div class="work-pick-option">
          <div class="work-pick-option-title">保存到 covers/（推荐）</div>
          <p class="m-0 text-[11px] text-tertiary">
            复制一份到 covers/ 并用规范文件名，同时删掉这个作品的旧图。
            复制之后原图怎么挪都不影响显示。
          </p>
          <n-button
            size="small"
            type="primary"
            :loading="meta.imageSaving"
            :disabled="meta.imageSaving"
            @click="applyPick(true)"
          >
            保存到 covers/
          </n-button>
        </div>
        <div class="work-pick-option">
          <div class="work-pick-option-title">只记录路径（不复制）</div>
          <p class="m-0 text-[11px] text-tertiary">
            库里存这个文件的绝对路径当指针，不占双份磁盘。
            代价是那张图被移走 / 改名后图会消失，需要重新选一次。
          </p>
          <n-button
            size="small"
            :loading="meta.imageSaving"
            :disabled="meta.imageSaving"
            @click="applyPick(false)"
          >
            仅使用路径
          </n-button>
        </div>
      </div>
    </n-modal>

    <!-- 裁剪当前封面 / hero（2026-12-19 需求③）：与 hero 右键、游戏库封面右键共用弹窗 -->
    <WorkImageCropModal
      v-model:show="cropOpen"
      :kind="cropKind"
      :src="cropSrc"
      :saving="meta.imageSaving"
      :original-src="cropOriginalSrc"
      @confirm="applyCrop"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { NButton, NCard, NDynamicTags, NInput, NModal } from 'naive-ui'
import AppDatePicker from '../ui/AppDatePicker.vue'
import type { WorkMeta } from '../../services/metaService'
import { libraryApi } from '../../services/libraryService'
import type { WorkImageKind } from '../../services/libraryService'
import { useLibraryStore } from '../../stores/libraryStore'
import { useMetaStore } from '../../stores/metaStore'
import { toastError } from '../../utils/toast'
import WorkImageCropModal from './WorkImageCropModal.vue'

const meta = useMetaStore()
const library = useLibraryStore()

/** 表单草稿：字段名与 raw_json 的键一一对应（outline 走 outlineText 这段文本） */
interface Draft {
  name: string
  maker: string
  makerId: string
  series: string
  seriesId: string
  workType: string
  ageRating: string
  fileFormats: string[]
  fileSize: string
  /** 日期用 yyyy-MM-dd；n-date-picker 清空时会给 null */
  releaseDate: string | null
  price: string
  currency: string
  priceUntil: string | null
  rating: string
  ratingCount: string
  summary: string
  /** 短评：用户自己写的评价（raw_json 的 review 键） */
  review: string
  sourceUrl: string
  coverUrl: string
  outlineText: string
}

/** 只有已入库的作品能被编辑（后端也只更新库里的记录） */
const canEdit = computed(() => Boolean(meta.work) && meta.stored)
const work = computed(() => meta.work as WorkMeta)

const draft = ref<Draft>(emptyDraft())
/** 上一次的基准（JSON 字符串）：用来判断「有没有改动」与「只提交改过的字段」 */
const baseline = ref(JSON.stringify(draft.value))
/** 原样保留下来的日期字符串（不是标准日期时，界面提示用；不动它就不提交） */
const rawReleaseDate = ref('')
const rawPriceUntil = ref('')
const initialReleaseDate = ref('')
const initialPriceUntil = ref('')

const dirty = computed(() => JSON.stringify(draft.value) !== baseline.value)

function emptyDraft(): Draft {
  return {
    name: '',
    maker: '',
    makerId: '',
    series: '',
    seriesId: '',
    workType: '',
    ageRating: '',
    fileFormats: [],
    fileSize: '',
    // ⚠️ 日期字段的空值必须是 null，不能是 ''：naive 的 n-date-picker 会把空串
    // 当格式化值去解析，setup 里抛 RangeError: Invalid time value，整个组件树渲染中断
    // （表现为「点编辑 tab 后下面空白、连路由都点不动」）。2026-11-24 实测踩过。
    releaseDate: null,
    price: '',
    currency: '',
    priceUntil: null,
    rating: '',
    ratingCount: '',
    summary: '',
    review: '',
    sourceUrl: '',
    coverUrl: '',
    outlineText: '',
  }
}

/** 任意值转成表单用的字符串（raw_json 是 any，不能假设类型） */
function text(value: unknown): string {
  if (value === null || value === undefined) return ''
  return typeof value === 'string' ? value : String(value)
}

/** 「2020 年 9 月 3 日」/「2020/09/03」/「2020-09-03」→ yyyy-MM-dd；认不出返回空串 */
function toDateValue(raw: string): string {
  const match = raw.match(/(\d{4})\D+(\d{1,2})\D+(\d{1,2})/)
  if (!match) return ''
  const [, year, month, day] = match
  // 必须校验成真实日期：n-date-picker 拿到 "2020-99-99" 这种格式化值会在 setup 里
  // 抛 RangeError（Invalid time value），整个编辑面板直接渲染不出来。
  const date = new Date(Number(year), Number(month) - 1, Number(day))
  if (
    date.getFullYear() !== Number(year) ||
    date.getMonth() !== Number(month) - 1 ||
    date.getDate() !== Number(day)
  ) {
    return ''
  }
  return `${year}-${month.padStart(2, '0')}-${day.padStart(2, '0')}`
}

/** Outline 数组 → 每行「标签 | 值」的文本 */
function outlineToText(outline: unknown): string {
  if (!Array.isArray(outline)) return ''
  return outline
    .map((row) => {
      const label = text((row as { label?: unknown })?.label).trim()
      const value = text((row as { value?: unknown })?.value).trim()
      if (!label) return value
      return value ? `${label} | ${value}` : label
    })
    .filter(Boolean)
    .join('\n')
}

/** 文本 → Outline 数组：按第一个「|」切分；没有竖线的行当成只有值 */
function textToOutline(input: string): Array<{ label: string; value: string }> {
  return input
    .split('\n')
    .map((line) => line.trim())
    .filter(Boolean)
    .map((line) => {
      const index = line.indexOf('|')
      if (index < 0) return { label: '', value: line }
      return { label: line.slice(0, index).trim(), value: line.slice(index + 1).trim() }
    })
}

/** 用当前作品重置草稿与基准（进入页面、换作品、保存成功后都走这里） */
function resetDraft() {
  const current = meta.work
  if (!current) {
    draft.value = emptyDraft()
    baseline.value = JSON.stringify(draft.value)
    return
  }
  rawReleaseDate.value = text(current.releaseDate)
  rawPriceUntil.value = text(current.priceUntil)
  initialReleaseDate.value = toDateValue(rawReleaseDate.value)
  initialPriceUntil.value = toDateValue(rawPriceUntil.value)
  draft.value = {
    name: text(current.name),
    maker: text(current.maker),
    makerId: text(current.makerId),
    series: text(current.series),
    seriesId: text(current.seriesId),
    workType: text(current.workType),
    ageRating: text(current.ageRating),
    fileFormats: Array.isArray(current.fileFormats) ? current.fileFormats.map(text).filter(Boolean) : [],
    fileSize: text(current.fileSize),
    releaseDate: initialReleaseDate.value || null,
    price: text(current.price),
    currency: text(current.currency),
    priceUntil: initialPriceUntil.value || null,
    rating: text(current.rating),
    ratingCount: text(current.ratingCount),
    summary: text(current.summary),
    review: text(current.review),
    sourceUrl: text(current.sourceUrl),
    coverUrl: text(current.coverUrl),
    outlineText: outlineToText(current.outline),
  }
  baseline.value = JSON.stringify(draft.value)
}

// 换作品、或库里这条记录被更新（保存成功 / 重新抓取）后，草稿跟着走
watch(() => [meta.work?.id, meta.work?.libraryUpdatedAt], resetDraft, { immediate: true })

/** 只收集改过的字段（打补丁）；空串 / 空数组表示清空这一项 */
function buildPatch(): Record<string, unknown> {
  const initial = JSON.parse(baseline.value) as Draft
  const next = draft.value
  const patch: Record<string, unknown> = {}

  const textKeys = [
    'name',
    'maker',
    'makerId',
    'series',
    'seriesId',
    'workType',
    'ageRating',
    'fileSize',
    'price',
    'currency',
    'rating',
    'ratingCount',
    'summary',
    'review',
    'sourceUrl',
    'coverUrl',
  ] as const
  for (const key of textKeys) {
    if (next[key] !== initial[key]) patch[key] = next[key]
  }

  if (JSON.stringify(next.fileFormats) !== JSON.stringify(initial.fileFormats)) {
    patch.fileFormats = next.fileFormats
  }
  if ((next.releaseDate ?? '') !== (initial.releaseDate ?? '')) {
    patch.releaseDate = next.releaseDate ?? ''
  }
  if ((next.priceUntil ?? '') !== (initial.priceUntil ?? '')) {
    patch.priceUntil = next.priceUntil ?? ''
  }
  if (next.outlineText !== initial.outlineText) {
    patch.outline = textToOutline(next.outlineText)
  }
  return patch
}

async function save() {
  if (!canEdit.value || meta.metaSaving) return
  const patch = buildPatch()
  // 没有改动时「保存」本来就是禁用态；这里只兜底，不弹提示（2026-11-25 减少 toast）
  if (!Object.keys(patch).length) return
  const ok = await meta.saveMeta(patch)
  if (!ok) return
  // 保存成功/失败的 toast 由 metaStore.saveMeta 统一弹（2026-11-25 起页面内不再有提示条）
  // 保存后后端返回的就是新作品：草稿以它为新基准（不再有未保存改动）
  resetDraft()
}

/* ===== 图像（封面 / hero 大图）2026-12-13 用户需求① =====
   这一块刻意**不进 Draft / 不进 buildPatch**：换图是"选完立刻写库"的独立动作，
   后端一次做完校验与落盘，没有"改了但没保存"的中间态。 */
const coverPath = ref('')
const heroPath = ref('')
/** 选完文件后的确认框：三选一（保存到 covers / 只记路径 / 取消） */
const confirmOpen = ref(false)
/** 这次要换哪一张（确认框里的动作按钮据此调后端） */
const pendingKind = ref<WorkImageKind>('cover')
/** 这次选中的文件（选完先记着，等用户在确认框里拍板再动作） */
const pendingPath = ref('')
/** 裁剪当前图：弹窗开关 / 裁的是哪张 / 原图 data URL */
const cropOpen = ref(false)
const cropKind = ref<WorkImageKind>('cover')
const cropSrc = ref('')
const cropOriginalSrc = ref('')

/** 封面缩略图：优先后端刚返回的那张（metaStore.workCoverSrc），
    其次游戏库缓存的封面，最后退回元数据里的远程封面 URL */
const coverPreview = computed(() => {
  const current = meta.work
  if (!current) return ''
  return (
    meta.workCoverSrc ||
    library.coverFor({ source: meta.source, workId: current.id }) ||
    (typeof current.coverUrl === 'string' ? current.coverUrl : '')
  )
})

/**
 * 当前封面 / hero 是不是「只记路径」那种外部指针。
 *
 * 判据用库里的 hero_url 前缀与封面路径是否落在 covers/ 之外：
 *   - hero：后端会写 external:<path> 标记（是 covers/ 里的缓存则写 local:/http URL）
 *   - 封面：外部指针的目录名是原图所在文件夹，不是 covers
 * 命中时在输入框下面提示"原图移走就没了"，这是指针语义唯一需要提醒用户的地方。
 */
const coverIsExternal = computed(() => {
  const current = meta.work as Record<string, unknown> | null
  if (!current) return false
  const dir = typeof current.coverDir === 'string' ? current.coverDir : ''
  const abs = typeof current.coverAbsPath === 'string' ? current.coverAbsPath : ''
  if (!abs) return false
  return Boolean(dir) && dir !== 'covers'
})

const heroIsExternal = computed(() => {
  const current = meta.work as Record<string, unknown> | null
  if (!current) return false
  const url = typeof current.heroUrl === 'string' ? current.heroUrl : ''
  return url.startsWith('external:')
})

const confirmKindLabel = computed(() => (pendingKind.value === 'hero' ? 'hero 大图' : '封面'))

/** 只取文件名给确认框显示（完整路径太长，弹窗里放不下也没必要） */
const selectedName = computed(() => {
  const raw = pendingPath.value
  if (!raw) return ''
  const parts = raw.split(/[\\/]/)
  return parts[parts.length - 1] || raw
})

/**
 * 点「选择图片…」：开系统文件选择框，选完**先不写库**，而是把确认框打开。
 *
 * 为什么不直接设、之后再问：用户原话是"选择完成后询问使用者是否将选中图片保存在
 * 当前目录covers文件夹中" —— 询问发生在保存**之前**，所以中间态必须先停下来。
 * 用户取消选择（返回空串）就什么都不做，不弹确认框。
 */
async function pick(kind: WorkImageKind) {
  if (!canEdit.value || meta.imageSaving) return
  let picked = ''
  try {
    picked = await libraryApi.pickImageFile(
      kind === 'hero' ? '选择 hero 大图（详情页背景）' : '选择封面图片',
    )
  } catch (err) {
    // 只有"应用实例没起来 / 对话框创建失败"才走到这里（用户取消返回空串）
    toastError(`打开图片选择框失败：${err instanceof Error ? err.message : String(err)}`)
    return
  }
  if (!picked) return
  // 选中的路径同时填进输入框：用户拍板"只记路径"时看见的就是这个路径
  if (kind === 'hero') heroPath.value = picked
  else coverPath.value = picked
  pendingKind.value = kind
  pendingPath.value = picked
  confirmOpen.value = true
}

/**
 * 确认框里的两个动作：true = 保存到 covers/，false = 只记路径。
 *
 * 手填绝对路径（没走「选择图片…」）时也要能提交：那个场景下 confirmOpen 是关着的，
 * 由输入框旁边的「使用此路径」按钮直接调这里（见 submitManual）。
 */
async function applyPick(copyInto: boolean) {
  const kind = pendingKind.value
  const path = pendingPath.value
  if (!path) return
  const ok = await meta.setWorkImage(kind, path, copyInto)
  // 成功或失败都关掉确认框：失败原因已经由 store 的 toast 说清楚了，
  // 留一个"再来一次"的框只会让人误以为还没开始。
  confirmOpen.value = false
  if (!ok) return
  // 换封面成功后同步游戏库缓存，离开详情页回到 /library 时卡片就是新图
  // （hero 不需要：库页轮播读自己那份 heroes 缓存，进页面会重新取）
  if (kind === 'cover' && meta.work) {
    void library.refreshCover(meta.work.id, meta.source)
  }
}

/** 输入框里手填路径之后直接提交（不经过系统文件框） */
async function submitManual(kind: WorkImageKind) {
  const path = (kind === 'hero' ? heroPath.value : coverPath.value).trim()
  if (!path) {
    toastError('请先填写图片的绝对路径')
    return
  }
  pendingKind.value = kind
  pendingPath.value = path
  await applyPick(false)
}

/**
 * 点「裁剪」：优先向后端要原图备份（.orig，裁剪前的版本）作为裁剪源
 * （2026-12-19 用户「裁剪添加使用原图裁剪」），没有备份时用当前显示的图兜底。
 */
async function startCrop(kind: WorkImageKind) {
  if (!canEdit.value || meta.imageSaving) return
  const current = meta.work
  if (!current) return
  let currentSrc = kind === 'hero' ? meta.heroSrc : coverPreview.value
  let originalSrc = ''
  try {
    const source = await libraryApi.workImageCropSource(current.id, kind, meta.source)
    if (source.currentUrl) currentSrc = source.currentUrl
    originalSrc = source.originalUrl
  } catch {
    // 取原图失败就退回当前显示图
  }
  if (!currentSrc && !originalSrc) {
    toastError(kind === 'hero' ? '当前没有可裁剪的 hero 图像' : '当前没有可裁剪的封面')
    return
  }
  if (meta.work?.id !== current.id) return
  cropKind.value = kind
  cropSrc.value = currentSrc
  cropOriginalSrc.value = originalSrc
  cropOpen.value = true
}

/** 裁剪确认：写入 covers/ 并替换指针；封面成功后同步游戏库卡片缓存 */
async function applyCrop(dataUrl: string) {
  const kind = cropKind.value
  const ok = await meta.setWorkImageData(kind, dataUrl)
  if (!ok) return
  cropOpen.value = false
  if (kind === 'cover' && meta.work) {
    void library.refreshCover(meta.work.id, meta.source)
  }
}

// 换作品后清掉待确认状态：上一个作品的路径绝不能被带到下一个作品上。
// 注意这里与下面那个「回填」watch 监听的是同一个来源，Vue 按创建顺序执行，
// 先清空、再由下面那个按新作品填回来，所以顺序不能调换。
watch(
  () => meta.work?.id,
  () => {
    confirmOpen.value = false
    cropOpen.value = false
    cropSrc.value = ''
    cropOriginalSrc.value = ''
    pendingPath.value = ''
    coverPath.value = ''
    heroPath.value = ''
  },
)

// 把库里记的路径回填进输入框（只显示、不改）。监听三个来源而不只是作品编号：
// 换图成功时后端返回的 coverAbsPath / heroAbsPath 变了，输入框也要跟着变成新值。
// immediate 是因为这个组件在切到「编辑」tab 时才挂载，挂载那一刻就要有值。
watch(
  () => [meta.work?.id, meta.work?.coverAbsPath, meta.work?.heroAbsPath] as const,
  () => {
    const current = meta.work as Record<string, unknown> | null
    if (!current) return
    coverPath.value = typeof current.coverAbsPath === 'string' ? current.coverAbsPath : ''
    heroPath.value = typeof current.heroAbsPath === 'string' ? current.heroAbsPath : ''
  },
  { immediate: true },
)

// 首次挂载时取一次当前作品的封面图（workCoverSrc 为空才取，避免覆盖刚换好的那张）
watch(
  () => meta.work?.id,
  () => {
    if (meta.work && !meta.workCoverSrc) void meta.refreshWorkCover()
  },
  { immediate: true },
)
</script>

<style scoped>
/* 表单一行：上标签下控件（与设置页的紧凑口径一致，标签走 tertiary 小字） */
.work-field {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}

.work-field-label {
  font-size: 11px;
  line-height: 1.4;
  color: var(--color-text-tertiary);
}

.work-field-hint {
  font-size: 11px;
  line-height: 1.4;
  color: var(--color-text-muted);
}

/* ===== 图像那两行（2026-12-13 需求①）=====
   一行 = 缩略图 + 路径输入 + 动作按钮。缩略图固定 56×76（竖版封面的比例），
   hero 那张也放同一个框里：这里只是"确认换成哪张图"的凭据，不需要按真实宽高比铺开。 */
.work-image-rows {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin-top: 4px;
}

.work-image-row {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 8px;
  border: 1px solid var(--color-border);
  border-radius: 8px;
  /* 用项目已有的三级底色（浅一档），不用 --color-fill-*：那是 naive 内部变量，
     这个项目没有把它映射到自己的主题变量上（参见 styles/theme.ts 的清单）。 */
  background: var(--color-bg-tertiary);
}

.work-image-thumb {
  flex: 0 0 auto;
  width: 56px;
  height: 76px;
  display: flex;
  align-items: center;
  justify-content: center;
  overflow: hidden;
  border-radius: 6px;
  border: 1px solid var(--color-border);
  background: var(--color-bg-secondary);
}

.work-image-thumb img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  display: block;
}

.work-image-main {
  flex: 1 1 auto;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.work-image-title {
  font-size: 12px;
  font-weight: 500;
  color: var(--color-text-secondary);
}

.work-image-actions {
  flex: 0 0 auto;
  display: flex;
  flex-direction: column;
  gap: 6px;
}

/* #57 顶部全局保存/还原条 + 4 张分类卡片 */
.work-editor-bar {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}

.work-editor-card-title {
  font-size: 13px;
  font-weight: 600;
  color: var(--color-text-primary);
}

/* 确认框里的两个落法（.work-pick-option / --title）在 global.css（与 WorkImageConfirmModal 共用）。 */
</style>
