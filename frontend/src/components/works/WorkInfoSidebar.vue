<!-- frontend/src/components/works/WorkInfoSidebar.vue
     作品详情页左窄栏（2026-12-19 从 views/WorksPage.vue 拆出）：
     作品信息表 / 库与游玩 / 标签 / 同社团作品 / 制作信息（VNDB 发行版本·制作人员·关联作品）。
     只在「作品信息」tab 显示（2026-12-19 用户：左侧作品信息栏只保留在作品信息 tab 内）。
     sticky 跟随页面滚动，内容超长时内部自己滚（滚动条隐藏）。 -->
<template>
  <aside class="work-side" aria-label="作品信息与制作信息">
    <section class="work-side-card">
      <h2 class="work-side-title">作品信息</h2>
      <dl v-if="infoRows.length" class="work-info-table">
        <template v-for="row in infoRows" :key="row.label">
          <dt>{{ row.label }}</dt>
          <dd>
            <span>{{ row.value }}</span>
            <!-- #66：补源标注（主源自带的不标；补上的用小来源图标 + 悬停来源名） -->
            <span
              v-if="row.source && row.source !== meta.source"
              class="work-info-source"
              :title="`来自 ${sourceLabelOf(row.source)}`"
            >
              <SourceIcon :source="row.source" :size="12" />
            </span>
          </dd>
        </template>
      </dl>
      <p v-else class="m-0 text-[11px] text-tertiary">还没有作品信息</p>
      <div class="work-info-foot">
        <code class="font-mono">{{ work.id }}</code>
        <n-tag v-if="meta.cached" size="small" :bordered="true">本地缓存</n-tag>
      </div>
      <!-- Hikarinagi 品牌规范要求：展示其条目数据时标注数据来源并链接到 Hikarinagi 条目页 -->
      <p v-if="hikarinagiAttributionUrl" class="work-info-attribution">
        数据来源
        <a :href="hikarinagiAttributionUrl" target="_blank" rel="noreferrer noopener">Hikarinagi</a>
      </p>
      <n-button
        v-if="work.sourceUrl"
        size="small"
        round
        tag="a"
        :href="work.sourceUrl"
        target="_blank"
        rel="noreferrer noopener"
        class="work-info-open-btn"
      >
        <template #icon>
          <span class="i-lucide-external-link icon-xs" aria-hidden="true" />
        </template>
        <span class="work-info-open-label">
          <span>打开</span>
          <SourceIcon :source="meta.source" :size="14" />
          <span>{{ sourceLabel }}作品页</span>
        </span>
      </n-button>
    </section>

    <section v-if="statusRows.length" class="work-side-card">
      <h2 class="work-side-title">库与游玩</h2>
      <dl class="work-info-table">
        <template v-for="row in statusRows" :key="row.label">
          <dt>{{ row.label }}</dt>
          <dd>{{ row.value }}</dd>
        </template>
      </dl>
    </section>

    <section class="work-side-card">
      <div class="work-side-head">
        <h2 class="work-side-title">标签</h2>
        <n-button
          v-if="meta.stored"
          text
          size="tiny"
          title="在「编辑」里增删标签"
          @click="emit('edit')"
        >
          <template #icon>
            <span class="i-lucide-plus icon-xs" aria-hidden="true" />
          </template>
        </n-button>
      </div>
      <MetaTags v-if="meta.tagList.length" :tags="meta.tagList" :limit="app.tagLimit" />
      <p v-else class="m-0 text-[11px] text-tertiary">还没有标签</p>
    </section>

    <section v-if="sameMakerWorks.length" class="work-side-card">
      <div class="work-side-head">
        <h2 class="work-side-title">同社团作品</h2>
        <span class="text-[11px] text-tertiary">共 {{ sameMakerWorks.length }}</span>
      </div>
      <ul class="work-info-same">
        <li v-for="item in sameMakerWorks" :key="`${item.source}:${item.workId}`">
          <n-button text size="tiny" class="work-info-same-link" @click="openWork(item)">
            <span class="truncate">{{ item.name }}</span>
            <span class="work-info-same-year">{{ yearOf(item.releaseDate) }}</span>
          </n-button>
        </li>
      </ul>
    </section>

    <!-- VNDB 制作信息：发行版本 / 制作人员 / 关联作品（全部放左窄栏） -->
    <section v-if="vndbAvailable" class="work-side-card">
      <h2 class="work-side-title">制作信息</h2>
      <WorkVndbDetails
        :vn="work.vndb!"
        :releases="work.vndbReleases"
        :characters="work.vndbCharacters"
        :sections="['releases', 'staff', 'relations']"
        @open="openVndbRelation"
      />
    </section>

    <!-- Hikarinagi 制作信息：制作人员 / 开发发行 / 关联作品（左窄栏） -->
    <section v-if="hikarinagiExtraAvailable" class="work-side-card">
      <h2 class="work-side-title">制作信息</h2>
      <WorkHikarinagiDetails
        :staff="work.hikarinagiStaff"
        :producers="work.hikarinagiProducers"
        :relations="work.hikarinagiRelations"
        :sections="['staff', 'producers', 'relations']"
        @open="openHikarinagiRelation"
      />
    </section>
  </aside>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { NButton, NTag } from 'naive-ui'
import { useMetaStore } from '../../stores/metaStore'
import { useAppStore } from '../../stores/App'
import { useWorkInfo } from '../../composables/useWorkInfo'
import MetaTags from '../meta/MetaTags.vue'
import WorkVndbDetails from './WorkVndbDetails.vue'
import WorkHikarinagiDetails from './WorkHikarinagiDetails.vue'
import SourceIcon from '../ui/SourceIcon.vue'
import { sourceLabelOf } from '../../services/sources'

const emit = defineEmits<{
  /** 点标签区的「+」或其它跳转：切到编辑 tab */
  edit: []
}>()

const meta = useMetaStore()
/** 本组件只在有作品时挂载（父页面 v-if="meta.work"），这里收窄成非空 */
const work = computed(() => meta.work!)
const app = useAppStore()
const {
  sourceLabel,
  vndbAvailable,
  hikarinagiExtraAvailable,
  hikarinagiAttributionUrl,
  infoRows,
  statusRows,
  sameMakerWorks,
  yearOf,
  openWork,
  openVndbRelation,
  openHikarinagiRelation,
} = useWorkInfo()
</script>

<style scoped>
/* 左窄栏：sticky 跟随滚动；内容超长时内部自己滚（滚动条隐藏） */
.work-side {
  position: sticky;
  top: calc(58px + 16px);
  display: flex;
  flex-direction: column;
  gap: 16px;
  min-width: 0;
  max-height: calc(100vh - 58px - 32px);
  overflow-y: auto;
  overscroll-behavior: contain;
  scrollbar-width: none;
  padding-right: 2px;
}

.work-side::-webkit-scrollbar {
  display: none !important;
  width: 0 !important;
}

/* 左栏卡片（参考页左栏是直接排在背景上的信息块；这里用 16px 圆角卡片承载，贴合全站卡片口径） */
.work-side-card {
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-width: 0;
  padding: 16px 18px;
  border: 1px solid var(--work-dyn-border, var(--color-border-light));
  border-radius: 16px;
  background: var(--work-dyn-card, var(--color-bg-card));
}

.work-side-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.work-side-title {
  margin: 0;
  font-size: 14px;
  font-weight: 600;
  line-height: 1.4;
  color: var(--color-text-primary);
}

.work-side-head .work-side-title {
  margin: 0;
}

.work-side-card .work-info-foot {
  padding-top: 10px;
  border-top: 1px solid var(--color-border-light);
}

/* 信息表：label 定宽灰字 + 值可换行 */
.work-info-table {
  display: grid;
  grid-template-columns: 76px minmax(0, 1fr);
  gap: 6px 10px;
  margin: 0;
}

.work-info-table dt {
  font-size: 11px;
  line-height: 1.6;
  color: var(--color-text-tertiary);
}

.work-info-table dd {
  display: flex;
  align-items: flex-start;
  gap: 4px;
  margin: 0;
  font-size: 12px;
  line-height: 1.6;
  color: var(--color-text-primary);
  overflow-wrap: anywhere;
}

.work-info-source {
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  margin-top: 2px;
  opacity: 0.85;
}

.work-info-foot {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  font-size: 11px;
  color: var(--color-text-tertiary);
}

.work-info-attribution {
  margin: 0;
  font-size: 11px;
  line-height: 1.5;
  color: var(--color-text-tertiary);
}

.work-info-attribution a {
  color: var(--color-brand);
  text-decoration: underline;
  text-underline-offset: 2px;
}

.work-info-open-btn {
  width: 100%;
}

.work-info-open-label {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}

/* 同社团作品：一行一个「名字 + 年份」 */
.work-info-same {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.work-info-same-link {
  display: flex !important;
  width: 100%;
  justify-content: space-between;
  gap: 8px;
  text-align: left;
}

.work-info-same-year {
  flex-shrink: 0;
  font-size: 11px;
  color: var(--color-text-tertiary);
  font-variant-numeric: tabular-nums;
}

@container workpage (max-width: 900px) {
  .work-side {
    position: static;
    max-height: none;
    overflow: visible;
  }
}
</style>
