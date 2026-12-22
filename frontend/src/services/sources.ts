// frontend/src/services/sources.ts
//
// 数据源元数据统一表（2026-12-17 用户第 3 / 8 条要求）：
//   - 「未来添加数据源时更新相关逻辑」：界面上的来源名称 / 图标 / 顺序全部从这张表取，
//     以后新增数据源只在这里加一条（并补上后端注册表里的 adapter）即可；
//   - 图标一律用本地资源（src/assets/sources/），由 Vite 打包进应用，
//     运行时不请求网络，也不依赖 iconify 的远程集合；
//   - ★ 2026-12-22：Bangumi / Hikarinagi 改用官网给出的原色图标（见 officialIcons.ts），
//     SourceIcon 对这两个来源渲染 <img>（不改色）；Steam / DLsite / VNDB 保持单色蒙版。
//
// ⚠️ 不要在各组件里再写 `source === 'steam' ? 'Steam' : ...` 的三元判断，
//    统一用这里的 sourceMeta() / sourceLabelOf() / sourceIconOf()。

import dlsiteIcon from '../assets/sources/dlsite.svg'
import steamIcon from '../assets/sources/steam.svg'
import vndbIcon from '../assets/sources/vndb.svg'
import {
  BANGUMI_ICON_DATA_URL,
  HIKARINAGI_ICON_DATA_URL,
} from '../assets/sources/officialIcons'
import type { LibrarySource } from './libraryService'

export interface LibrarySourceMeta {
  /** 后端使用的来源标识（与 database.Source* 一致） */
  value: LibrarySource
  /** 界面显示名 */
  label: string
  /** 本地打包的图标资源 URL */
  icon: string
  /** 图标渲染方式：mask=CSS 蒙版跟随 currentColor（默认）；image=原色 <img> */
  iconMode: 'mask' | 'image'
  /** 显示顺序：主来源在前 */
  order: number
  /** 一句话说明（主数据源选择弹窗里用） */
  description: string
}

export const LIBRARY_SOURCES: readonly LibrarySourceMeta[] = [
  {
    value: 'dlsite',
    label: 'DLsite',
    icon: dlsiteIcon,
    iconMode: 'mask',
    order: 0,
    description: 'RJ / RE / VJ 编号，DLsite 作品页解析',
  },
  {
    value: 'steam',
    label: 'Steam',
    icon: steamIcon,
    iconMode: 'mask',
    order: 1,
    description: 'appid，Steam 商店数据',
  },
  {
    value: 'vndb',
    label: 'VNDB',
    icon: vndbIcon,
    iconMode: 'mask',
    order: 2,
    description: 'vndbid，视觉小说数据库',
  },
  {
    value: 'bangumi',
    label: 'Bangumi',
    icon: BANGUMI_ICON_DATA_URL,
    iconMode: 'image',
    order: 3,
    description: '纯数字条目 ID，bgm.tv 条目数据（OAuth 用户授权读取 NSFW）',
  },
  {
    value: 'hikarinagi',
    label: 'Hikarinagi',
    icon: HIKARINAGI_ICON_DATA_URL,
    iconMode: 'image',
    order: 4,
    description: '纯数字 galgame ID，Hikarinagi 开放 API（OAuth 用户登录）',
  },
]

/** 全部来源标识（按显示顺序） */
export const LIBRARY_SOURCE_VALUES: readonly LibrarySource[] = LIBRARY_SOURCES.map((item) => item.value)

const SOURCE_MAP = new Map<string, LibrarySourceMeta>(
  LIBRARY_SOURCES.map((item) => [item.value, item]),
)

/** 未知来源的兜底元数据（老数据/脏数据不让界面崩） */
const FALLBACK_SOURCE: LibrarySourceMeta = {
  value: 'dlsite',
  label: '未知来源',
  icon: dlsiteIcon,
  iconMode: 'mask',
  order: 99,
  description: '',
}

/** 取一个来源的完整元数据（名称/图标/顺序）；未知来源返回兜底项 */
export function sourceMeta(source: string): LibrarySourceMeta {
  const key = String(source ?? '').trim().toLowerCase()
  return SOURCE_MAP.get(key) ?? FALLBACK_SOURCE
}

/** 来源显示名 */
export function sourceLabelOf(source: string): string {
  return sourceMeta(source).label
}

/** 来源图标资源 URL */
export function sourceIconOf(source: string): string {
  return sourceMeta(source).icon
}
