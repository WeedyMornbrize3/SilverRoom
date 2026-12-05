<!-- frontend/src/components/meta/MetaRatingStars.vue
     星级组件（2026-12-03 从 WorksPage 里抽出来，用户要求
     「用原先的星级显示组件 但是可选」）：

       · 只读态（默认）：展示一个 0–5、0.5 粒度的分数 —— 作品信息页「网上评分」用它；
       · 可点态（interactive）：同一套视觉，但每颗星分左右两个热区，
         点左半 = x.5、点右半 = x，再点同一个值 = 清零（0 = 没有评价）。

     视觉与原来 WorksPage 里那段完全一致（用户 2026-12-02 定稿）：
       每颗星两层静态图标叠在一起
         · 底：`i-ph-star`（描边空心星，低对比灰）—— 保证"总共五颗"看得出来；
         · 上：`i-ph-star-fill`（实心星，黄色）—— full 整颗、half 裁右半、empty 隐藏。
     ⚠️ 图标类名必须是源码字面量，绝不能按状态拼字符串（'i-ph-' + state）：
     UnoCSS 是编译期扫源码生成规则的，拼出来的类名在产物里没有 background-image
     （2026-12-02 实测：整排星星全灰无图）。
-->
<template>
  <span
    class="rating-stars"
    :class="{ 'rating-stars--interactive': interactive, 'rating-stars--disabled': interactive && disabled }"
    :style="sizeStyle"
    :aria-label="ariaLabel"
    :role="interactive ? 'slider' : 'img'"
    :aria-valuemin="interactive ? 0 : undefined"
    :aria-valuemax="interactive ? 5 : undefined"
    :aria-valuenow="interactive ? value : undefined"
    @mouseleave="hoverValue = null"
  >
    <span
      v-for="(state, index) in starStates"
      :key="index"
      class="rating-star"
      :class="{
        'rating-star--full': state === 'full',
        'rating-star--half': state === 'half',
      }"
    ><!-- 两层图标是**并列**的两个子元素，父元素不带任何 i-* 图标类。
           ⚠️ 不能让父元素自己带图标类（早期写法 `<span class="rating-star i-ph-star">`）：
              UnoCSS 的图标实现是 `mask: url(...)`，而 CSS mask 会连同**整个渲染子树**
              一起裁剪 —— 内层实心星（自己也是 mask 方块）会被外层空心星的形状再裁一遍，
              结果五颗"满星"全都渲染成黄色描边空心星（2026-12-03 实测截图确认）。
           所以：父只做定位盒子，底/上两层各自是独立的 mask 元素，互不干扰。 -->
      <span class="i-ph-star rating-star__base" aria-hidden="true" />
      <span class="i-ph-star-fill rating-star__glyph" aria-hidden="true" />
      <!-- 热区只在可点态渲染：左半 x.5 / 右半 x（原生 button，键盘也能操作） -->
      <button
        v-if="interactive"
        type="button"
        class="rating-hit rating-hit--half"
        :disabled="disabled"
        :title="`${index + 0.5} 星`"
        :aria-label="`${index + 0.5} 星`"
        @click="pick(index + 0.5)"
        @mouseenter="hoverValue = index + 0.5"
        @focus="hoverValue = index + 0.5"
      />
      <button
        v-if="interactive"
        type="button"
        class="rating-hit rating-hit--full"
        :disabled="disabled"
        :title="`${index + 1} 星`"
        :aria-label="`${index + 1} 星`"
        @click="pick(index + 1)"
        @mouseenter="hoverValue = index + 1"
        @focus="hoverValue = index + 1"
      />
    </span>
  </span>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'

const props = withDefaults(
  defineProps<{
    /** 当前分数（0–5，0.5 粒度；0 = 没有评价） */
    value: number
    /** 可点态：点选后抛 update:value（0 表示清空） */
    interactive?: boolean
    /** 可点但暂时不能改（未入库 / 正在保存） */
    disabled?: boolean
    /** 星星尺寸（px）；默认 14，与作品信息页标题行一致 */
    size?: number
  }>(),
  { value: 0, interactive: false, disabled: false, size: 14 },
)

const emit = defineEmits<{ 'update:value': [value: number] }>()

/** hover 预览：可点态下鼠标悬停时先亮到那一档，移出恢复真实值 */
const hoverValue = ref<number | null>(null)

/** 显示用的分数：可点态且正在 hover 时用预览值，否则用真实值 */
const displayValue = computed(() => {
  const raw = hoverValue.value !== null ? hoverValue.value : props.value
  return Math.min(5, Math.max(0, raw))
})

/** 每颗星三态（full / half / empty）；与 WorksPage 原来的口径完全一致 */
const starStates = computed(() =>
  Array.from({ length: 5 }, (_, index) => {
    const filled = Math.min(1, Math.max(0, displayValue.value - index))
    return filled >= 1 ? 'full' : filled >= 0.5 ? 'half' : 'empty'
  }),
)

const ariaLabel = computed(() => {
  if (props.interactive) {
    return props.value > 0 ? `我的评价 ${props.value} 星（可修改）` : '我的评价：未评（可点选评分）'
  }
  return `评分 ${props.value} / 5`
})

const sizeStyle = computed<Record<string, string>>(() => ({
  '--rating-star-size': `${props.size}px`,
}))

/**
 * 点选：值为 0.5 的整数倍；点到与当前相同的值时表示「取消评价」（置 0）。
 * 用户口径：初始 0 = 没有评价，所以必须能退回去。
 */
function pick(next: number) {
  if (props.disabled) return
  const target = Math.min(5, Math.max(0, Math.round(next * 2) / 2))
  const current = Math.round(props.value * 2) / 2
  emit('update:value', target === current ? 0 : target)
}
</script>

<style scoped>
/* 星级统一用黄色（用户 2026-12-02「统一使用黄色」）——
   评分星是"通用语义色"，不跟主题品牌色走。 */
.rating-stars {
  --star-color: #f5b942;
  --rating-star-size: 14px;
  display: inline-flex;
  align-items: center;
  gap: 2px;
}

.rating-star {
  position: relative;
  display: inline-flex;
  width: var(--rating-star-size);
  height: var(--rating-star-size);
  flex-shrink: 0;
  /* ⚠️ 这里**不能**再带 i-ph-star 图标类（mask 会裁剪整个子树，见模板注释）。 */
}

/* 空心星垫底：低对比灰。
   用颜色（而不是 opacity）弱化 —— opacity 会连上面那颗实心星一起变淡。 */
.rating-star__base {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  color: var(--color-text-muted);
}

/* 实心星覆盖在空心星正上方 */
.rating-star__glyph {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  color: var(--star-color);
}

/* 半颗：实心星裁掉右半，露出底下的空心星 */
.rating-star--half .rating-star__glyph {
  clip-path: inset(0 50% 0 0);
}

/* 空星：没有实心层 */
.rating-star:not(.rating-star--full):not(.rating-star--half) .rating-star__glyph {
  display: none;
}

/* ===== 可点态 ===== */
.rating-stars--interactive {
  gap: 4px;
}

.rating-stars--interactive .rating-star {
  /* 可点的星要大一点才好点（默认 14px 只有 7px 半区） */
  width: max(var(--rating-star-size), 16px);
  height: max(var(--rating-star-size), 16px);
}

/* 两层图标都用 100% 撑满父盒（父盒在可点态被放大到 ≥16px，这里不必重复写尺寸） */

/* 热区：盖在图标上，左半 / 右半各占 50%。
   用透明 button 而不是给 span 绑 click —— 原生 button 自带键盘可达与焦点语义。 */
.rating-hit {
  position: absolute;
  top: 0;
  bottom: 0;
  width: 50%;
  padding: 0;
  border: 0;
  background: transparent;
  cursor: pointer;
  z-index: 1;
  -webkit-appearance: none;
  appearance: none;
}

.rating-hit--half {
  left: 0;
}

.rating-hit--full {
  right: 0;
}

.rating-hit:focus-visible {
  outline: 2px solid var(--color-accent, #f5b942);
  outline-offset: 1px;
  border-radius: 2px;
}

.rating-stars--disabled .rating-hit {
  cursor: not-allowed;
}
</style>
