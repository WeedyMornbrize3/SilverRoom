// frontend/src/config/brand.ts
// 品牌标识唯一配置点：应用名与侧边栏 logo（由 frontend/src/components/layout/SidebarBrand.vue 读取）。
/** 应用名 */
export const APP_NAME = 'SilverRoom'

/** 自定义 logo 图；留空时使用 LOGO_ICON 的图标图形，非空时优先渲染。LOGO_SRC 可传相对 src 的路径、import 进来的 URL 或 data URI */
export const LOGO_SRC = ''

/** 默认 logo：UnoCSS 图标类名，lucide 的 package（线性 2px，与全站图标同一族） */
export const LOGO_ICON = 'i-lucide-package'

/**
 * logo 盒子边长（px）。20 与卡片标题图标（.icon-md）同尺寸，也与 n-menu 的 iconSize 一致，
 * 品牌区与下面每一行菜单图标一样大。
 */
export const LOGO_SIZE = 20
