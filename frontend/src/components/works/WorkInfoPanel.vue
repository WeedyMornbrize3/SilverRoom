<!-- frontend/src/components/works/WorkInfoPanel.vue
     作品详情页「作品信息」tab 的右主栏（2026-12-19 从 views/WorksPage.vue 拆出）：
       ① 简介 + 评分区（我的评价可点 / 网上评分只读）+ 展开收起；
       ② 作品信息表（outline，plain 键值表）；
       ③ 短评（点「写短评」切到编辑 tab，emit('edit')）；
       ④ VNDB 出场角色（主栏）。
     数据全部来自 useWorkInfo()（computed 自 meta store / library store，不发请求）。 -->
<template>
  <div class="work-panel" role="tabpanel" aria-label="作品信息">
    <section class="work-card work-info-section">
      <div class="work-info-section-head">
        <h2 class="work-info-heading">简介</h2>
        <!-- 评分区：我的评价（可点）+ 网上评分（只读） -->
        <div class="work-info-ratings">
          <div
            class="work-info-rating-group work-info-rating-group--mine"
            :aria-label="`我的评价 ${meta.userRating} 星`"
          >
            <span class="work-info-rating-label">我的评价</span>
            <MetaRatingStars
              :value="meta.userRating"
              interactive
              :disabled="!meta.stored || meta.userRatingSaving"
              :size="15"
              @update:value="meta.setUserRating"
            />
            <span
              v-if="meta.userRating > 0"
              class="work-info-rating-text"
            >{{ meta.userRating }}<span class="text-[11px] text-tertiary"> / 5</span></span>
            <span v-else class="work-info-rating-text work-info-rating-text--empty">未评</span>
          </div>

          <span class="work-info-ratings-sep" aria-hidden="true" />

          <div
            class="work-info-rating-group"
            :aria-label="`网上评分 ${ratingStars} / 5`"
          >
            <span class="work-info-rating-label">网上评分</span>
            <MetaRatingStars :value="ratingStars" :size="14" />
            <span v-if="hasRating" class="work-info-rating-text">
              {{ ratingStars }}<span class="text-[11px] text-tertiary"> / 5</span><span
                v-if="hasRatingCount"
                class="text-[11px] text-tertiary"
              > · {{ ratingCountText }}</span>
            </span>
            <span v-else class="work-info-rating-text work-info-rating-text--empty">暂无评分</span>
            <span v-if="steamReviewText" class="text-[11px] text-tertiary">{{ steamReviewText }}</span>
          </div>
        </div>
        <n-button
          v-if="summaryExpandable"
          text
          size="tiny"
          type="primary"
          @click="summaryOpen = !summaryOpen"
        >
          {{ summaryOpen ? '收起' : '展开' }}
        </n-button>
      </div>
      <p
        v-if="work.summary"
        ref="summaryEl"
        class="work-info-text"
        :class="{ 'work-info-text--clamped': !summaryOpen }"
      >{{ work.summary }}</p>
      <p v-else class="m-0 text-xs text-tertiary">
        这个作品还没有简介 —— 点动作栏右侧的刷新图标重新抓取，或在「编辑」里手写。
      </p>
    </section>

    <section class="work-card work-info-section">
      <div class="work-info-section-head">
        <h2 class="work-info-heading">短评 <span class="work-info-count">{{ reviewText ? reviewText.length : 0 }}</span></h2>
        <n-button
          v-if="meta.stored"
          text
          size="tiny"
          type="primary"
          @click="emit('edit')"
        >
          写短评
        </n-button>
      </div>
      <p v-if="reviewText" class="work-review-text">{{ reviewText }}</p>
      <p v-else class="m-0 text-xs text-tertiary">
        还没有短评 —— 点「写短评」在编辑页写一句自己的评价，会存在作品自己的记录上
        （重新抓取元数据不会覆盖它）。
      </p>
    </section>

    <!-- VNDB 出场角色：主栏 -->
    <section
      v-if="vndbAvailable && (work.vndbCharacters?.length ?? 0) > 0"
      class="work-card work-info-section"
    >
      <div class="work-info-section-head">
        <h2 class="work-info-heading">出场角色 <span class="work-info-count">{{ work.vndbCharacters?.length ?? 0 }}</span></h2>
      </div>
      <WorkVndbDetails
        :vn="work.vndb!"
        :characters="work.vndbCharacters"
        :sections="['characters']"
        @open="openVndbRelation"
      />
    </section>

    <!-- Hikarinagi 出场角色：主栏 -->
    <section
      v-if="(work.hikarinagiCharacters?.length ?? 0) > 0"
      class="work-card work-info-section"
    >
      <div class="work-info-section-head">
        <h2 class="work-info-heading">
          出场角色 <span class="work-info-count">{{ work.hikarinagiCharacters?.length ?? 0 }}</span>
        </h2>
      </div>
      <WorkHikarinagiDetails
        :characters="work.hikarinagiCharacters"
        :sections="['characters']"
      />
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { NButton } from 'naive-ui'
import { useMetaStore } from '../../stores/metaStore'
import { useWorkInfo } from '../../composables/useWorkInfo'
import { useResizeObserver } from '../../composables/useResizeObserver'
import MetaRatingStars from '../meta/MetaRatingStars.vue'
import WorkVndbDetails from './WorkVndbDetails.vue'
import WorkHikarinagiDetails from './WorkHikarinagiDetails.vue'

const emit = defineEmits<{
  /** 点「写短评」/ 引导文字：切到编辑 tab */
  edit: []
}>()

const meta = useMetaStore()
/** 本组件只在有作品时挂载（父页面 v-if="meta.work"），这里收窄成非空 */
const work = computed(() => meta.work!)
const {
  vndbAvailable,
  hasRating,
  hasRatingCount,
  ratingStars,
  ratingCountText,
  reviewText,
  steamReviewText,
  openVndbRelation,
} = useWorkInfo()

/**
 * 简介默认只显示 2 行（#69，用户口径：「超过两行则折叠剩余，卡片默认大小为两行，
 * 点展开卡片展开显示」）。
 *
 * 是否显示「展开 / 收起」按真实排版判断，不再按字符数估算：
 *   - 收起态：scrollHeight（完整内容高度）> clientHeight（两行高度）= 有溢出；
 *   - 展开态：用 2 行高度（line-height × 2）和完整内容高度比较，保证展开期间容器
 *     宽度变化（侧栏折叠等）也能重新判断是否还值得显示按钮。
 */
const summaryEl = ref<HTMLElement | null>(null)
const summaryExpandable = ref(false)
/** 简介是否处于展开态（换作品时收起） */
const summaryOpen = ref(false)

function measureSummary() {
  const el = summaryEl.value
  if (!el) {
    summaryExpandable.value = false
    return
  }
  if (!summaryOpen.value) {
    summaryExpandable.value = el.scrollHeight > el.clientHeight + 1
    return
  }
  const lineHeight = Number.parseFloat(window.getComputedStyle(el).lineHeight)
  if (!Number.isFinite(lineHeight) || lineHeight <= 0) return
  summaryExpandable.value = el.scrollHeight > lineHeight * 2 + 1
}

const summaryResize = useResizeObserver(() => measureSummary())

onMounted(() => {
  summaryResize.observe(summaryEl.value)
  void nextTick(measureSummary)
})

watch(summaryEl, (el, old) => {
  if (old) summaryResize.unobserve(old)
  if (el) summaryResize.observe(el)
  void nextTick(measureSummary)
})

watch(() => meta.work?.summary, () => { void nextTick(measureSummary) })
watch(() => meta.work?.id, () => {
  summaryOpen.value = false
  void nextTick(measureSummary)
})
watch(summaryOpen, () => { void nextTick(measureSummary) })
</script>

<style scoped>
.work-info-section {
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-width: 0;
}

.work-info-section-head {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px;
  min-height: 24px;
}

.work-info-heading {
  margin: 0;
  font-size: 17px;
  font-weight: 600;
  line-height: 1.4;
  color: var(--color-text-primary);
}

.work-info-count {
  margin-left: 4px;
  font-size: 12px;
  font-weight: 400;
  color: var(--color-text-tertiary);
  font-variant-numeric: tabular-nums;
}

.work-info-text {
  margin: 0;
  font-size: 14px;
  line-height: 1.8;
  color: var(--color-text-secondary);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.work-info-text--clamped {
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  line-clamp: 2;
  overflow: hidden;
}

.work-info-ratings {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 10px;
  margin-left: auto;
}

.work-info-rating-group {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}

.work-info-rating-label {
  font-size: 11px;
  line-height: 1.4;
  color: var(--color-text-tertiary);
  white-space: nowrap;
}

.work-info-rating-group--mine .work-info-rating-label {
  color: var(--color-text-secondary);
  font-weight: 500;
}

.work-info-ratings-sep {
  width: 1px;
  height: 14px;
  background: var(--color-border-light);
  flex-shrink: 0;
}

.work-info-rating-text {
  margin: 0;
  font-size: 13px;
  font-weight: 600;
  color: var(--color-text-primary);
  font-variant-numeric: tabular-nums;
}

.work-info-rating-text--empty {
  font-weight: 400;
  color: var(--color-text-tertiary);
}

.work-review-text {
  margin: 0;
  font-size: 14px;
  line-height: 1.8;
  color: var(--color-text-secondary);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

@container workpage (max-width: 640px) {
  .work-info-ratings {
    margin-left: 0;
  }
}
</style>
