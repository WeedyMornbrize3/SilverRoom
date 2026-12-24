// frontend/src/services/libraryService.impl.ts
// 实现文件：声明见 ./libraryService.ts。
// 游戏库（缓存优先）前端封装（Wails 服务 LibraryService）：metaApi 永远联网，libraryApi 缓存优先；抓取不会自动入库，只有 storeIn() 写库。

import { LibraryService } from '../../bindings/SilverRoom/internal/service'
import type {
  LibraryApi,
  LibraryCollection,
  LibraryHomeShelf,
  LibraryHomeView,
  LibraryMeta,
  HomeShelfCreateRequest,
  LibraryPlayStatus,
  LibrarySource,
  LibraryWork,
  SetWorkImageDataOptions,
  SetWorkImageOptions,
  StoreInOptions,
  SupplementPreview,
  TagSet,
  WorkImageKind,
  WorkImageResult,
} from './libraryService'
import { sourceLabelOf } from './sources'
import { emitHostEvent } from '../extensions/plugin/events'

/** 作品数据发生变化后广播插件事件 library.updated（插件未启用时无订阅者，无副作用） */
function emitLibraryUpdated(source: string, workId: string): void {
  emitHostEvent('library.updated', { source, workId })
}

export const LIBRARY_SOURCE_DLSITE: LibrarySource = 'dlsite'
export const LIBRARY_SOURCE_STEAM: LibrarySource = 'steam'
export const LIBRARY_SOURCE_VNDB: LibrarySource = 'vndb'
export const LIBRARY_SOURCE_BANGUMI: LibrarySource = 'bangumi'
export const LIBRARY_SOURCE_HIKARINAGI: LibrarySource = 'hikarinagi'

/** 来源显示名（界面统一用它，避免各组件各写一套三元判断；元数据在 services/sources.ts） */
export function librarySourceLabel(source: string): string {
  return sourceLabelOf(source)
}

/** 入库默认状态：与后端 default 一致，前端在拿不到值时兜底用它 */
export const LIBRARY_PLAY_STATUS_DEFAULT: LibraryPlayStatus = 'wishlist'

/**
 * 五个状态的显示顺序与文案（界面按这个顺序排下拉项）。
 * 单独列出来是因为后端只存英文键，中文文案只在前端存在。
 */
export const LIBRARY_PLAY_STATUSES: ReadonlyArray<{ value: LibraryPlayStatus; label: string }> = [
  { value: 'wishlist', label: '想玩' },
  { value: 'playing', label: '在玩' },
  { value: 'finished', label: '玩过' },
  { value: 'onhold', label: '搁置' },
  { value: 'dropped', label: '弃坑' },
]

/** 游玩状态在富下拉里的图标/说明（封面右键子菜单、hero 状态下拉共用） */
export const LIBRARY_PLAY_STATUS_META: Record<
  LibraryPlayStatus,
  { icon: string; description: string }
> = {
  wishlist: { icon: 'i-lucide-bookmark', description: '计划之后游玩' },
  playing: { icon: 'i-lucide-gamepad-2', description: '正在游玩中' },
  finished: { icon: 'i-lucide-check', description: '已经通关或玩完' },
  onhold: { icon: 'i-lucide-clock', description: '暂时搁置，之后可能继续' },
  dropped: { icon: 'i-lucide-x', description: '不打算继续游玩' },
}

/** 把后端/存档里的任意字符串收窄成合法状态（不认识的一律当作「想玩」） */
export function normalizePlayStatus(value: unknown): LibraryPlayStatus {
  const key = typeof value === 'string' ? value.trim().toLowerCase() : ''
  const found = LIBRARY_PLAY_STATUSES.find((item) => item.value === key)
  return found ? found.value : LIBRARY_PLAY_STATUS_DEFAULT
}

/** 状态的显示文案（未知值按「想玩」显示） */
export function playStatusLabel(status: unknown): string {
  const key = normalizePlayStatus(status)
  return LIBRARY_PLAY_STATUSES.find((item) => item.value === key)?.label ?? '想玩'
}

/** 辅助函数：确保返回值不为 null（绑定层会返回 `T | null`） */
function ensure<T>(value: T | null | undefined, message: string): T {
  if (value === null || value === undefined) {
    throw new Error(message)
  }
  return value
}

export const libraryApi: LibraryApi = {
  /**
   * 取一个作品：**缓存优先**（只读）。
   * refresh = true 表示"我要最新的，别给我缓存"，会跳过本地库直接联网。
   * source = steam 时 workId 是 appid（纯数字），后端走 Steam 商店接口。
   * 注意：这一步**不会**把作品写进游戏库 —— 入库是 `storeIn()` 的事。
   */
  async fetch(
    keyword: string,
    workId = '',
    refresh = false,
    source: LibrarySource = LIBRARY_SOURCE_DLSITE,
  ): Promise<LibraryMeta> {
    const result = await LibraryService.Fetch({
      keyword,
      workId,
      source,
      refresh,
    })
    return ensure<LibraryMeta>(result as LibraryMeta | null, '未返回作品数据')
  },

  /**
   * 入库：**只有这一步会把作品收进游戏库** ——
   * 后端抓文本元数据、把封面（优先 webp）落到 `covers/`、写进 `library_works`。
   * 搜索与打开详情（fetch）都只读不写，所以游戏库里只会出现"点过入库"的作品。
   *
   * options 描述入库时记录的启动位置来源：
   *   - monitorPath：按 exe 名扫到 / 手动搜索时用户选了程序 → 直接记录；
   *   - gameFolder + gameFolderName：按文件夹名扫到 → 后端进文件夹挑主程序；
   *   - 全空：手动搜索且用户取消选择 → 位置留空，第一次启动时再问。
   */
  async storeIn(
    workId: string,
    options: StoreInOptions = {},
    source: LibrarySource = LIBRARY_SOURCE_DLSITE,
  ): Promise<LibraryMeta> {
    const result = await LibraryService.Store({
      workId,
      source,
      monitorPath: options.monitorPath ?? '',
      gameFolder: options.gameFolder ?? '',
      gameFolderName: options.gameFolderName ?? '',
      supplements: options.supplements ?? [],
    })
    const meta = ensure<LibraryMeta>(result as LibraryMeta | null, '入库失败：后端未返回作品数据')
    emitLibraryUpdated(source, workId)
    return meta
  },

  /** 列出游戏库里已入库的作品（最近入库的在前）；source 传空串 = 所有来源 */
  async list(source = ''): Promise<LibraryWork[]> {
    return (await LibraryService.List(source)) ?? []
  },

  /**
   * 保存用户对元数据的修改（/works「编辑」页的「保存」）。
   *
   * 语义是**打补丁**：fields 里只放改过的键（键名即 raw_json 的键），
   * 值传空串 / 空数组 = 清掉这一项。后端会把 raw_json 与对应的公共列一起更新，
   * 封面指针、游戏位置、启动方式不受影响。
   * 只对**已入库**的作品有效（未入库会报错，不会凭空造一条记录）。
   */
  async updateMeta(
    workId: string,
    fields: Record<string, unknown>,
    source: LibrarySource = LIBRARY_SOURCE_DLSITE,
  ): Promise<LibraryMeta> {
    const result = await LibraryService.UpdateMeta({ workId, source, fields })
    const meta = ensure<LibraryMeta>(result as LibraryMeta | null, '保存失败：后端未返回作品数据')
    emitLibraryUpdated(source, workId)
    return meta
  },

  /**
   * 把已入库作品换到新的数据源 / 编号并重新抓取。
   * 抓取字段以新源为准；游玩记录、我的评分、短评、手动改过的字段、本地封面保留。
   */
  async changeSource(
    oldSource: LibrarySource,
    oldWorkId: string,
    newSource: LibrarySource,
    newWorkId: string,
  ): Promise<LibraryMeta> {
    const result = await LibraryService.ChangeSource({
      oldSource,
      oldWorkId,
      newSource,
      newWorkId,
    })
    const meta = ensure<LibraryMeta>(result as LibraryMeta | null, '更换数据源失败：后端未返回作品数据')
    emitLibraryUpdated(newSource, newWorkId)
    emitLibraryUpdated(oldSource, oldWorkId)
    return meta
  },

  /**
   * 把用户手动确认的补源候补应用到已入库作品（只补空字段，记 filledFrom）。
   */
  async applySupplement(options: {
    workId: string
    source?: LibrarySource
    supplementSource: LibrarySource
    supplementWorkId: string
  }): Promise<LibraryMeta> {
    const result = await LibraryService.ApplySupplement({
      workId: options.workId,
      source: options.source ?? LIBRARY_SOURCE_DLSITE,
      supplementSource: options.supplementSource,
      supplementWorkId: options.supplementWorkId,
    })
    const meta = ensure<LibraryMeta>(result as LibraryMeta | null, '补全缺失字段失败：后端未返回作品数据')
    emitLibraryUpdated(options.source ?? LIBRARY_SOURCE_DLSITE, options.workId)
    return meta
  },

  /**
   * 补源候选详情预览 —— 只读，不写库。
   * 返回候选完整详情 + 将补上的字段（willFill）+ 不会覆盖的字段及原因（skipped），
   * 编辑页点候选「详情」时调用；用户确认后才走 applySupplement。
   */
  async previewSupplement(options: {
    workId: string
    source?: LibrarySource
    supplementSource: LibrarySource
    supplementWorkId: string
  }): Promise<SupplementPreview> {
    const result = await LibraryService.PreviewSupplement({
      workId: options.workId,
      source: options.source ?? LIBRARY_SOURCE_DLSITE,
      supplementSource: options.supplementSource,
      supplementWorkId: options.supplementWorkId,
    })
    if (!result) throw new Error('读取补源详情失败：后端未返回结果')
    return result
  },

  /**
   * 给缺封面的作品补封面。
   * workId 为空 = 全库扫一遍；force=true = 强制联网重抓元数据（右键「重新获取封面」）。
   * 已有本地封面的作品绝不会被覆盖（用户手动换过的图优先）。
   */
  async ensureWorkImages(
    workId = '',
    source: LibrarySource = LIBRARY_SOURCE_DLSITE,
    force = false,
  ): Promise<{ checked: number; filled: number; skipped: number; failed: number; details: string }> {
    const result = await LibraryService.EnsureWorkImages(workId, source, force)
    if (workId && result && (result.filled ?? 0) > 0) emitLibraryUpdated(source, workId)
    return (result ?? { checked: 0, filled: 0, skipped: 0, failed: 0, details: '' }) as {
      checked: number
      filled: number
      skipped: number
      failed: number
      details: string
    }
  },

  /** 从游戏库删掉一条记录（磁盘上的图片不动） */
  async remove(workId: string, source: LibrarySource = LIBRARY_SOURCE_DLSITE): Promise<void> {
    await LibraryService.Remove(workId, source)
    emitLibraryUpdated(source, workId)
  },

  /**
   * 系统「选择文件」对话框，只筛图片（png / jpg / jpeg / webp / bmp / gif）。
   *
   * 用户取消返回空串（不是错误）：调用方据此什么都不做。
   * 与 gameApi.pickExecutable 同一个口径，作用域不同 —— 这个框是"为某个作品选一张图"，
   * 所以挂在 LibraryService 上（选完的路径紧接着就是 setWorkImage 的入参）。
   */
  async pickImageFile(title = '选择图片'): Promise<string> {
    return (await LibraryService.PickImageFile(title)) ?? ''
  },

  /**
   * 把用户选中的图片设成某个作品的封面（kind='cover'）或 hero 大图（kind='hero'）。
   *
   * 两种落法由 copyInto 决定：
   *   - false：不复制，把**绝对路径**写进库当指针 —— 省磁盘，但那张图被移走就失效；
   *   - true ：复制进 covers/ 用规范文件名，并把同一作品的旧图删掉。
   *
   * 返回新指针字段 + 一张可直接给 <img> 的 data URL（coverDataUrl / heroDataUrl）：
   * 换完图要立刻能显示，不能等重新拉整页。
   */
  async setWorkImage(options: SetWorkImageOptions): Promise<WorkImageResult> {
    const source = options.source ?? LIBRARY_SOURCE_DLSITE
    const result = await LibraryService.SetWorkImage({
      workId: options.workId,
      source,
      kind: options.kind,
      absPath: options.absPath,
      copyInto: options.copyInto ?? false,
    })
    const image = ensure<WorkImageResult>(result as WorkImageResult | null, '换图失败：后端未返回结果')
    emitLibraryUpdated(source, options.workId)
    return image
  },

  /**
   * 保存裁剪后的图片：后端会把当前图备份成 covers/ 下的
   * `.orig` 副本，再把裁剪结果写入规范文件名并替换指针（外部原图不删）。
   */
  async setWorkImageData(options: SetWorkImageDataOptions): Promise<WorkImageResult> {
    const source = options.source ?? LIBRARY_SOURCE_DLSITE
    const result = await LibraryService.SetWorkImageData({
      workId: options.workId,
      source,
      kind: options.kind,
      dataUrl: options.dataUrl,
    })
    const image = ensure<WorkImageResult>(result as WorkImageResult | null, '保存裁剪图片失败：后端未返回结果')
    emitLibraryUpdated(source, options.workId)
    return image
  },

  /**
   * 裁剪弹窗的源图：
   * 同时返回 originalUrl（.orig 原图备份，没有备份时为空串）与 currentUrl（当前图中的
   * 本地文件，裁剪后就是裁剪结果），前端弹窗里让用户显式选「原图 / 当前图」。
   */
  async workImageCropSource(
    workId: string,
    kind: WorkImageKind,
    source: LibrarySource = LIBRARY_SOURCE_DLSITE,
  ): Promise<{ originalUrl: string; currentUrl: string }> {
    const result = (await LibraryService.WorkImageCropSource(workId, source, kind)) as
      | { originalUrl?: string; currentUrl?: string }
      | null
    return {
      originalUrl: typeof result?.originalUrl === 'string' ? result.originalUrl : '',
      currentUrl: typeof result?.currentUrl === 'string' ? result.currentUrl : '',
    }
  },

  /**
   * 本地封面的 data URL（base64），给 <img> 直接显示。
   * 没有下载过封面 / 文件被删了 → 返回空串（不是错误）。
   */
  async coverDataUrl(workId: string, source: LibrarySource = LIBRARY_SOURCE_DLSITE): Promise<string> {
    return (await LibraryService.CoverDataURL(workId, source)) ?? ''
  },

  /**
   * hero 大图（data URL）：后端**只读 covers/ 里的本地缓存**，本地没有才联网取一张
   * 并落盘记账。因为返回的已经是本地图，<img> 不会再从远程图换成另一张，抖动就没有了。
   *
   * fallbackURL 是前端按元数据算出的首选远程图，只在后端本地完全没有缓存时才会用到
   * （本地有缓存时后端完全忽略它）。
   */
  async heroImage(
    workId: string,
    source: LibrarySource = LIBRARY_SOURCE_DLSITE,
    fallbackUrl = '',
  ): Promise<string> {
    return (await LibraryService.HeroImage(workId, source, fallbackUrl)) ?? ''
  },

  /**
   * 一个作品的标签集合（作品详情页那一排 chip 的数据源）。
   *
   * 标签本来有两个来源：抓取来的（元数据里的 tags）与用户自己加的。详情页把它们
   * 合成一份列表让用户整理，点「保存」才整体写库 —— 所以这里的语义是"整份"：
   *   - `edited=true`：库里存的就是用户整理后的那一份（重新抓取也不会被冲掉）；
   *   - `edited=false`：还没整理过，`tags` 里只有逐条加过的标签，
   *     前端要再与作品自带的 `tags` 合并成初始列表。
   */
  async getTags(workId: string, source: LibrarySource = LIBRARY_SOURCE_DLSITE): Promise<TagSet> {
    return ensure<TagSet>(await LibraryService.GetTags(workId, source), '未返回标签数据')
  },

  /**
   * 用整份列表覆盖保存标签（唯一的写标签入口，编辑过程中不写库）。
   * 返回保存后的集合（后端已清洗、去重），前端据此更新"已保存"基准。
   */
  async setTags(
    workId: string,
    tags: string[],
    source: LibrarySource = LIBRARY_SOURCE_DLSITE,
  ): Promise<TagSet> {
    const tagSet = ensure<TagSet>(await LibraryService.SetTags(workId, source, tags), '保存标签失败：后端未返回结果')
    emitLibraryUpdated(source, workId)
    return tagSet
  },

  /**
   * 改一个作品的游玩状态（hero 右上角那颗胶囊点选后调用）。
   *
   * 只对**已入库**的作品有效（未入库时界面不显示这颗胶囊，后端也会报错）。
   * 返回归一化后的状态；非法取值后端不报错、落到「想玩」。
   * 与标签完全独立：改状态不会动标签，改标签也不会动状态。
   */
  async setPlayStatus(
    workId: string,
    status: LibraryPlayStatus,
    source: LibrarySource = LIBRARY_SOURCE_DLSITE,
  ): Promise<LibraryPlayStatus> {
    const result = await LibraryService.SetPlayStatus(workId, source, status)
    const normalized = normalizePlayStatus(result)
    emitLibraryUpdated(source, workId)
    return normalized
  },

  /**
   * 写用户自定义评价（作品信息页那颗可点的星调用）。
   *
   * rating 是 0–5、0.5 一档；**0 = 清空评价**（初始 0 代表没有评价）。
   * 只改库里的 user_rating 那一列 —— 网上缓存评分（web_rating）与元数据都不受影响。
   * 只对**已入库**的作品有效（未入库时星是只读的，后端也会报错）。
   * 返回后端归一化后的分值（前端据此校正显示）。
   */
  async setUserRating(
    workId: string,
    rating: number,
    source: LibrarySource = LIBRARY_SOURCE_DLSITE,
  ): Promise<number> {
    const result = await LibraryService.SetUserRating(workId, source, rating)
    const saved = typeof result === 'number' && Number.isFinite(result) ? result : 0
    emitLibraryUpdated(source, workId)
    return saved
  },

  // ===== 收藏（预留接口）=====
  // 后端 LibraryService.GetFavorite / SetFavorite 暂未实现。
  // 界面上的收藏按钮为占位（点击 toast「收藏功能开发中」）。
  /** 查询收藏状态；暂未实现。 */
  async getFavorite(
    workId: string,
    source: LibrarySource = LIBRARY_SOURCE_DLSITE,
  ): Promise<boolean> {
    const result = await LibraryService.GetFavorite(source, workId)
    return result === true
  },

  /** 设置收藏状态；暂未实现。 */
  async setFavorite(
    workId: string,
    favorite: boolean,
    source: LibrarySource = LIBRARY_SOURCE_DLSITE,
  ): Promise<void> {
    await LibraryService.SetFavorite(source, workId, favorite)
    emitLibraryUpdated(source, workId)
  },

  // ===== 收藏库与首页陈列架 =====

  async listCollections(): Promise<LibraryCollection[]> {
    const list = await LibraryService.ListCollections()
    return (list ?? []).map((item) => ({
      id: Number(item.id),
      name: item.name ?? '',
      sortKey: item.sortKey ?? 'createdAt',
      sortOrder: item.sortOrder ?? 'desc',
      displayForm: item.displayForm ?? 'grid',
      collapsed: Boolean(item.collapsed),
      workKeys: [...(item.workKeys ?? [])],
      createdAt: item.createdAt ?? '',
    }))
  },

  async createCollection(name: string): Promise<LibraryCollection> {
    const item = ensure(await LibraryService.CreateCollection(name), '新建收藏库失败：后端未返回结果')
    return {
      id: Number(item.id),
      name: item.name ?? '',
      sortKey: item.sortKey ?? 'createdAt',
      sortOrder: item.sortOrder ?? 'desc',
      displayForm: item.displayForm ?? 'grid',
      collapsed: Boolean(item.collapsed),
      workKeys: [...(item.workKeys ?? [])],
      createdAt: item.createdAt ?? '',
    }
  },

  async renameCollection(id: number, name: string): Promise<void> {
    await LibraryService.RenameCollection(id, name)
  },

  async deleteCollection(id: number): Promise<void> {
    await LibraryService.DeleteCollection(id)
  },

  async setCollectionWorkKeys(id: number, keys: string[]): Promise<LibraryCollection> {
    const item = ensure(
      await LibraryService.SetCollectionWorkKeys(id, keys),
      '保存收藏库成员失败：后端未返回结果',
    )
    return {
      id: Number(item.id),
      name: item.name ?? '',
      sortKey: item.sortKey ?? 'createdAt',
      sortOrder: item.sortOrder ?? 'desc',
      displayForm: item.displayForm ?? 'grid',
      collapsed: Boolean(item.collapsed),
      workKeys: [...(item.workKeys ?? [])],
      createdAt: item.createdAt ?? '',
    }
  },

  async updateCollectionView(
    id: number,
    sortKey: string,
    sortOrder: string,
    displayForm: string,
    collapsed: boolean,
  ): Promise<void> {
    await LibraryService.UpdateCollectionView(id, sortKey, sortOrder, displayForm, collapsed)
  },

  async listHomeShelves(): Promise<LibraryHomeShelf[]> {
    const list = await LibraryService.ListHomeShelves()
    return (list ?? []).map((item) => ({
      id: Number(item.id),
      collectionId: Number(item.collectionId),
      sortKey: item.sortKey ?? 'createdAt',
      sortOrder: item.sortOrder ?? 'desc',
      collapsed: Boolean(item.collapsed),
      position: Number(item.position ?? 0),
    }))
  },

  async createHomeShelf(req: HomeShelfCreateRequest): Promise<LibraryHomeShelf> {
    const item = ensure(
      await LibraryService.CreateHomeShelf({
        collectionId: req.collectionId,
        newCollectionName: req.newCollectionName,
      }),
      '添加陈列架失败：后端未返回结果',
    )
    return {
      id: Number(item.id),
      collectionId: Number(item.collectionId),
      sortKey: item.sortKey ?? 'createdAt',
      sortOrder: item.sortOrder ?? 'desc',
      collapsed: Boolean(item.collapsed),
      position: Number(item.position ?? 0),
    }
  },

  async updateHomeShelf(shelf: LibraryHomeShelf): Promise<void> {
    await LibraryService.UpdateHomeShelf({
      id: shelf.id,
      collectionId: shelf.collectionId,
      sortKey: shelf.sortKey,
      sortOrder: shelf.sortOrder,
      collapsed: shelf.collapsed,
      position: shelf.position,
    })
  },

  async deleteHomeShelf(id: number): Promise<void> {
    await LibraryService.DeleteHomeShelf(id)
  },

  async getHomeView(): Promise<LibraryHomeView> {
    const view = ensure(await LibraryService.GetHomeView(), '读取首页视图失败：后端未返回结果')
    return {
      displayForm: view.displayForm ?? 'grid',
      sortKey: view.sortKey ?? 'createdAt',
      sortOrder: view.sortOrder ?? 'desc',
      allSortKey: view.allSortKey ?? 'createdAt',
      allSortOrder: view.allSortOrder ?? 'desc',
    }
  },

  async reorderHomeShelves(ids: number[]): Promise<void> {
    await LibraryService.ReorderHomeShelves(ids)
  },

  async setHomeView(view: LibraryHomeView): Promise<void> {
    await LibraryService.SetHomeView({
      displayForm: view.displayForm,
      sortKey: view.sortKey,
      sortOrder: view.sortOrder,
      allSortKey: view.allSortKey,
      allSortOrder: view.allSortOrder,
    })
  },
}
