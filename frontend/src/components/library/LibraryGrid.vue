<!-- frontend/src/components/library/LibraryGrid.vue
     游戏库封面网格（2026-12-19 从 views/LibraryPage.vue 拆出）：
       · 加载中：先铺与真实封面同比例（2:3）的骨架屏卡片，不再先闪一下「游戏库还是空的」；
       · 每张卡片是 LibraryCard（封面按钮 + 水纹 + 批量勾选）；
       · 两种空态分开：库里真的没作品 →「游戏库还是空的」+ 引导；
         有作品但被搜索/筛选筛没了 →「没有符合条件的游戏」+ 一键清除条件。
     网格容器的 ref 留在页面（批量操作条要用它量「内容区右边缘到视口右侧还剩多少」）。 -->
<template>
  <div class="flex-1 min-w-0">
    <div
      class="grid grid-cols-[repeat(auto-fill,minmax(150px,1fr))] gap-3"
      :class="{ 'lib-batch-mode': batchMode }"
    >
      <!-- 数据加载中的骨架屏：与真实封面同比例（2:3）、同间距 -->
      <template v-if="loading && !totalCount">
        <div v-for="i in 12" :key="`lib-skeleton-${i}`" class="lib-skeleton">
          <n-skeleton height="100%" :sharp="true" />
        </div>
      </template>

      <LibraryCard
        v-for="item in works"
        :key="itemKey(item)"
        :item="item"
        :cover-src="library.coverFor(item)"
        :batch-mode="batchMode"
        :selected="selectedKeys.includes(itemKey(item))"
        @click="emit('card-click', item)"
        @contextmenu="(event: MouseEvent) => emit('card-contextmenu', item, event)"
      />
    </div>

    <!-- 空态（2026-12-14 拆成两种）：
         · 库里真的没有作品 → 「游戏库还是空的」+ 引导去添加；
         · 库里有作品但被搜索/筛选筛没了 → 「没有符合条件的游戏」+ 一键清除条件。
           这两种必须分开：混在一起的话，用户筛出 0 条会以为**库被清空了**。 -->
    <n-empty
      v-if="totalCount && !works.length && !loading"
      class="py-8"
      :description="filterActive ? '没有符合条件的游戏' : '游戏库还是空的'"
    >
      <template #extra>
        <p v-if="filterActive" class="m-0 mb-3 text-xs text-tertiary max-w-[46ch] text-center">
          当前搜索词或筛选条件把 {{ totalCount }} 款作品都筛掉了。
        </p>
        <n-button v-if="filterActive || hasSearchText" size="small" @click="emit('clear-conditions')">
          <template #icon>
            <span class="i-lucide-rotate-ccw icon-xs" aria-hidden="true" />
          </template>
          清除搜索与筛选
        </n-button>
      </template>
    </n-empty>

    <n-empty
      v-else-if="!loading && !totalCount"
      class="py-8"
      description="游戏库还是空的"
    >
      <template #extra>
        <p class="m-0 text-xs text-tertiary max-w-[46ch] text-center">
          点顶部工具栏的「添加游戏」：扫描 Steam 库 / 本地文件夹，也可以手动输入 RJ 编号或作品名；点开详情、再点「入库」才会收进这里。
        </p>
      </template>
    </n-empty>
  </div>
</template>

<script setup lang="ts">
import { NButton, NEmpty, NSkeleton } from 'naive-ui'
import { useLibraryStore } from '../../stores/libraryStore'
import type { LibraryWork } from '../../services/libraryService'
import LibraryCard from './LibraryCard.vue'

withDefaults(
  defineProps<{
    /** 当前可见（筛选/搜索/排序后）的作品 */
    works: LibraryWork[]
    loading?: boolean
    batchMode?: boolean
    selectedKeys?: string[]
    filterActive?: boolean
    /** 库里作品总数（区分「库空」与「被筛没」） */
    totalCount?: number
    /** 搜索框里是否有未提交的词（决定是否显示「清除搜索与筛选」） */
    hasSearchText?: boolean
  }>(),
  { loading: false, batchMode: false, selectedKeys: () => [], filterActive: false, totalCount: 0, hasSearchText: false },
)

const emit = defineEmits<{
  'card-click': [item: LibraryWork]
  'card-contextmenu': [item: LibraryWork, event: MouseEvent]
  'clear-conditions': []
}>()

const library = useLibraryStore()

/** 一张卡片的唯一 key（编号在两个来源里可能重复，所以带上 source） */
function itemKey(item: Pick<LibraryWork, 'source' | 'workId'>): string {
  return `${item.source}:${item.workId}`
}
</script>

<style scoped>
/* ===== 加载骨架屏（2026-11-27 用户要求：数据加载中用 naive 的 Skeleton）=====
   与真实封面同比例（2:3）、同约宽，加载完成后卡片在原地替换它，不跳布局。 */
.lib-skeleton {
  width: 100%;
  aspect-ratio: 2 / 3;
  /* 2026-12-19 用户：library 封面与 work 界面封面同圆角（16px） */
  border-radius: 16px;
  overflow: hidden;
}

.lib-skeleton :deep(.n-skeleton) {
  height: 100%;
  border-radius: inherit;
}
</style>
