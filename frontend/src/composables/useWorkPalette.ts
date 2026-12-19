// frontend/src/composables/useWorkPalette.ts
// 作品详情页的动态配色（2026-12-19 从 views/WorksPage.vue 抽出，用户口径：
// 「work去除玻璃反色 改用hikarinagi的动态配色 遮罩使用现有主题色统一色调」）。
//
// 流程：WorkHero 从 hero 图取平均色 → applyWorkPalette(rgb) → dynamicStyle 算出：
//   --work-dyn-base / --work-dyn-bg / --work-dyn-card / --work-dyn-border
// 页面底色 / 卡片底色 / 边框由动态主色与**当前主题色**混出，换明暗/四色主题时仍跟主题走。
import { computed, ref } from 'vue'

export interface WorkPaletteRgb {
  r: number
  g: number
  b: number
}

/** rgb → 动态主色：保留图片色相，饱和度至少 0.42，亮度夹在 0.34–0.52（与主题混色后不发灰/不刺眼） */
export function dynamicAccentOf(rgb: WorkPaletteRgb): string {
  const r = rgb.r / 255
  const g = rgb.g / 255
  const b = rgb.b / 255
  const max = Math.max(r, g, b)
  const min = Math.min(r, g, b)
  const l = (max + min) / 2
  const d = max - min
  let h = 0
  let s = 0
  if (d > 0) {
    s = l > 0.5 ? d / (2 - max - min) : d / (max + min)
    if (max === r) h = (g - b) / d + (g < b ? 6 : 0)
    else if (max === g) h = (b - r) / d + 2
    else h = (r - g) / d + 4
    h /= 6
  }
  s = Math.min(0.85, Math.max(0.42, s))
  const nl = Math.min(0.52, Math.max(0.34, l))
  const hue2rgb = (p: number, q: number, t: number): number => {
    let x = t
    if (x < 0) x += 1
    if (x > 1) x -= 1
    if (x < 1 / 6) return p + (q - p) * 6 * x
    if (x < 1 / 2) return q
    if (x < 2 / 3) return p + (q - p) * (2 / 3 - x) * 6
    return p
  }
  let rr: number
  let gg: number
  let bb: number
  if (s === 0) {
    rr = gg = bb = nl
  } else {
    const q = nl < 0.5 ? nl * (1 + s) : nl + s - nl * s
    const p = 2 * nl - q
    rr = hue2rgb(p, q, h + 1 / 3)
    gg = hue2rgb(p, q, h)
    bb = hue2rgb(p, q, h - 1 / 3)
  }
  return `rgb(${Math.round(rr * 255)}, ${Math.round(gg * 255)}, ${Math.round(bb * 255)})`
}

export function useWorkPalette() {
  const workPalette = ref<WorkPaletteRgb | null>(null)

  const dynamicStyle = computed<Record<string, string>>(() => {
    const p = workPalette.value
    if (!p) return {}
    // 太暗/近黑的平均色没有色相意义：交回主题色
    if (p.r + p.g + p.b < 36) return {}
    const base = dynamicAccentOf(p)
    const style: Record<string, string> = {
      '--work-dyn-base': base,
      '--work-dyn-bg': `color-mix(in srgb, ${base} 12%, var(--color-bg-primary))`,
      '--work-dyn-card': `color-mix(in srgb, ${base} 8%, var(--color-bg-card))`,
      '--work-dyn-border': `color-mix(in srgb, ${base} 20%, var(--color-border-light))`,
    }
    return style
  })

  /** WorkHero 取到 hero 图平均色后回调（null = 没图/取色失败，回退主题色） */
  function applyWorkPalette(rgb: WorkPaletteRgb | null) {
    workPalette.value = rgb
  }

  function resetWorkPalette() {
    workPalette.value = null
  }

  return { dynamicStyle, applyWorkPalette, resetWorkPalette }
}
