// frontend/src/services/metaService.impl.ts
// 实现文件：声明见 ./metaService.ts。
// 元数据抓取前端封装（Wails 服务 MetaApiService）：后端返回什么就透传什么，测试页直接展示原始 JSON。

import { MetaApiService } from '../../bindings/SilverRoom/internal/service/getMeta'
import type {
  CacheInfo,
  ClearCacheResult,
  MetaApi,
  SearchResponse,
  SourceInputInfo,
  SourceMatchItem,
  SourceSearchResponse,
  SteamMatch,
  SteamSearchResponse,
  SteamSearchItem,
  SteamStats,
  VndbSearchResponse,
  VndbSearchItem,
  WorkMeta,
} from './metaService'
import type { LibrarySource } from './libraryService'

/** 辅助函数：确保返回值不为 null（绑定层会返回 `T | null`） */
function ensure<T>(value: T | null | undefined, message: string): T {
  if (value === null || value === undefined) {
    throw new Error(message)
  }
  return value
}

export const metaApi: MetaApi = {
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
  /**
   * 统一的多源搜索（手动搜索用）：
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
   * 统一的多源匹配（扫描添加用）：
   * 后端按注册表里的来源 adapter 做「名字 → 最像的一个候选」；匹配不到返回 null。
   * 后续增加数据源只要后端注册 adapter，这里不用改。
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
