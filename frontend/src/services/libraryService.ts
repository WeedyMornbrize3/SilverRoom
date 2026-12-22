// frontend/src/services/libraryService.ts
// 游戏库（缓存优先）的前端封装。
// 对应后端 internal/service/library_service.go（Wails 服务名 LibraryService）。
//
// 与 metaService.ts 的分工（很重要，别合并）：
//   metaApi    —— 永远联网。调试页 /testing 用它，为的是核对「后端解析得对不对」。
//   libraryApi —— 缓存优先。作品库 /works 与游戏库 /library 用它：库里有的直接给，
//                 没有才联网；但**抓取不会自动入库**，只有 storeIn() 才写库。
//
// 注意：frontend/bindings/ 是 wails3 generate bindings 生成的（已被 .gitignore 忽略），
// 新克隆仓库后必须先跑一次生成命令，否则下面的 import 会解析失败。
import { LibraryService } from '../../bindings/SilverRoom/internal/service'
import type { LibraryWork, TagSet } from '../../bindings/SilverRoom/internal/model/models.js'
import type { SupplementPreview, SupplementPreviewField } from '../../bindings/SilverRoom/internal/service'
import type { WorkMeta } from './metaService'
import { sourceLabelOf } from './sources'

export type { LibraryWork, TagSet }
export type { SupplementPreview, SupplementPreviewField }

/**
 * 支持的元数据来源：
 *   dlsite（RJ 编号，联网抓页面）/ steam（appid，商店接口 + 本机封面）/ vndb（vndbid，Kana API）/
 *   bangumi（纯数字条目 ID，bgm.tv API；可 OAuth 登录）/ hikarinagi（纯数字 galgame ID，开放 API；应用级 OAuth）。
 */
export type LibrarySource = 'dlsite' | 'steam' | 'vndb' | 'bangumi' | 'hikarinagi'

export const LIBRARY_SOURCE_DLSITE: LibrarySource = 'dlsite'
export const LIBRARY_SOURCE_STEAM: LibrarySource = 'steam'
export const LIBRARY_SOURCE_VNDB: LibrarySource = 'vndb'
export const LIBRARY_SOURCE_BANGUMI: LibrarySource = 'bangumi'
export const LIBRARY_SOURCE_HIKARINAGI: LibrarySource = 'hikarinagi'

/** 来源显示名（界面统一用它，避免各组件各写一套三元判断；元数据在 services/sources.ts） */
export function librarySourceLabel(source: string): string {
  return sourceLabelOf(source)
}

/**
 * 游玩状态（2026-12-03 用户要求，界面在作品详情 hero 右上角）。
 *
 * 取值与后端 `database.PlayStatus*` 一一对应；**没有"未标记"**：
 * 用户明确「默认想玩，必须选一个」，所以入库初始值就是 `wishlist`，
 * 前端也从不显示空状态（老记录读回来由后端归一化成 wishlist）。
 */
export type LibraryPlayStatus = 'wishlist' | 'playing' | 'finished' | 'onhold' | 'dropped'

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
  gamePath?: string
  /**
   * 库里记录的启动方式（2026-11-23）：'' = 还没选过（按来源取默认 ——
   * steam 源走 Steam URL，其它源跑本地 exe）；'steam' / 'exe' = 用户显式选过。
   */
  launchMode?: string
  /**
   * 游玩状态（2026-12-03）：想玩 / 在玩 / 玩过 / 搁置 / 弃坑。
   * 后端总给一个合法值（老记录归一化成 wishlist），所以这里出现空串只可能是
   * 极老的缓存，渲染时用 normalizePlayStatus 兜底。
   */
  playStatus?: string
  /**
   * 用户自定义评价（2026-12-03）：0–5、0.5 一档，**0 = 没有评价**。
   * 与 work 上的 userRating 同一个值（后端 decorate 注入）。
   */
  userRating?: number
  /** 网上缓存评分（0–5，0 = 没抓到）+ 评价条数 */
  webRating?: number
  webRatingCount?: number
  /** hero 大图的本地缓存（2026-11-27）：目录 / 相对路径 / 绝对路径 / 大小 / 后缀 / 来源 URL */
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
   * 入库后自动探测存档位置的结果（2026-12-21）：true = 没找到任何候选，
   * 前端据此提醒用户「打开存档」重新搜索或手动选择。只由 Store 返回时带有。
   */
  saveMissing?: boolean
}

/** 辅助函数：确保返回值不为 null（绑定层会返回 `T | null`） */
function ensure<T>(value: T | null | undefined, message: string): T {
  if (value === null || value === undefined) {
    throw new Error(message)
  }
  return value
}

/** 入库时要记录的游戏程序位置：扫描添加会带 exe 或文件夹，手动搜索由用户选 exe */
export interface StoreInOptions {
  /** exe 绝对路径（按 exe 名扫到 / 手动搜索时用户选了程序） */
  gamePath?: string
  /** 游戏文件夹绝对路径（按文件夹名扫到，后端进文件夹挑主程序） */
  gameFolder?: string
  /** 文件夹名，用来在多个 exe 里挑与它匹配最多的主程序 */
  gameFolderName?: string
  /**
   * 其他来源的匹配结果（2026-12-17 第 3 条）：入库时用它们补齐主记录缺失字段。
   * 主源优先、只补空值；由扫描流程把同一文件夹匹配到的其他来源行传进来。
   */
  supplements?: { source: LibrarySource; workId: string }[]
}

/**
 * 可自定义的两张图（2026-12-13 用户需求①）：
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

export const libraryApi = {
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
   * options 描述「启动位置从哪来」（用户要求入库时就记录 exe）：
   *   - gamePath：按 exe 名扫到 / 手动搜索时用户选了程序 → 直接记录；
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
      gamePath: options.gamePath ?? '',
      gameFolder: options.gameFolder ?? '',
      gameFolderName: options.gameFolderName ?? '',
      supplements: options.supplements ?? [],
    })
    return ensure<LibraryMeta>(result as LibraryMeta | null, '入库失败：后端未返回作品数据')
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
    return ensure<LibraryMeta>(result as LibraryMeta | null, '保存失败：后端未返回作品数据')
  },

  /**
   * #58（2026-12-20）：把已入库作品换到新的数据源 / 编号并重新抓取。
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
    return ensure<LibraryMeta>(result as LibraryMeta | null, '更换数据源失败：后端未返回作品数据')
  },

  /**
   * #67：把用户手动确认的补源候补应用到已入库作品（只补空字段，记 filledFrom）。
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
    return ensure<LibraryMeta>(result as LibraryMeta | null, '补全缺失字段失败：后端未返回作品数据')
  },

  /**
   * #73（2026-12-21）：补源候选详情预览 —— 只读，不写库。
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
   * 给缺封面的作品补封面（2026-12-18）。
   * workId 为空 = 全库扫一遍；force=true = 强制联网重抓元数据（右键「重新获取封面」）。
   * 已有本地封面的作品绝不会被覆盖（用户手动换过的图优先）。
   */
  async ensureWorkImages(
    workId = '',
    source: LibrarySource = LIBRARY_SOURCE_DLSITE,
    force = false,
  ): Promise<{ checked: number; filled: number; skipped: number; failed: number; details: string }> {
    const result = await LibraryService.EnsureWorkImages(workId, source, force)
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
   * 两种落法由 copyInto 决定（用户拍板的需求①）：
   *   - false：不复制，把**绝对路径**写进库当指针 —— 省磁盘，但那张图被移走就失效；
   *   - true ：复制进 covers/ 用规范文件名，并把同一作品的旧图删掉。
   *
   * 返回新指针字段 + 一张可直接给 <img> 的 data URL（coverDataUrl / heroDataUrl）：
   * 换完图要立刻能显示，不能等重新拉整页。
   */
  async setWorkImage(options: SetWorkImageOptions): Promise<WorkImageResult> {
    const result = await LibraryService.SetWorkImage({
      workId: options.workId,
      source: options.source ?? LIBRARY_SOURCE_DLSITE,
      kind: options.kind,
      absPath: options.absPath,
      copyInto: options.copyInto ?? false,
    })
    return ensure<WorkImageResult>(result as WorkImageResult | null, '换图失败：后端未返回结果')
  },

  /**
   * 保存裁剪后的图片（2026-12-19 裁剪功能）：后端会把当前图备份成 covers/ 下的
   * `.orig` 副本，再把裁剪结果写入规范文件名并替换指针（外部原图不删）。
   */
  async setWorkImageData(options: SetWorkImageDataOptions): Promise<WorkImageResult> {
    const result = await LibraryService.SetWorkImageData({
      workId: options.workId,
      source: options.source ?? LIBRARY_SOURCE_DLSITE,
      kind: options.kind,
      dataUrl: options.dataUrl,
    })
    return ensure<WorkImageResult>(result as WorkImageResult | null, '保存裁剪图片失败：后端未返回结果')
  },

  /**
   * 裁剪弹窗的源图（2026-12-19 用户「裁剪添加使用原图裁剪」+「没有在前端看到接口」）：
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
   * 并落盘记账（2026-11-27 用户要求「网络只是兜底」）。因为返回的已经是本地图，
   * <img> 不会再从远程图换成另一张，抖动就没有了。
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
   * 预模糊 hero 图（data URL）：后端把 hero 缓存缩到 480px + 盒式模糊一次，
   * 缓存到 `covers/hero_blur_v4_<source>_<id>_<哈希>.jpg`，之后直接读缓存。
   * 前端所有遮罩层共用这一张图，CSS 不再做 filter: blur —— 滚动时只剩合成。
   * 失败（webp 源 / 没有 hero）返回空串，页面退化为不做遮罩。
   */
  async heroBlur(
    workId: string,
    source: LibrarySource = LIBRARY_SOURCE_DLSITE,
    fallbackUrl = '',
  ): Promise<string> {
    return (await LibraryService.HeroBlur(workId, source, fallbackUrl)) ?? ''
  },

  /**
   * 一个作品的标签集合（作品详情页那一排 chip 的数据源）。
   *
   * 标签本来有两个来源：抓取来的（元数据里的 tags）与用户自己加的。详情页把它们
   * 合成一份列表让用户整理，点「保存」才整体写库 —— 所以这里的语义是"整份"：
   *   - `edited=true`：库里存的就是用户整理后的那一份（重新抓取也不会被冲掉）；
   *   - `edited=false`：还没整理过，`tags` 里只有旧版本逐条加过的标签，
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
    return ensure<TagSet>(await LibraryService.SetTags(workId, source, tags), '保存标签失败：后端未返回结果')
  },

  /**
   * 改一个作品的游玩状态（2026-12-03，hero 右上角那颗胶囊点选后调用）。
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
    return normalizePlayStatus(result)
  },

  /**
   * 写用户自定义评价（2026-12-03，作品信息页那颗可点的星调用）。
   *
   * rating 是 0–5、0.5 一档；**0 = 清空评价**（用户要求初始 0 代表没评价）。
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
    return typeof result === 'number' && Number.isFinite(result) ? result : 0
  },

  // ===== 收藏（预留接口，2026-12-19 用户「收藏功能未来会加 留下 api 空接口 未来实现」）=====
  // 后端 LibraryService.GetFavorite 目前恒返回 false，SetFavorite 返回「收藏功能尚未实现」。
  // 界面上的收藏按钮当前是占位（点击 toast「收藏功能开发中」）；以后实现时替换后端方法体即可。
  async getFavorite(
    workId: string,
    source: LibrarySource = LIBRARY_SOURCE_DLSITE,
  ): Promise<boolean> {
    const result = await LibraryService.GetFavorite(source, workId)
    return result === true
  },

  async setFavorite(
    workId: string,
    favorite: boolean,
    source: LibrarySource = LIBRARY_SOURCE_DLSITE,
  ): Promise<void> {
    await LibraryService.SetFavorite(source, workId, favorite)
  },
}
