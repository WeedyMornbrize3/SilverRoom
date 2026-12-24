// frontend/src/services/libraryService.ts
// 声明文件：类型 + LibraryApi 接口 + 再导出，实现见 ./libraryService.impl.ts。

import type {
  LibraryCollection,
  LibraryHomeShelf,
  LibraryHomeView,
  LibraryWork,
  TagSet,
} from '../../bindings/SilverRoom/internal/model/models.js'
import type {
  HomeShelfCreateRequest,
  SupplementPreview,
  SupplementPreviewField,
} from '../../bindings/SilverRoom/internal/service'
import type { WorkMeta } from './metaService'

export type { LibraryCollection, LibraryHomeShelf, LibraryHomeView, LibraryWork, TagSet }
export type { HomeShelfCreateRequest, SupplementPreview, SupplementPreviewField }

/**
 * 支持的元数据来源：
 *   dlsite（RJ 编号，联网抓页面）/ steam（appid，商店接口 + 本机封面）/ vndb（vndbid，Kana API）/
 *   bangumi（纯数字条目 ID，bgm.tv API；可 OAuth 登录）/ hikarinagi（纯数字 galgame ID，开放 API；应用级 OAuth）。
 */
export type LibrarySource = 'dlsite' | 'steam' | 'vndb' | 'bangumi' | 'hikarinagi'

/**
 * 游玩状态（界面在作品详情 hero 右上角）。
 *
 * 取值与后端 `database.PlayStatus*` 一一对应；**没有"未标记"**：
 * 默认值为 `wishlist`，入库初始值就是 `wishlist`；
 * 前端不显示空状态（老记录读回来由后端归一化成 wishlist）。
 */
export type LibraryPlayStatus = 'wishlist' | 'playing' | 'finished' | 'onhold' | 'dropped'

/**
 * 缓存优先取回来的作品 = 后端抓到的原始 json + 这几个库侧字段。
 * 后端是在同一份 map 上"额外注入"这些键，所以字段与 WorkMeta 兼容。
 */
export interface LibraryMeta extends WorkMeta {
  /** true = 这次没联网，数据来自本地库 */
  cached?: boolean
  workId?: string
  libraryCreatedAt?: string
  libraryUpdatedAt?: string
  coverDir?: string
  coverPath?: string
  coverAbsPath?: string
  coverBytes?: number
  coverSuffix?: string
  /** 库里记录的游戏程序绝对路径（空 = 还没设置；与元数据同表，重新抓取不会丢） */
  monitorPath?: string
  /**
   * 库里记录的启动方式：'' = 还没选过（按来源取默认 ——
   * steam 源走 Steam URL，其它源跑本地 exe）；'steam' / 'exe' = 用户显式选过。
   */
  launchMode?: string
  /**
   * 游玩状态：想玩 / 在玩 / 玩过 / 搁置 / 弃坑。
   * 后端总给一个合法值（老记录归一化成 wishlist），所以这里出现空串只可能是
   * 极老的缓存，渲染时用 normalizePlayStatus 兜底。
   */
  playStatus?: string
  /**
   * 用户自定义评价：0–5、0.5 一档，**0 = 没有评价**。
   * 与 work 上的 userRating 同一个值（后端 decorate 注入）。
   */
  userRating?: number
  /** 网上缓存评分（0–5，0 = 没抓到）+ 评价条数 */
  webRating?: number
  webRatingCount?: number
  /** hero 大图的本地缓存：目录 / 相对路径 / 绝对路径 / 大小 / 后缀 / 来源 URL */
  heroDir?: string
  heroPath?: string
  heroAbsPath?: string
  heroBytes?: number
  heroSuffix?: string
  heroUrl?: string
  /** 上一次退出游戏的时间（入库时 = 添加时间；启动时临时写成启动时间） */
  quitGameTimeStamp?: string
  /** 上一次启动时间（启动时写、退出后保留，动作栏显示） */
  lastLaunchAt?: string
  /** 累计运行总时长（秒） */
  playTimeTotalSeconds?: number
  /**
   * 入库后自动探测存档位置的结果：true = 没找到任何候选，
   * 前端据此提醒用户「打开存档」重新搜索或手动选择。只由 Store 返回时带有。
   */
  saveMissing?: boolean
}

/** 入库时要记录的游戏程序位置：扫描添加会带 exe 或文件夹，手动搜索由用户选 exe */
export interface StoreInOptions {
  /** exe 绝对路径（按 exe 名扫到 / 手动搜索时用户选了程序） */
  monitorPath?: string
  /** 游戏文件夹绝对路径（按文件夹名扫到，后端进文件夹挑主程序） */
  gameFolder?: string
  /** 文件夹名，用来在多个 exe 里挑与它匹配最多的主程序 */
  gameFolderName?: string
  /**
   * 其他来源的匹配结果：入库时用它们补齐主记录缺失字段。
   * 主源优先、只补空值；由扫描流程把同一文件夹匹配到的其他来源行传进来。
   */
  supplements?: { source: LibrarySource; workId: string }[]
}

/**
 * 可自定义的两张图：
 *   cover —— 游戏库卡片封面（详情页 hero 右侧那张竖版小图也用它）
 *   hero  —— 详情页整幅背景大图
 */
export type WorkImageKind = 'cover' | 'hero'

/** setWorkImage 的入参（对应后端 WorkImageRequest） */
export interface SetWorkImageOptions {
  workId: string
  kind: WorkImageKind
  /** 用户选的图片路径；相对路径由后端按工作目录补全成绝对路径 */
  absPath: string
  /**
   * false（默认）= 只把绝对路径写进库当指针，不复制；
   * true = 复制进 covers/ 并替换旧图。
   */
  copyInto?: boolean
  source?: LibrarySource
}

/**
 * setWorkImage 的返回：新的指针字段 + 一张可直接给 <img> 的 data URL。
 *
 * 键名与 LibraryMeta 上的同名（coverDir / heroAbsPath …），前端可以拿它直接覆盖
 * store 里的缓存；DataUrl 那个键只有换图接口会返回（其余接口是另外的方法拿图）。
 */
export interface WorkImageResult {
  workId: string
  source: string
  kind: WorkImageKind
  /** 这次有没有把文件复制进 covers/（false = 只记了路径） */
  copied: boolean
  coverDir?: string
  coverPath?: string
  coverAbsPath?: string
  coverBytes?: number
  coverSuffix?: string
  coverDataUrl?: string
  heroDir?: string
  heroPath?: string
  heroAbsPath?: string
  heroBytes?: number
  heroSuffix?: string
  heroUrl?: string
  heroDataUrl?: string
}

/** setWorkImageData 的入参（对应后端 WorkImageDataRequest）：前端裁剪导出的 data URL */
export interface SetWorkImageDataOptions {
  workId: string
  kind: WorkImageKind
  /** data:image/webp;base64,...（canvas.toDataURL 的结果） */
  dataUrl: string
  source?: LibrarySource
}

/** 游戏库接口（对应后端 LibraryService） */
export interface LibraryApi {
  /** 取一个作品：**缓存优先**（只读）。 */
  fetch(keyword: string, workId?: string, refresh?: boolean, source?: LibrarySource): Promise<LibraryMeta>

  /** 入库：**只有这一步会把作品收进游戏库**。 */
  storeIn(workId: string, options?: StoreInOptions, source?: LibrarySource): Promise<LibraryMeta>

  /** 列出游戏库里已入库的作品（最近入库的在前）；source 传空串 = 所有来源 */
  list(source?: string): Promise<LibraryWork[]>

  /** 保存用户对元数据的修改（/works「编辑」页的「保存」）。 */
  updateMeta(workId: string, fields: Record<string, unknown>, source?: LibrarySource): Promise<LibraryMeta>

  /** 把已入库作品换到新的数据源 / 编号并重新抓取。 */
  changeSource(oldSource: LibrarySource, oldWorkId: string, newSource: LibrarySource, newWorkId: string): Promise<LibraryMeta>

  /** 把用户手动确认的补源候补应用到已入库作品（只补空字段，记 filledFrom）。 */
  applySupplement(options: {
    workId: string
    source?: LibrarySource
    supplementSource: LibrarySource
    supplementWorkId: string
  }): Promise<LibraryMeta>

  /** 补源候选详情预览 —— 只读，不写库。 */
  previewSupplement(options: {
    workId: string
    source?: LibrarySource
    supplementSource: LibrarySource
    supplementWorkId: string
  }): Promise<SupplementPreview>

  /** 给缺封面的作品补封面。 */
  ensureWorkImages(
    workId?: string,
    source?: LibrarySource,
    force?: boolean,
  ): Promise<{ checked: number; filled: number; skipped: number; failed: number; details: string }>

  /** 从游戏库删掉一条记录（磁盘上的图片不动） */
  remove(workId: string, source?: LibrarySource): Promise<void>

  /** 系统「选择文件」对话框，只筛图片（png / jpg / jpeg / webp / bmp / gif）。 */
  pickImageFile(title?: string): Promise<string>

  /** 把用户选中的图片设成某个作品的封面（kind='cover'）或 hero 大图（kind='hero'）。 */
  setWorkImage(options: SetWorkImageOptions): Promise<WorkImageResult>

  /** 保存裁剪后的图片。 */
  setWorkImageData(options: SetWorkImageDataOptions): Promise<WorkImageResult>

  /** 裁剪弹窗的源图。 */
  workImageCropSource(
    workId: string,
    kind: WorkImageKind,
    source?: LibrarySource,
  ): Promise<{ originalUrl: string; currentUrl: string }>

  /** 本地封面的 data URL（base64），给 <img> 直接显示。 */
  coverDataUrl(workId: string, source?: LibrarySource): Promise<string>

  /** hero 大图（data URL）。 */
  heroImage(workId: string, source?: LibrarySource, fallbackUrl?: string): Promise<string>

  /** 一个作品的标签集合（作品详情页那一排 chip 的数据源）。 */
  getTags(workId: string, source?: LibrarySource): Promise<TagSet>

  /** 用整份列表覆盖保存标签（唯一的写标签入口，编辑过程中不写库）。 */
  setTags(workId: string, tags: string[], source?: LibrarySource): Promise<TagSet>

  /** 改一个作品的游玩状态（hero 右上角那颗胶囊点选后调用）。 */
  setPlayStatus(workId: string, status: LibraryPlayStatus, source?: LibrarySource): Promise<LibraryPlayStatus>

  /** 写用户自定义评价（作品信息页那颗可点的星调用）。 */
  setUserRating(workId: string, rating: number, source?: LibrarySource): Promise<number>

  /** 查询收藏状态；暂未实现。 */
  getFavorite(workId: string, source?: LibrarySource): Promise<boolean>

  /** 设置收藏状态；暂未实现。 */
  setFavorite(workId: string, favorite: boolean, source?: LibrarySource): Promise<void>

  /** 列出全部手动收藏库（含成员键）。 */
  listCollections(): Promise<LibraryCollection[]>

  /** 新建手动收藏库。 */
  createCollection(name: string): Promise<LibraryCollection>

  /** 重命名收藏库。 */
  renameCollection(id: number, name: string): Promise<void>

  /** 删除收藏库（成员关系与绑定它的首页陈列架一起删除）。 */
  deleteCollection(id: number): Promise<void>

  /** 用给定成员键整份替换收藏库成员。 */
  setCollectionWorkKeys(id: number, keys: string[]): Promise<LibraryCollection>

  /** 保存收藏库的排序方式、陈列形式与折叠状态。 */
  updateCollectionView(
    id: number,
    sortKey: string,
    sortOrder: string,
    displayForm: string,
    collapsed: boolean,
  ): Promise<void>

  /** 列出首页陈列架。 */
  listHomeShelves(): Promise<LibraryHomeShelf[]>

  /** 在首页添加陈列架：绑定已有收藏库（collectionId >= 0，0 = 我的游戏），或新建收藏库并绑定（newCollectionName） */
  createHomeShelf(req: HomeShelfCreateRequest): Promise<LibraryHomeShelf>

  /** 保存首页陈列架设置（绑定收藏库、排序、折叠、位置）。 */
  updateHomeShelf(shelf: LibraryHomeShelf): Promise<void>

  /** 按给定 id 顺序重排首页陈列架。 */
  reorderHomeShelves(ids: number[]): Promise<void>

  /** 删除首页陈列架（保留收藏库）。 */
  deleteHomeShelf(id: number): Promise<void>

  /** 读取首页视图设置。 */
  getHomeView(): Promise<LibraryHomeView>

  /** 保存首页视图设置。 */
  setHomeView(view: LibraryHomeView): Promise<void>
}

export {
  LIBRARY_SOURCE_BANGUMI,
  LIBRARY_SOURCE_DLSITE,
  LIBRARY_SOURCE_HIKARINAGI,
  LIBRARY_SOURCE_STEAM,
  LIBRARY_SOURCE_VNDB,
  LIBRARY_PLAY_STATUS_DEFAULT,
  LIBRARY_PLAY_STATUS_META,
  LIBRARY_PLAY_STATUSES,
  libraryApi,
  librarySourceLabel,
  normalizePlayStatus,
  playStatusLabel,
} from './libraryService.impl'
