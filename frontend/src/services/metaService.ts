// frontend/src/services/metaService.ts
// 声明文件：类型 + MetaApi 接口 + 再导出，实现见 ./metaService.impl.ts。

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
   * 网上缓存评分：库里 library_works.web_rating 的值，0–5。
   * 与上面的 rating / ratingCount（raw_json 里的商店原始字符串）是同一件事的
   * **规范化版本**：前端星级一律用它，免得两处口径不一致。0 = 还没有抓到。
   */
  webRating?: number
  /** 网上缓存的评价条数（web_rating_count） */
  webRatingCount?: number
  /**
   * 用户自定义评价（作品信息页「网上评分的左边」可点的那颗星）。
   * 0–5、0.5 一档，**0 = 没有评价**（初始值就是 0）。只由用户点星写入，
   * 重新抓取元数据不会覆盖它。
   */
  userRating?: number
  coverUrl?: string
  summary?: string
  /**
   * 短评：用户自己给这部作品写的一句话评价。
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

/** 元数据抓取接口（对应后端 MetaApiService） */
export interface MetaApi {
  /** 关键词含 RJ/RE/VJ 编号 → 精确抓详情；否则模糊搜索返回候选。 */
  searchWorks(keyword: string, page?: number): Promise<SearchResponse>

  /** 只抓一个作品：workId 优先，否则按 keyword 搜到最匹配的再抓 */
  fetchWork(keyword: string, workId?: string): Promise<WorkMeta>

  /** 图片落地目录的绝对路径 */
  coversDir(): Promise<string>

  /** 搜索结果缩略图：后端缓存到 cache/ 并返回 data URL。 */
  cacheCover(workId: string, coverUrl: string, source?: LibrarySource): Promise<string>

  /** 扫描 cache/ 的占用（文件数 + 字节）。 */
  cacheInfo(): Promise<CacheInfo>

  /** 手动清空 cache/（目录保留），返回删掉的文件数与字节数。 */
  clearCache(): Promise<ClearCacheResult>

  /** 统一的多源搜索（手动搜索用）。 */
  searchSource(source: LibrarySource, keyword: string, page?: number): Promise<SourceSearchResponse>

  /** 解析手动搜索输入：判断是不是编号并返回归一化后的 id。 */
  resolveSourceInput(source: LibrarySource, input: string): Promise<SourceInputInfo>

  /** 统一的多源匹配（扫描添加用）。 */
  matchSource(source: LibrarySource, keyword: string): Promise<SourceMatchItem | null>

  /** 按名字搜索 Steam 商店（候选最多 10 条，无分页）。 */
  searchSteam(term: string): Promise<SteamSearchResponse>

  /** 按关键词/编号搜索 VNDB（每页 10 条，带分页信息）。 */
  searchVndb(keyword: string, page?: number): Promise<VndbSearchResponse>

  /** 用文件夹名猜 appid（扫描「按文件夹名」时用）。 */
  matchSteamApp(folderName: string): Promise<SteamMatch>

  /** /works 的「Steam 动态」：评价汇总 + 在线人数 + 最近公告（三项各自可能缺失）。 */
  steamStats(appId: string): Promise<SteamStats>
}

export { metaApi } from './metaService.impl'
