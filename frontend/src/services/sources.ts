// frontend/src/services/sources.ts
// 数据源元数据统一表：来源名称、图标、顺序与说明都在这里取，图标用 src/assets/sources/ 本地资源。
// 统一用 sourceMeta() / sourceLabelOf() / sourceIconOf()，不要在组件里手写来源三元判断。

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

const BUILTIN_SOURCES: LibrarySourceMeta[] = [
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
export const LIBRARY_SOURCES: LibrarySourceMeta[] = [...BUILTIN_SOURCES]
export const LIBRARY_SOURCE_VALUES: LibrarySource[] = LIBRARY_SOURCES.map((item) => item.value)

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

/** 注册一个数据源的前端元数据（名称 / 图标 / 说明），供后续插件数据源使用 */
export function registerSourceMeta(meta: LibrarySourceMeta): void {
  if (SOURCE_MAP.has(meta.value)) return
  SOURCE_MAP.set(meta.value, meta)
  LIBRARY_SOURCES.push(meta)
  LIBRARY_SOURCE_VALUES.push(meta.value)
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
