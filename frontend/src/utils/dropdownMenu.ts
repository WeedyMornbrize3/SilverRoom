// frontend/src/utils/dropdownMenu.ts
// 统一下拉浮层的富行渲染（2026-12-15 用户要求：所有下拉浮层样式统一为
// 图标 + 标题 + 说明双行，容器 ~300px 圆角卡片、跟随应用主题）。
//
// naive 的 DropdownOption 没有 description / menuIcon 这些业务字段，所以用
// RichDropdownMeta 附加元数据，再由 renderRichDropdownRow 渲染 label 区域：
//   - 外层 .n-dropdown-option-body / onClick 仍由 naive 负责（不碰 render-option，
//     否则会替换掉承载点击逻辑的节点）；
//   - 样式统一写在 styles/global.css 的 .app-dd-* 与 .n-dropdown-menu 覆盖里。
import { h, type VNodeChild } from 'vue'
import type { DropdownOption } from 'naive-ui'

export interface RichDropdownMeta {
  /** 第二行说明文字（没有时留空） */
  description?: string
  /** 左侧图标底座里的 lucide 类名（i-lucide-*） */
  menuIcon?: string
  /** 危险操作：图标底座/标题用 danger 色 */
  danger?: boolean
  /** 当前选中项：右侧打 ✓（子菜单里表示当前状态/当前启动方式） */
  selected?: boolean
}

/** 把带业务元数据的选项交给 naive（类型层面擦除额外字段） */
export function richOption(
  option: RichDropdownMeta & {
    key: string | number
    label: string
    disabled?: boolean
    children?: DropdownOption[]
  },
): DropdownOption {
  return option as unknown as DropdownOption
}

/** 菜单项 label 的统一渲染：32px 图标底座 + 标题 + 说明 + 选中对勾 */
export function renderRichDropdownRow(option: DropdownOption): VNodeChild {
  const meta = option as unknown as RichDropdownMeta
  const label = typeof option.label === 'string' ? option.label : ''
  return h('div', { class: ['app-dd-row', meta.danger && 'app-dd-row--danger'] }, [
    h('span', { class: 'app-dd-icon', 'aria-hidden': 'true' }, [
      h('span', { class: meta.menuIcon || 'i-lucide-circle' }),
    ]),
    h('div', { class: 'app-dd-text' }, [
      h('span', { class: 'app-dd-title', title: label }, label),
      meta.description
        ? h('span', { class: 'app-dd-desc', title: meta.description }, meta.description)
        : null,
    ]),
    meta.selected
      ? h('span', { class: 'app-dd-check i-lucide-check', 'aria-hidden': 'true' })
      : null,
  ])
}
