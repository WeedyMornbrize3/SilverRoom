<!-- frontend/src/components/meta/MetaCandidateList.vue
     模糊搜索候选列表（2026-12-17 加大尺寸）：大封面（56px）+ 名称 + 编号 + 「详情」。
     点「详情」emit 编号，由页面决定"精确抓取"还是别的行为 —— 列表本身不关心。
     封面优先用 `covers[id]`（后端缓存在 workdir 的 cache/ 里、转成 data URL），
     没有再退回远程直链 —— 直链在 webview 里不一定加载得出来。
     行分隔用 border-b-theme-light + last:border-none，最后一行不留尾巴。 -->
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
