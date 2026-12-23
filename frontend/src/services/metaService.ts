// frontend/src/services/metaService.ts
// 元数据抓取（DLsite）的前端封装。
// 对应后端 internal/service/getMeta/meta_service.go（Wails 服务名 MetaApiService）。
//
// 刻意不加工数据：后端返回什么就透传什么，测试页直接展示原始 JSON，
// 便于对着 DLsite 页面核对解析结果。
//
// 注意：frontend/bindings/ 是 wails3 generate bindings 生成的（已被 .gitignore 忽略），
// 新克隆仓库后必须先跑一次生成命令，否则下面的 import 会解析失败。
import { MetaApiService } from '../../bindings/SilverRoom/internal/service/getMeta'
import type { LibrarySource } from './libraryService'

/** 统一多源匹配的单个候选（后端 SourceSearchItem） */
export interface SourceMatchItem {
  id: string
  name: string
  cover?: string
}

/** 统一多源搜索响应（后端 SourceSearchResult；所有来源同一种形状） */
export interface SourceSearchResponse {
  source: string
  query: string
  page: number
  pageCount: number
  perPage: number
  total: number
  results: SourceMatchItem[]
}

/** 手动搜索输入解析（后端 SourceInputInfo）：是不是该来源的编号、归一化后的编号 */
export interface SourceInputInfo {
  source: string
  input: string
  isId: boolean
  id?: string
}

/** 后端返回的作品数据（DLsiteWork 的 json 形态）。字段与后端 json tag 一一对应。 */
export interface WorkMeta {
  id: string
  name: string
  alternateId?: string
  maker?: string
  makerId?: string
  series?: string
  seriesId?: string
  workType?: string
  ageRating?: string
  fileFormats?: string[]
  fileSize?: string
  releaseDate?: string
  price?: string
  currency?: string
  priceUntil?: string
  rating?: string
  ratingCount?: string
  /**
   * 网上缓存评分（2026-12-03）：库里 library_works.web_rating 的值，0–5。
   * 与上面的 rating / ratingCount（raw_json 里的商店原始字符串）是同一件事的
   * **规范化版本**：前端星级一律用它，免得两处口径不一致。
   * 0 = 还没有抓到。
   */
  webRating?: number
  /** 网上缓存的评价条数（web_rating_count） */
  webRatingCount?: number
  /**
   * 用户自定义评价（2026-12-03 用户要求：作品信息页「网上评分的左边」再加一份可点的）。
   * 0–5、0.5 一档，**0 = 没有评价**（初始值就是 0）。只由用户点星写入，
   * 重新抓取元数据不会覆盖它。
   */
  userRating?: number
  coverUrl?: string
  summary?: string
  /**
   * 短评（2026-12-02 用户要求「下短评」）：用户自己给这部作品写的一句话评价。
   * 存在 raw_json 的 review 键里，由「编辑」页写入（走 UpdateMeta 打补丁），
   * 与商店抓来的 rating / ratingCount 是两回事，重新抓取元数据不会覆盖它。
   */
  review?: string
  tags?: string[]
  outline?: Array<{ label: string; value: string }>
  sourceUrl?: string
  fetchedAt?: string
  /** Steam 源专有：商店条目的原始类型（game/dlc/tool…），入库前据此跳过非游戏 */
  steamType?: string
  /** 作品页画廊的大图（第一张是封面，之后是预览图 1..N；DLsite 源才有） */
  previewImages?: string[]
  /** Steam 源专有：完整 appdetails 原始数据（背景图 / 截图也在这里） */
  steam?: Record<string, unknown>
  /** VNDB 源专有：VN 本体原始数据 + 发行列表 + 角色列表（详情页附加区块读取） */
  vndb?: VndbVn
  vndbReleases?: VndbRelease[]
  vndbCharacters?: VndbCharacter[]
  /** Hikarinagi 源专有：本体原始数据 + 角色/制作人员/关联作品/开发商/发行商（详情页附加区块读取） */
  hikarinagi?: Record<string, unknown>
  hikarinagiCharacters?: HikarinagiCharacterEntry[]
  hikarinagiStaff?: HikarinagiStaffEntry[]
  hikarinagiRelations?: HikarinagiRelationEntry[]
  hikarinagiDevelopers?: HikarinagiDeveloper[]
  hikarinagiProducers?: HikarinagiProducerEntry[]
  /** VNDB 原始平均分（未加权，0–100）；webRating 用的是贝叶斯 rating/20 */
  averageRating?: number
  [key: string]: unknown
}

/** VNDB 图片对象（封面/截图/角色图共用一部分字段） */
export interface VndbImage {
  id?: string
  url: string
  thumbnail?: string
  dims?: number[]
  sexual?: number
  violence?: number
  votecount?: number
}

export interface VndbDeveloper {
  id: string
  name: string
  original?: string
  type?: string
}

export interface VndbTag {
  id: string
  name: string
  rating: number
  spoiler: number
  category?: string
}

export interface VndbStaff {
  id: string
  aid?: number
  name: string
  original?: string
  role: string
  note?: string
  lang?: string
  gender?: string
}

export interface VndbRelation {
  id: string
  title: string
  alttitle?: string
  relation: string
  relation_official?: boolean
}

export interface VndbExtlink {
  url: string
  label: string
  name?: string
  id?: unknown
}

export interface VndbVn {
  id: string
  title: string
  alttitle?: string
  aliases?: string[]
  olang?: string
  devstatus?: number
  released?: string | null
  languages?: string[]
  platforms?: string[]
  image?: VndbImage | null
  length?: number | null
  length_minutes?: number | null
  length_votes?: number
  description?: string | null
  average?: number | null
  rating?: number | null
  votecount?: number
  screenshots?: VndbImage[]
  tags?: VndbTag[]
  developers?: VndbDeveloper[]
  relations?: VndbRelation[]
  staff?: VndbStaff[]
  extlinks?: VndbExtlink[]
}

export interface VndbReleaseLanguage {
  lang: string
  title?: string
  latin?: string
  mtl?: boolean
  main?: boolean
}

export interface VndbRelease {
  id: string
  title: string
  alttitle?: string
  released?: string | null
  languages?: VndbReleaseLanguage[]
  platforms?: string[]
  media?: Array<{ medium: string; qty: number }>
  vns?: Array<{ id: string; rtype?: string }>
  producers?: Array<{ id: string; name: string; developer?: boolean; publisher?: boolean }>
  minage?: number | null
  voiced?: number | null
  engine?: string | null
  resolution?: unknown
  notes?: string | null
  gtin?: string | null
  catalog?: string | null
  official?: boolean | null
  has_ero?: boolean | null
  extlinks?: VndbExtlink[]
}

export interface VndbCharacterTrait {
  id: string
  name: string
  spoiler: number
  lie?: boolean
}

export interface VndbCharacter {
  id: string
  name: string
  original?: string
  aliases?: string[]
  description?: string | null
  image?: VndbImage | null
  blood_type?: string | null
  height?: number | null
  weight?: number | null
  bust?: number | null
  waist?: number | null
  hips?: number | null
  cup?: string | null
  age?: number | null
  birthday?: number[] | null
  sex?: string[] | null
  gender?: string[] | null
  vns?: Array<{ id: string; role?: string; spoiler?: number }>
  traits?: VndbCharacterTrait[]
}

/** Hikarinagi 媒体对象（封面 / 截图 / 角色图 / 厂商 logo 共用） */
export interface HikarinagiMedia {
  url: string
  width?: number
  height?: number
  thumb_hash?: string
  kind?: string
  language?: string
  sexual?: number
  violence?: number
  votes?: number
}

export interface HikarinagiEntityRef {
  id: number
  name: string
  trans_name?: string
  image?: HikarinagiMedia | null
}

export interface HikarinagiCharacterEntry {
  role?: string
  character: HikarinagiEntityRef
  actors?: HikarinagiEntityRef[]
}

export interface HikarinagiStaffEntry {
  code?: string
  role?: string
  person: HikarinagiEntityRef
}

export interface HikarinagiRelationEntry {
  relation?: string
  galgame: {
    id: number
    origin_title?: string
    trans_title?: string
    nsfw?: boolean
    release_date?: string | null
    release_date_precision?: string | null
    covers?: HikarinagiMedia[]
  }
}

export interface HikarinagiProducerEntry {
  code?: string
  note?: string
  role?: string
  producer: HikarinagiEntityRef
}

export interface HikarinagiDeveloper {
  id: number
  name: string
  aliases?: string[]
  country?: string
  established?: string | null
  established_precision?: string | null
  intro?: string | null
  trans_intro?: string | null
  en_intro?: string | null
  logo?: HikarinagiMedia | null
  note?: string
  organization_type?: string | null
  type?: string | null
  website?: string | null
}

export interface SearchCandidate {
  id: string
  name: string
  cover?: string
}

export interface SearchResponse {
  query: string
  /** "id" = 按编号精确抓取（work 有值）；"keyword" = 按名字模糊搜索（只有 results） */
  kind: string
  matched: boolean
  message?: string
  work?: WorkMeta
  results?: SearchCandidate[] | null
  /** 当前页（从 1 开始） */
  page?: number
  /** DLsite 搜索的总页数（后端从分页块解析） */
  pageCount?: number
  /** 每页条数（DLsite 固定 30，改 per_page 无效） */
  perPage?: number
  /** 搜索结果总数（页面 data-search-result-count，精确值） */
  total?: number
}

export interface DownloadResult {
  id: string
  /** 相对工作目录的目录名，固定为 covers */
  dir: string
  /** 相对路径，如 covers/RJ01721474_cover.webp */
  path: string
  /** 实际绝对位置，方便对照 */
  absPath: string
  bytes: number
  suffix: string
  coverUrl: string
}

/** Steam 店铺搜索的一条候选（storesearch 最多返回 10 条） */
export interface SteamSearchItem {
  /** appid（后端转成字符串，与作品编号同一口径） */
  id: string
  name: string
  cover?: string
  /** 已格式化的价格（¥108.00）；免费/未定价时为空 */
  price?: string
  /** storesearch 的 type（基本都是 app） */
  type?: string
}

export interface SteamSearchResponse {
  query: string
  total: number
  items: SteamSearchItem[]
}

/** VNDB 搜索候选（Kana /vn 搜索结果） */
export interface VndbSearchItem {
  id: string
  name: string
  alttitle?: string
  cover?: string
  released?: string
  rating?: number
  votecount?: number
  developer?: string
}

export interface VndbSearchResponse {
  query: string
  page: number
  pageCount: number
  perPage: number
  total: number
  results: VndbSearchItem[]
}

/** 「文件夹名 → appid」的匹配结果（matched=false 表示没猜出来，不是错误） */
export interface SteamMatch {
  matched: boolean
  appId?: string
  name?: string
  cover?: string
}

/** Steam 评价汇总（GetItems 的 reviews.summary_filtered，label 已本地化） */
export interface SteamReviewSummary {
  count: number
  percentPositive: number
  score?: number
  label?: string
}

/** Steam 公告（date 是 Unix 秒） */
export interface SteamNewsItem {
  gid: string
  title: string
  url: string
  author?: string
  date: number
  feedlabel?: string
}

/** /works「Steam 动态」：评价汇总 + 在线人数 + 最近公告（三项各自可能缺失） */
export interface SteamStats {
  id: string
  reviews?: SteamReviewSummary
  players?: number
  news?: SteamNewsItem[]
  fetchedAt?: string
}

/** cache/ 目录的占用统计（设置页「清理缓存」旁边显示用） */
export interface CacheInfo {
  /** 缓存目录的绝对路径（只作提示，界面上不强制显示） */
  dir: string
  /** 文件数 */
  files: number
  /** 总字节数 */
  bytes: number
}

/** 手动清理缓存的结果 */
export interface ClearCacheResult {
  /** 这次删掉的文件数 */
  files: number
  /** 这次删掉的字节数 */
  bytes: number
  /** 删完还剩几个（正常为 0；有文件删不掉时才是非 0） */
  rest: number
}

/** 辅助函数：确保返回值不为 null（绑定层会返回 `T | null`） */
function ensure<T>(value: T | null | undefined, message: string): T {
  if (value === null || value === undefined) {
    throw new Error(message)
  }
  return value
}

export const metaApi = {
  /**
   * 关键词含 RJ/RE/VJ 编号 → 精确抓详情；否则模糊搜索返回候选。
   * page = 第几页（DLsite 每页固定 30 条，翻到哪页才取哪页，结果总数因此不受 30 限制）。
   */
  async searchWorks(keyword: string, page = 1): Promise<SearchResponse> {
    return ensure(await MetaApiService.SearchWorks(keyword, page), '搜索返回为空')
  },

  /** 只抓一个作品：workId 优先，否则按 keyword 搜到最匹配的再抓 */
  async fetchWork(keyword: string, workId = ''): Promise<WorkMeta> {
    return ensure<WorkMeta>(await MetaApiService.FetchWork({ keyword, workId }), '未返回作品数据')
  },

  /** 图片落地目录的绝对路径 */
  async coversDir(): Promise<string> {
    return (await MetaApiService.CoversDir()) ?? 'covers'
  },

  /**
   * 搜索结果缩略图：后端把它缓存到工作目录的 `cache/`（目录不存在会建），返回 data URL。
   * 已缓存过的作品不会重复联网；拿不到图时返回空串（列表退回远程直链）。
   * source 用于区分不同来源的编号（缓存文件名带来源前缀，避免同编号串图）。
   */
  async cacheCover(workId: string, coverUrl: string, source: LibrarySource = 'dlsite'): Promise<string> {
    return (await MetaApiService.CacheCoverForSource(source, workId, coverUrl)) ?? ''
  },

  /**
   * 扫描 `cache/` 的占用（文件数 + 字节）。设置页进入时调一次，显示在「清理缓存」旁边。
   * 后端只做一次目录遍历，不联网；目录不存在就是 0。
   */
  async cacheInfo(): Promise<CacheInfo> {
    const raw = (await MetaApiService.CacheInfo()) as Partial<CacheInfo> | null
    return { dir: raw?.dir ?? '', files: raw?.files ?? 0, bytes: raw?.bytes ?? 0 }
  },

  /**
   * 手动清空 `cache/`（目录保留），返回删掉的文件数与字节数。
   * 与退出时的自动清理共用后端同一份删除逻辑，区别只是会把"删了多少"报回来。
   */
  async clearCache(): Promise<ClearCacheResult> {
    const raw = (await MetaApiService.ClearCache()) as Partial<ClearCacheResult> | null
    return { files: raw?.files ?? 0, bytes: raw?.bytes ?? 0, rest: raw?.rest ?? 0 }
  },

  /**
   * 统一的多源搜索（手动搜索用，2026-12-17 第 3 条）：
   * 按来源注册表搜索候选，返回统一结构（分页信息各来源各自给出）。
   */
  async searchSource(source: LibrarySource, keyword: string, page = 1): Promise<SourceSearchResponse> {
    const raw = (await MetaApiService.SearchSource(source, keyword, page)) as Partial<SourceSearchResponse> | null
    return {
      source: raw?.source ?? source,
      query: raw?.query ?? keyword,
      page: Math.max(1, raw?.page ?? page),
      pageCount: Math.max(1, raw?.pageCount ?? 1),
      perPage: raw?.perPage ?? 0,
      total: raw?.total ?? 0,
      results: (raw?.results ?? []) as SourceMatchItem[],
    }
  },

  /**
   * 解析手动搜索输入：由后端该来源的 adapter 判断是不是编号（如 DLsite 的 RJ…、
   * Steam 的纯数字 appid、VNDB 的 v17 / 纯数字）。是编号则返回归一化后的 id。
   */
  async resolveSourceInput(source: LibrarySource, input: string): Promise<SourceInputInfo> {
    const raw = (await MetaApiService.ResolveSourceInput(source, input)) as Partial<SourceInputInfo> | null
    return {
      source: raw?.source ?? source,
      input: raw?.input ?? input,
      isId: Boolean(raw?.isId),
      id: raw?.id ?? '',
    }
  },

  /**
   * 统一的多源匹配（扫描添加用，2026-12-17 第 3 条）：
   * 后端按注册表里的来源 adapter 做「名字 → 最像的一个候选」；匹配不到返回 null。
   * 新增数据源只要后端注册 adapter，这里不用改。
   */
  async matchSource(source: LibrarySource, keyword: string): Promise<SourceMatchItem | null> {
    const raw = (await MetaApiService.MatchSource(source, keyword)) as Partial<SourceMatchItem> | null
    if (!raw || !raw.id) return null
    return { id: String(raw.id), name: raw.name ?? '', cover: raw.cover ?? '' }
  },

  /** 按名字搜索 Steam 商店（候选最多 10 条，无分页）。 */
  async searchSteam(term: string): Promise<SteamSearchResponse> {
    const raw = (await MetaApiService.SearchSteamWorks(term)) as Partial<SteamSearchResponse> | null
    return {
      query: raw?.query ?? term,
      total: raw?.total ?? 0,
      items: (raw?.items ?? []) as SteamSearchItem[],
    }
  },

  /** 按关键词/编号搜索 VNDB（每页 10 条，带分页信息）。 */
  async searchVndb(keyword: string, page = 1): Promise<VndbSearchResponse> {
    const raw = (await MetaApiService.SearchVndb(keyword, page)) as Partial<VndbSearchResponse> | null
    return {
      query: raw?.query ?? keyword,
      page: raw?.page ?? page,
      pageCount: Math.max(1, raw?.pageCount ?? 1),
      perPage: raw?.perPage ?? 10,
      total: raw?.total ?? 0,
      results: (raw?.results ?? []) as VndbSearchItem[],
    }
  },

  /**
   * 用文件夹名猜 appid（扫描「按文件夹名」时用）。
   * matched=false = 没猜出来，调用方退回 DLsite 名字搜索即可，不要当错误处理。
   */
  async matchSteamApp(folderName: string): Promise<SteamMatch> {
    const raw = (await MetaApiService.MatchSteamAppByFolder(folderName)) as Partial<SteamMatch> | null
    return {
      matched: Boolean(raw?.matched),
      appId: raw?.appId as string | undefined,
      name: raw?.name as string | undefined,
      cover: raw?.cover as string | undefined,
    }
  },

  /** /works 的「Steam 动态」：评价汇总 + 在线人数 + 最近公告（三项各自可能缺失）。 */
  async steamStats(appId: string): Promise<SteamStats> {
    const raw = (await MetaApiService.FetchSteamStats(appId)) as SteamStats | null
    return ensure<SteamStats>(raw, '拿不到 Steam 动态')
  },
}
