<!-- frontend/src/components/meta/MetaSection.vue
     统一卡片外壳：header（图标 + 标题 + 右侧动作）+ 内容区；外观来自 frontend/src/styles/naiveTheme.ts 的 Card 段。
     卡片间要紧凑时外层用 frontend/src/styles/global.css 的 .card-stack；关联：frontend/src/components/meta/MetaSubsection.vue、frontend/src/components/meta/MetaKeyValueList.vue。 -->
<template>
  <n-card
    size="small"
    :bordered="true"
    :content-style="hasBody ? undefined : { display: 'none' }"
  >
    <template #header>
      <div class="flex items-center gap-2.5">
        <span v-if="icon" :class="icon" class="icon-md text-brand flex-center" aria-hidden="true" />
        <!-- 标题可选：横条的 y 轴标签本身就写着周一…周日，再挂一个同名标题是重复信息；
             图标留着说明"这是按星期几切的维度"。 -->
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
    /** 内容区追加的类名（n-card 已提供内边距，默认不加 p-5） */
    bodyClass?: string
  }>(),
  { icon: '', title: '', bodyClass: '' }
)

const hasTitle = computed(() => Boolean(props.title?.trim() || slots.title))
</script>
