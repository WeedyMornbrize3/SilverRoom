<!-- frontend/src/components/meta/MetaSection.vue
     统一卡片外壳：header（图标 + 标题 + 右侧动作）+ 内容区。
     2026-11-24 起改用 naive 的 n-card 承载「卡片长相」（底色/描边/内边距
     全部来自 styles/naiveTheme.ts 的 Card 段），这里只负责头部结构与插槽。
     没有内容区时（只有标题 + 动作的顶栏）n-card 不会渲染空 body。

     2026-11-25：全站卡片改为方形（Card.borderRadius = 0）；卡片之间要紧凑时，
     把外层容器加上 global.css 的 `.card-stack`，相邻卡片只共享一条 1px 边框。
     这里不再有 square / hover 才显示描边的分支。 -->
<template>
  <n-card
    size="small"
    :bordered="true"
    :content-style="hasBody ? undefined : { display: 'none' }"
  >
    <template #header>
      <div class="flex items-center gap-2.5">
        <span v-if="icon" :class="icon" class="icon-md text-brand flex-center" aria-hidden="true" />
        <!-- 2026-12-03：「周一到周日」那张图的标题文字去掉（用户：「周一到周日标题去除
             work 界面和 stats 都是」）——横条的 y 轴标签本身就写着周一…周日，
             再挂一个同名标题是重复信息，图标留着说明"这是按星期几切的维度"。 -->
        <h2 v-if="hasTitle" class="m-0 text-[15px] font-semibold text-primary">
          <slot name="title">{{ title }}</slot>
        </h2>
      </div>
    </template>

    <template v-if="$slots.actions" #header-extra>
      <div class="flex items-center gap-2 shrink-0">
        <slot name="actions" />
      </div>
    </template>

    <div v-if="$slots.default" :class="bodyClass">
      <slot />
    </div>
  </n-card>
</template>

<script setup lang="ts">
import { computed, useSlots } from 'vue'
import { NCard } from 'naive-ui'

// 只有标题 + 右侧动作的顶栏卡片（如「游戏库」）：n-card 的 content 一定存在，
// 但这里没有 body 内容时会把卡片白白撑高 16px，所以直接把 content 隐藏掉。
const slots = useSlots()
const hasBody = computed(() => Boolean(slots.default))

/** 有标题（文本或 #title 插槽）时才渲染 h2：空标题的卡片只留图标 */
const props = withDefaults(
  defineProps<{
    /** 左侧图标类名，如 i-lucide-plug */
    icon?: string
    /** 纯文本标题（需要自定义标题时用 #title 插槽） */
    title?: string
    /** 内容区追加的类名（n-card 已提供内边距，默认不再加 p-5） */
    bodyClass?: string
  }>(),
  { icon: '', title: '', bodyClass: '' }
)

const hasTitle = computed(() => Boolean(props.title?.trim() || slots.title))
</script>
