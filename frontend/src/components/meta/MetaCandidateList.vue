<!-- frontend/src/components/meta/MetaCandidateList.vue
     模糊搜索候选列表：大封面 + 名称 + 编号 + 「详情」，点「详情」emit 编号；封面优先用本地 covers，再退回远程直链。
     关联：frontend/src/components/meta/MetaCover.vue、frontend/src/components/meta/MetaPager.vue。 -->
<template>
  <ul class="list-none m-0 p-0">
    <li
      v-for="item in candidates"
      :key="item.id"
      class="flex items-center gap-3.5 px-5 py-3.5 border-b-theme-light last:border-none"
    >
      <MetaCover :src="covers[item.id] || item.cover" :alt="item.name" size="row" />
      <div class="flex-1 min-w-0">
        <p class="m-0 text-[15px] font-medium text-primary truncate" :title="item.name">{{ item.name }}</p>
        <p class="m-0 mt-1 text-xs text-tertiary font-mono">{{ item.id }}</p>
      </div>
      <n-button size="small" round type="primary" secondary class="shrink-0" @click="emit('select', item.id)">
        详情
      </n-button>
    </li>
  </ul>
</template>

<script setup lang="ts">
import { NButton } from 'naive-ui'
import type { SearchCandidate } from '../../services/metaService'
import MetaCover from './MetaCover.vue'

withDefaults(
  defineProps<{ candidates: SearchCandidate[]; covers?: Record<string, string> }>(),
  { covers: () => ({}) }
)

const emit = defineEmits<{ select: [id: string] }>()
</script>
