// frontend/src/stores/metaStore.ts
// 元数据抓取的状态与动作（唯一一份）：搜索候选、当前作品、标签、封面、游玩状态与评价、启动与入库。
// 调试页（components/test/MetaApiTestCard.vue）与 /works 共用同一个 store。

import { defineStore } from 'pinia'
import { computed, ref, watch } from 'vue'
import { metaApi } from '../services/metaService'
import type { DownloadResult, SearchCandidate, SourceSearchResponse, SteamStats, WorkMeta } from '../services/metaService'
import {
  LIBRARY_SOURCE_DLSITE,
  LIBRARY_SOURCE_STEAM,
  LIBRARY_SOURCE_VNDB,
  libraryApi,
} from '../services/libraryService'
import { LIBRARY_SOURCE_VALUES, sourceLabelOf } from '../services/sources'
import type {
  LibraryMeta,
  LibraryPlayStatus,
  LibrarySource,
  WorkImageKind,
} from '../services/libraryService'
import {
  LIBRARY_PLAY_STATUS_DEFAULT,
  normalizePlayStatus,
  playStatusLabel,
} from '../services/libraryService'
import { gameApi } from '../services/gameService'
import type { GameLaunchConfigInput, LibraryLaunchMode } from '../services/gameService'
import { looksLikeWorkId, toMessage } from '../utils/metaFormat'
import { toastError, toastSuccess, toastWarning } from '../utils/toast'

/** 快捷示例：省得每次手打编号（编号精确抓取 + 作品名模糊搜索各来一个） */
export const META_SAMPLES = ['RJ01721474', 'RJ01682332', 'エルフ パラダイス']

export const useMetaStore = defineStore('meta', () => {
  // ===== State =====
  const keyword = ref('')
  const loading = ref(false)
  const downloading = ref(false)
  const error = ref('')
  const status = ref('')
  /** DLsite 被代理/地区拦截时的提示（非空时 App.vue 弹出切换直连/网络设置入口） */
  const blockedMessage = ref('')
  let blockedRetry: (() => void) | null = null
  const work = ref<WorkMeta | null>(null)
  const saved = ref<DownloadResult | null>(null)
  const coversPath = ref('')
  /** 搜索候选的缩略图（编号 → data URL）：来自 workdir 的 cache/，没缓存过才下载 */
  const candidateCovers = ref<Record<string, string>>({})
  /**
   * 手动搜索当前页候选：来源由 manualSearchSource 决定，翻页/搜索都走后端统一的 SearchSource。
   */
  const searchCandidates = ref<SearchCandidate[]>([])
  /** 当前页 / 总页数 / 总数（由后端各来源 adapter 给出；Steam 固定 1 页） */
  const searchPage = ref(1)
  const searchPageCount = ref(1)
  const searchTotal = ref(0)
  /** 这次搜索是否已结束（成功或失败都算；候选区据此结束骨架屏） */
  const searchSettled = ref(false)
  /** 正在取某一页（同一时间只发一个请求） */
  const pageLoading = ref(false)

  /** 当前作品是不是从本地库读出来的（没联网）。详情卡据此显示「缓存」标记 */
  const cached = ref(false)
  /**
   * 当前作品来自哪个源（dlsite / steam）。
   * 入库、启动、标签、封面都要按它取数据 —— 同一个编号在不同来源里是两条库记录，
   * 所以从游戏库点进 /works 时必须把来源带过来（loadById 的第三个参数）。
   */
  const source = ref<LibrarySource>(LIBRARY_SOURCE_DLSITE)
  /** 当前作品在库里的入库 / 更新时间（空 = 不在库里） */
  const libraryUpdatedAt = ref('')
  /** 库里已有这个作品的封面时，后端注入的封面绝对路径（空 = 还没入过库/没下过封面） */
  const coverAbsPath = ref('')
  /**
   * 库里记录的游戏程序绝对路径（空 = 还没设置）。
   * 位置就是 library_works 上的 game_path 列，随 Fetch/Store 的返回一起带回来；
   * 入库后「游戏启动」按钮按它启动，为空时第一次点击会弹系统文件框让用户选 exe。
   */
  const monitorPath = ref('')
  /**
   * 库里记录的启动方式：'' = 没选过（按来源取默认），
   * 'steam' = steam://rungameid/<appid>，'exe' = 本地程序。
   * 与 monitorPath 同表（library_works.launch_mode），随 Fetch/Store 带回来。
   */
  const launchMode = ref<LibraryLaunchMode>('')
  /** 启动程序（launch_path，空 = 跟随监视程序）；与启动设置 tab 双向对应 */
  const launchPath = ref('')
  /** 启动参数（原样传给启动程序） */
  const launchArgs = ref('')
  /** 是否以管理员身份启动（触发 UAC） */
  const runAsAdmin = ref(false)
  /** 启动前 / 退出后脚本位置（.bat / .cmd / .ps1，空 = 未设置） */
  const preLaunchScript = ref('')
  const postExitScript = ref('')
  /**
   * 游玩状态（hero 右上角）：想玩 / 在玩 / 玩过 / 搁置 / 弃坑。
   * 存在 library_works.play_status，与标签完全独立；
   * **永远有一个值**，入库默认 wishlist。只管手动设置，启动游戏 / 累计时长都不自动改它。
   */
  const playStatus = ref<LibraryPlayStatus>(LIBRARY_PLAY_STATUS_DEFAULT)
  /** 正在写状态（胶囊 loading + 防连点） */
  const playStatusSaving = ref(false)
  /**
   * 用户自定义评价（作品信息页**网上评分左边**那颗可点的星）。
   * 存在 library_works.user_rating，0–5、0.5 一档，**0 = 没有评价**（初始值）。
   * 与网上缓存评分（webRating）是两份互不干扰的数据：重抓元数据只改网上那份。
   */
  const userRating = ref(0)
  /** 正在写用户评价（星星 loading + 防连点） */
  const userRatingSaving = ref(false)
  /** 记录的 exe 文件此刻是否还在（进入详情时由后端检测；false = 已删除/变更位置） */
  const monitorPathExists = ref(true)
  /** 生效的启动程序（launchPath 为空时回落 monitorPath）此刻是否还在 */
  const launchPathExists = ref(true)
  /** 游戏此刻是否正在运行（进入详情时检测 + 页面定时轮询） */
  const gameRunning = ref(false)
  /** 正在运行的监视进程 PID（0 = 没在运行 / 未知） */
  const gamePid = ref(0)
  /** 正在查询游戏状态（防轮询重叠） */
  const gameStatusLoading = ref(false)
  /** exe 不存在时的提示文案（提示游戏已删除或变更位置） */
  const gameWarning = ref('')
  /** 正在启动游戏（按钮 loading + 防连点） */
  const launching = ref(false)
  /**
   * 当前作品的标签列表（**编辑稿**）：抓取来的 tags 与用户自己加的标签合成一份，
   * 删/增都只改这里，点「保存」才整体写进后端 work_tags 表。
   */
  const tagList = ref<string[]>([])
  /** 上一次写入数据库的那份（或刚载入时的初始列表）；与 tagList 不同 = 有未保存改动 */
  const tagSaved = ref<string[]>([])
  /** 库里存的是不是用户整理过的整份列表（false = 只有逐条加的标签） */
  const tagsEdited = ref(false)
  const tagsSaving = ref(false)
  const tagError = ref('')
  /** 正在保存「编辑」页的元数据修改（保存按钮 loading + 防连点） */
  const metaSaving = ref(false)

  /** 搜索/入库结果的附加提示（某个来源失败但整体还有结果、或需要用户注意的说明） */
  const searchNotice = ref('')
  /** 手动搜索选定的数据源（选定后只搜该源） */
  const manualSearchSource = ref<LibrarySource>(LIBRARY_SOURCE_DLSITE)
  /**
   * 手动搜索是否正在进行（候选区据此判断「还在路上」）。
   * 不复用 loading：loading 也被按编号精确抓取 / 打开详情用，
   * 那些场景不该让候选区闪一下「搜索中…」。
   */
  const multiSearching = ref(false)
  /** 手动搜索里哪几路失败了（候选区据此显示「失败」而不是「0」） */
  const searchFailed = ref<Record<string, boolean>>({})

  /** /works「Steam 动态」：评价汇总 + 在线人数 + 最近公告（只有 Steam 源才有） */
  const steamStats = ref<SteamStats | null>(null)
  const steamStatsLoading = ref(false)
  /**
  /**
   * 详情页 hero 大图（data URL）：后端只读 covers/ 的本地缓存，
   * 本地没有才联网取一张并落盘。页面只渲染这一张，不会先挂远程图再换成另一张。
   * 空串 = 没有 hero 图（页面退成渐变底，不影响文字与操作）。
   */
  const heroSrc = ref('')

  /** 上一次启动时间（ISO；空 = 还没启动过）——动作栏「上次启动时间」 */
  const lastLaunchAt = ref('')
  /** 累计运行总时长（秒，含当前正在跑的这一段）——动作栏「运行总时长」 */
  const playTimeTotalSeconds = ref(0)
  /** 上一次退出游戏的时间（入库时 = 添加时间）；目前只随库记录一起带回来备查 */
  const quitGameTimeStamp = ref('')

  /** 后端返回的完整结构（原样展示，调试页用） */
  const raw = ref<unknown>(null)
  /** covers/ 绝对路径是否已读过（只在第一次进页面时问一次后端） */
  const coversLoaded = ref(false)

  // ===== Getters =====
  const rawJson = computed(() => (raw.value === null ? '' : JSON.stringify(raw.value, null, 2)))
  /** 已加载的候选（当前手动搜索页；/works 左侧「是否已有结果」也看它） */
  const candidates = computed(() => searchCandidates.value)
  const hasResult = computed(() => work.value !== null || candidates.value.length > 0)
  /**
   * 是否已入库：库里已经有这个作品的封面文件（打开页面时后端经 coverAbsPath 告知），
   * 或本次会话刚点过入库（saved），或后端带了库里这条记录的更新时间（libraryUpdatedAt）。
   * 按钮据此从「入库」切换成「游戏启动」（不再有禁用态）。
   * 判定刻意不用"在游戏库里"：元数据随抓取就可能已有缓存行，按此判定按钮永远不可点。
   * 带 libraryUpdatedAt 是因为 Steam 游戏可能本机没有 librarycache 封面，此时 coverAbsPath 为空。
   */
  const stored = computed(
    () => Boolean(saved.value) || Boolean(coverAbsPath.value) || Boolean(libraryUpdatedAt.value),
  )
  /**
   * 生效的启动方式：
   *   - 用户显式选过（库里 launch_mode 非空）就用它；
   *   - 否则按来源取默认 —— Steam 源走 steam://rungameid/<appid>，DLsite 源只能跑本地 exe。
   */
  const effectiveLaunchMode = computed<Exclude<LibraryLaunchMode, ''>>(() => {
    if (launchMode.value === 'steam' || launchMode.value === 'exe') return launchMode.value
    return source.value === LIBRARY_SOURCE_STEAM ? 'steam' : 'exe'
  })
  /** 当前是否「通过 Steam 启动」（决定按钮提示、是否还需要本地 exe） */
  /**
   * 启动按钮是否该禁用：exe 方式下已经记了位置、但 exe 文件不存在了（被删除或移走）。
   * Steam 方式不需要本地 exe（游戏装没装、装在哪由 Steam 客户端管），所以不禁用。
   */
  /** 生效的启动目标：本地方式下优先 launch_path，空则回落监视程序 */
  const launchTarget = computed(() => launchPath.value || monitorPath.value)
  const launchBlocked = computed(
    () =>
      stored.value &&
      effectiveLaunchMode.value === 'exe' &&
      Boolean(launchTarget.value) &&
      !launchPathExists.value,
  )
  /**
   * 标签是否有未保存的改动（决定「保存」按钮显不显示）。
   * 按**完整列表**比较而不是集合：调换顺序也算改动（顺序就是保存顺序）。
   */
  const tagsDirty = computed(() => {
    if (tagList.value.length !== tagSaved.value.length) return true
    return tagList.value.some((tag, i) => tag !== tagSaved.value[i])
  })

  /**
   * 首选的**远程** hero 图（只作为后端联网兜底用的 fallbackURL）：
   *   - Steam 源：商店接口的预览图（截图 → background_raw → background → 16:9 封面），
   *     后端会先尝试本机 Steam 客户端缓存里的本地 hero，本地没有才用这里的 URL；
   *   - DLsite 源：画廊的**第二张**预览图（第一张是游戏库卡片封面，见
   *     getFromDlsite.go 的 previewImages）。
   * 旧缓存没有预览图列表时，从封面 URL 推一张 `_img_smp1` 兜底。
   * 页面不直接渲染这个 URL：<img> 只用后端缓存的 heroSrc。
   */
  const heroFallbackUrl = computed(() => {
    const current = work.value
    if (!current) return ''
    const previews = Array.isArray(current.previewImages) ? current.previewImages : []

    if (source.value === LIBRARY_SOURCE_STEAM) {
      const steam = (current.steam ?? {}) as Record<string, unknown>
      const screenshots = Array.isArray(steam.screenshots)
        ? (steam.screenshots as Array<Record<string, unknown>>)
        : []
      // 没有本地 hero 时用 api 获取的预览图填充：预览图 = 商店截图，
      // 比 page_bg_raw 更像"游戏画面"；background* 放在截图之后兜底，最后才是 16:9 header 封面。
      // 只取第一张截图作为 hero 候选。
      const url = firstImageUrl([
        screenshots.length ? screenshots[0].path_full : undefined,
        steam.background_raw,
        steam.background,
        ...previews,
      ])
      return url || current.coverUrl || ''
    }

    // VNDB：screenshots 第一张作为首选 hero（没有截图才回落封面）
    if (source.value === LIBRARY_SOURCE_VNDB) {
      if (previews.length > 0) return previews[0]
      return current.coverUrl || ''
    }

    // DLsite：第二张预览图作背景；只有一张预览图时就用它
    if (previews.length > 1) return previews[1]
    if (previews.length === 1) return previews[0]
    return deriveDlsitePreviewUrl(current.coverUrl) || current.coverUrl || ''
  })

  /**
   * 让后端把当前作品的 hero 大图准备成本地缓存。
   *
   * 只在换作品/换来源时取一次；后端命中缓存时完全不联网，本地不存在才下载到 covers/ 缓存。
   */
  let heroToken = 0
  async function refreshHero() {
    const current = work.value
    const token = ++heroToken
    if (!current) {
      heroSrc.value = ''
      return
    }
    const fallback = heroFallbackUrl.value
    try {
      const hero = await libraryApi.heroImage(current.id, source.value, fallback)
      if (token !== heroToken || work.value?.id !== current.id) return
      heroSrc.value = hero
    } catch {
      if (token === heroToken) heroSrc.value = ''
    }
  }

  // 换作品 / 换来源时重新准备 hero。先清空再取：不会把上一部的图留在页面上。
  watch(
    () => [work.value?.id ?? '', source.value] as const,
    () => {
      heroSrc.value = ''
      if (work.value) void refreshHero()
    },
    { immediate: true },
  )

  // ===== 一次性反馈 =====
  // 分工：
  //   · fail  → 错误，弹 toast；
  //   · note  → 例行状态（搜索了几条、按编号命中、从缓存读取…），只写 status 不弹；
  //   · done  → 非编辑类的成功（入库 / 启动 / 换程序 / 切启动方式），只写 status 不弹，
  //             页面本身的状态变化（按钮变「运行中」、库状态变已入库）就是反馈；
  //   · 只有「删除成功 / 编辑保存（saveMeta / saveTags）/ 换图成功」这三类会弹成功 toast。
  /** 判断错误是否是「DLsite 被重定向回首页」的代理/地区拦截 */
  function isBlockedMessage(message: string): boolean {
    return message.includes('重定向回首页') || message.includes('代理或地区限制拦截')
  }

  function fail(message: string, retry?: () => void) {
    error.value = message
    if (isBlockedMessage(message)) {
      blockedMessage.value = message
      blockedRetry = retry ?? null
    }
    toastError(message)
  }

  /** 关闭拦截提示（不重试） */
  function dismissBlocked() {
    blockedMessage.value = ''
    blockedRetry = null
  }

  /** 重试被拦截的请求（通常由「切换为直接连接并重试」触发） */
  function retryBlocked() {
    const retry = blockedRetry
    blockedMessage.value = ''
    blockedRetry = null
    retry?.()
  }

  function note(message: string) {
    status.value = message
  }

  function done(message: string) {
    status.value = message
  }

  // ===== Actions =====

  /**
   * 清空上一次的结果。
   * keepCandidates = 保留候选列表：作品库里是「左边详情 / 右边候选栏」，
   * 点候选换作品时列表得留着，否则一点就空了，没法连着看下一部。
   */
  function clearResult(opts: { keepCandidates?: boolean } = {}) {
    work.value = null
    saved.value = null
    error.value = ''
    status.value = ''
    raw.value = null
    cached.value = false
    libraryUpdatedAt.value = ''
    coverAbsPath.value = ''
    monitorPath.value = ''
    launchMode.value = ''
    launchPath.value = ''
    launchArgs.value = ''
    runAsAdmin.value = false
    preLaunchScript.value = ''
    postExitScript.value = ''
    playStatus.value = LIBRARY_PLAY_STATUS_DEFAULT
    playStatusSaving.value = false
    userRating.value = 0
    userRatingSaving.value = false
    monitorPathExists.value = true
    launchPathExists.value = true
    gameRunning.value = false
    gamePid.value = 0
    gameStatusLoading.value = false
    gameWarning.value = ''
    launching.value = false
    tagList.value = []
    tagSaved.value = []
    tagsEdited.value = false
    tagsSaving.value = false
    tagError.value = ''
    metaSaving.value = false
    searchNotice.value = ''
    steamStats.value = null
    steamStatsLoading.value = false
    heroSrc.value = ''
    // 换作品时作废还在飞的那次 hero 请求（回来也不往新页面上贴）
    heroToken += 1
    lastLaunchAt.value = ''
    playTimeTotalSeconds.value = 0
    quitGameTimeStamp.value = ''
    if (!opts.keepCandidates) {
      searchCandidates.value = []
      searchPage.value = 1
      searchPageCount.value = 1
      searchTotal.value = 0
      searchSettled.value = false
      searchFailed.value = {}
      candidateCovers.value = {}
    }
  }

  /**
   * 搜索：关键词含 RJ/RE/VJ 编号走精确抓取（缓存优先，库里有的不打网络），
   * 否则走模糊搜索（一定联网）。refresh = true 时跳过本地库强制联网（调试页用）。
   *
   * **返回"这次是否真的发起了搜索"**：空关键词只提示、不搜索（返回 false）。
   * 调用方不能只看 `work` 判断要不要跳详情页 —— store 里还留着上一次的 work，
   * 必须靠这个布尔值把关。
   */
  async function runSearch(query?: string, refresh = false): Promise<boolean> {
    const q = (query ?? keyword.value).trim()
    if (!q) {
      // 搜索栏为空时点「搜索」只提示「搜索栏不能为空」，不做任何跳转
      fail('搜索栏不能为空')
      return false
    }
    keyword.value = q
    source.value = LIBRARY_SOURCE_DLSITE
    manualSearchSource.value = LIBRARY_SOURCE_DLSITE
    searchToken += 1
    clearResult()
    loading.value = true
    try {
      if (looksLikeWorkId(q)) {
        const data = await libraryApi.fetch(q, '', refresh)
        applyWork(data)
        status.value = cached.value
          ? `按编号 ${data.id} 从本地库读取（缓存）`
          : `按编号 ${data.id} 精确抓取成功（还没入库，点「入库」才收进游戏库）`
        note(status.value)
        return true
      }
      const resp = await metaApi.searchWorks(q, 1)
      raw.value = resp
      status.value = resp.message ?? ''
      if (status.value) note(status.value)
      searchCandidates.value = (resp.results ?? []).map((item) => ({
        id: item.id,
        name: item.name,
        cover: item.cover ?? '',
      }))
      searchPage.value = 1
      searchPageCount.value = Math.max(1, resp.pageCount ?? 1)
      searchTotal.value = resp.total ?? 0
      searchSettled.value = true
      void loadCandidateCovers(searchCandidates.value)
      // 模糊搜索命中单个作品时后端也会带上 work
      if (resp.work) applyWork(resp.work)
      return true
    } catch (err) {
      fail(toMessage(err), () => {
        void runMultiSearch(keyword.value)
      })
      return false
    } finally {
      loading.value = false
    }
  }

  /** 切换手动搜索的数据源：切源清空上一源的结果。 */
  function setManualSearchSource(src: LibrarySource) {
    if (!LIBRARY_SOURCE_VALUES.includes(src)) return
    if (manualSearchSource.value === src) return
    manualSearchSource.value = src
    clearResult()
  }

  /** 把后端统一搜索结果写进 store（当前来源那一页）；所有来源的候选缩略图都走后端缓存 */
  function applySearchResult(src: LibrarySource, resp: SourceSearchResponse) {
    searchCandidates.value = (resp.results ?? []).map((item) => ({
      id: item.id,
      name: item.name,
      cover: item.cover ?? '',
    }))
    searchPage.value = Math.max(1, resp.page || 1)
    searchPageCount.value = Math.max(1, resp.pageCount || 1)
    searchTotal.value = resp.total || searchCandidates.value.length
    searchSettled.value = true
    void loadCandidateCovers(searchCandidates.value, src)
  }

  /**
   * 手动搜索（游戏库「添加游戏 → 手动搜索」）：完全走数据源注册表。
   *   ① 后端 ResolveSourceInput 判断输入是不是当前来源的编号（RJ… / appid / v17）；
   *      是 → 按编号精确抓详情（缓存优先），命中就直接进 /works；
   *   ② 否则 MetaApiService.SearchSource 按名字搜当前来源第 1 页候选（分页信息由后端给）。
   *
   * 后续增加数据源只需后端注册 adapter + 前端 sources.ts 加一条，这里不用改。
   * 返回值语义与 runSearch 一致：true = 这次真的发起了请求（空关键词只提示、不搜索）。
   */
  async function runMultiSearch(query?: string): Promise<boolean> {
    const q = (query ?? keyword.value).trim()
    if (!q) {
      error.value = '搜索栏不能为空'
      return false
    }
    keyword.value = q
    const chosen = manualSearchSource.value
    source.value = chosen
    const token = ++searchToken
    clearResult()
    searchFailed.value = { [chosen]: false }
    searchSettled.value = false
    loading.value = true
    multiSearching.value = true
    try {
      const resolved = await metaApi.resolveSourceInput(chosen, q)
      if (token !== searchToken) return false
      if (resolved.isId && resolved.id) {
        multiSearching.value = false
        const data = await libraryApi.fetch('', resolved.id, false, chosen)
        if (token !== searchToken) return false
        searchSettled.value = true
        applyWork(data)
        status.value = cached.value
          ? `按编号 ${data.id} 从本地库读取（缓存）`
          : `按编号 ${data.id} 精确抓取成功（还没入库，点「入库」才收进游戏库）`
        note(status.value)
        return true
      }
      const resp = await metaApi.searchSource(chosen, q, 1)
      if (token !== searchToken) return false
      applySearchResult(chosen, resp)
      if (!searchCandidates.value.length) {
        fail('没有搜索到结果')
      } else {
        status.value = `${sourceLabelOf(chosen)} 搜索：第 ${searchPage.value} / ${searchPageCount.value} 页，共 ${searchTotal.value} 条`
        note(status.value)
      }
      return true
    } catch (err) {
      if (token === searchToken) {
        searchFailed.value = { ...searchFailed.value, [chosen]: true }
        fail(toMessage(err), () => {
          void runMultiSearch(q)
        })
      }
      return false
    } finally {
      if (token === searchToken) {
        loading.value = false
        multiSearching.value = false
        searchSettled.value = true
      }
    }
  }

  /**
   * 读当前作品的「Steam 动态」：评价汇总 / 在线人数 / 最近公告（后端一次取回）。
   * 只有 Steam 源才有；失败就留空（详情页照常显示，不打断浏览）。
   */
  async function loadSteamStats() {
    const current = work.value
    if (!current || source.value !== LIBRARY_SOURCE_STEAM) {
      steamStats.value = null
      return
    }
    if (steamStatsLoading.value) return
    steamStatsLoading.value = true
    try {
      const stats = await metaApi.steamStats(current.id)
      // 期间换作品了：丢弃旧响应
      if (work.value?.id !== current.id || source.value !== LIBRARY_SOURCE_STEAM) return
      steamStats.value = stats
    } catch {
      steamStats.value = null
    } finally {
      steamStatsLoading.value = false
    }
  }

  /** 把取回来的作品塞进 state（同时记住"这是不是缓存"） */
  function applyWork(data: WorkMeta) {
    const meta = data as LibraryMeta
    // 换作品前记一下是谁：同一个作品重新 apply（比如刚点完「入库」）时下面要保住未保存的标签
    const previousId = work.value?.id
    work.value = data
    raw.value = data
    cached.value = Boolean(meta.cached)
    libraryUpdatedAt.value = meta.libraryUpdatedAt ?? ''
    coverAbsPath.value = meta.coverAbsPath ?? ''
    // 游戏启动位置就在库记录上（与元数据同表），随 Fetch/Store 一起带回来。
    // 先按"文件存在/未运行"占位，避免按钮闪一下禁用态；紧接着再问后端真实状态。
    monitorPath.value = meta.monitorPath ?? ''
    const storedMode = (meta.launchMode ?? '').toLowerCase()
    launchMode.value = storedMode === 'steam' || storedMode === 'exe' ? storedMode : ''
    const extra = meta as unknown as Record<string, unknown>
    launchPath.value = typeof extra.launchPath === 'string' ? extra.launchPath : ''
    launchArgs.value = typeof extra.launchArgs === 'string' ? extra.launchArgs : ''
    runAsAdmin.value = Boolean(extra.runAsAdmin)
    preLaunchScript.value = typeof extra.preLaunchScript === 'string' ? extra.preLaunchScript : ''
    postExitScript.value = typeof extra.postExitScript === 'string' ? extra.postExitScript : ''
    // 游玩状态随库记录一起带回来（后端归一化过，老记录读回来就是「想玩」）。
    // 未入库的作品没有库记录，这里拿到的是兜底默认值；hero 右上角按 stored 决定显不显示。
    playStatus.value = normalizePlayStatus(meta.playStatus)
    // 用户自定义评价（0 = 没评价）：后端每次都带回来；取不到就按 0（没评）
    userRating.value = Number.isFinite(meta.userRating) ? Number(meta.userRating) : 0
    monitorPathExists.value = Boolean(monitorPath.value)
    launchPathExists.value = Boolean(launchPath.value || monitorPath.value)
    gameRunning.value = false
    gamePid.value = 0
    gameWarning.value = ''
    // 游玩统计随库记录一起带回来（动作栏「上次启动时间 / 运行总时长」先用它，
    // 紧接着 refreshGameStatus 会用后端的实时值覆盖）
    lastLaunchAt.value = meta.lastLaunchAt ?? ''
    playTimeTotalSeconds.value = meta.playTimeTotalSeconds ?? 0
    quitGameTimeStamp.value = meta.quitGameTimeStamp ?? ''
    // 进入相关界面时先检测 exe 是否存在、游戏是否在运行
    void refreshGameStatus()
    // 标签跟着作品走：换作品时重新拉一份（抓取标签 + 库里保存过的整理结果）。
    // 同一个作品重新 apply（例如刚点完「入库」）且手上还有没保存的标签改动时跳过，
    // 否则那点编辑会被服务器状态覆盖掉。
    if (previousId !== data.id || !tagsDirty.value) void loadTags(data.id)
    // Steam 源额外取「评价 / 在线人数 / 公告」（DLsite 分支里直接清空）
    void loadSteamStats()
    // hero 大图与遮罩由 watch(work.id, source) 统一触发 refreshHero，
    // 这里不再单独清 / 取（换作品时 watch 会先清空再取，不会把上一部的图贴过来）。
    // 命中的作品从当前页候选里剔除（避免点完详情后列表里还留着它）
    if (work.value) {
      const id = work.value.id
      searchCandidates.value = searchCandidates.value.filter((c) => c.id !== id)
    }
  }

  /**
   * 点候选的「详情」：按编号精确抓（保留候选列表，方便连着换）。
   * refresh = true 时跳过本地库，强制联网重新抓一份（并覆盖库里的旧数据）。
   * fromSource 把「从哪个来源点进来的」带进来（游戏库卡片 / 扫描结果行都知道来源）；
   * 不传就沿用当前来源（例如 /works 里的「重新抓取」按钮）。
   * **不写回 keyword**：搜索框只反映用户自己输入过的内容。打开一个作品（尤其从游戏库
   * 点封面进来）不该把 RJ 编号灌进搜索框，否则下次弹搜索窗会莫名带着一串编号。
   */
  async function loadById(id: string, refresh = false, fromSource?: LibrarySource) {
    if (fromSource) source.value = fromSource
    clearResult({ keepCandidates: true })
    loading.value = true
    try {
      const data = await libraryApi.fetch('', id, refresh, source.value)
      applyWork(data)
      status.value = cached.value
        ? `按编号 ${id} 从本地库读取（缓存）`
        : `按编号 ${id} 精确抓取成功（还没入库，点「入库」才收进游戏库）`
      note(status.value)
    } catch (err) {
      fail(toMessage(err), () => {
        void loadById(id, refresh, fromSource)
      })
    } finally {
      loading.value = false
    }
  }

  /**
   * 载入候选缩略图：后端把图缓存到 workdir 的 cache/（目录不存在会建，已缓存则不联网），
   * 返回 data URL。失败就留空 —— 列表会退回远端直链，加载不出来时显示占位图。
   * 所有来源统一走后端缓存。
   */
  async function loadCandidateCovers(list: SearchCandidate[], src: LibrarySource = manualSearchSource.value) {
    const pending = list.filter((c) => c.cover && !candidateCovers.value[c.id])
    if (!pending.length) return
    const entries = await Promise.all(
      pending.map(async (c) => {
        try {
          return [c.id, await metaApi.cacheCover(c.id, c.cover ?? '', src)] as const
        } catch {
          return [c.id, ''] as const
        }
      }),
    )
    const next = { ...candidateCovers.value }
    for (const [id, url] of entries) if (url) next[id] = url
    candidateCovers.value = next
  }

  /** 搜索代次：换关键词/换来源后，旧的翻页响应不能写进新的候选里 */
  let searchToken = 0

  /** 翻当前来源的页（页码由后端统一返回；各来源每页条数不同也没关系） */
  async function setSearchPage(page: number) {
    const next = Math.min(Math.max(1, Math.floor(page)), searchPageCount.value)
    if (next === searchPage.value) return
    const token = searchToken
    const src = manualSearchSource.value
    pageLoading.value = true
    try {
      const resp = await metaApi.searchSource(src, keyword.value, next)
      if (token !== searchToken) return
      applySearchResult(src, resp)
    } catch (err) {
      if (token === searchToken) fail(toMessage(err))
    } finally {
      if (token === searchToken) pageLoading.value = false
    }
  }

  /** 点示例：填进输入框再搜一次（调试页传 refresh=true 走真联网） */
  function searchBySample(sample: string, refresh = false) {
    void runSearch(sample, refresh)
  }

  /**
   * 入库（作品库 /works 与调试页的「入库」按钮）：**只有这一步会把作品收进游戏库** ——
   * 后端抓文本元数据、把封面（优先 webp）落到 covers/ 并记账，返回带 cover_* 的完整数据。
   * 搜索、打开详情都只读不写，所以游戏库里只会出现点过入库的作品。
   *
   * 手动搜索入库不弹 exe 选择框：沿用已有位置，否则留空；需要计时/启动时到作品页点「选择游戏程序」或首次启动时再选。
   */
  async function storeIn() {
    const current = work.value
    if (!current || stored.value || downloading.value) return
    downloading.value = true
    error.value = ''
    try {
      // 手动搜索入库不再弹 exe 选择框：沿用已有位置，否则留空（之后在作品页/首次启动时再选）。
      const pickedPath = monitorPath.value && monitorPathExists.value ? monitorPath.value : ''
      const data = await libraryApi.storeIn(current.id, { monitorPath: pickedPath }, source.value)
      applyWork(data)
      saved.value = {
        id: data.id,
        dir: data.coverDir ?? '',
        path: data.coverPath ?? '',
        absPath: data.coverAbsPath ?? '',
        bytes: data.coverBytes ?? 0,
        suffix: data.coverSuffix ?? '',
        coverUrl: data.coverUrl ?? '',
      }
      if (data.coverAbsPath) coverAbsPath.value = data.coverAbsPath
      if (source.value === LIBRARY_SOURCE_STEAM) {
        status.value = pickedPath
          ? `已入库：${data.id}（元数据已载入数据库，封面存到 covers/；默认通过 Steam 启动，已记录本地程序可切换）`
          : `已入库：${data.id}（元数据已载入数据库，封面存到 covers/；启动默认通过 Steam）`
      } else {
        status.value = pickedPath
          ? `已入库：${data.id}（元数据已载入数据库，封面存到 covers/，游戏位置已记录）`
          : `已入库：${data.id}（元数据已载入数据库，封面存到 covers/；未记录游戏位置，启动时会再让你选）`
      }
      // 找不到监控 exe / 存档位置要提醒用户去作品页手动处理。
      const manualNotes: string[] = []
      if (source.value === LIBRARY_SOURCE_STEAM && !data.monitorPath) {
        manualNotes.push('未找到用于计时的游戏程序，请到作品页点「选择游戏程序」手动指定')
      }
      if (data.saveMissing) {
        manualNotes.push('未找到存档位置，可到作品页点「打开存档」重新搜索或手动选择')
      }
      if (manualNotes.length) {
        toastWarning('入库成功，但需要手动设置', { description: manualNotes.join('；') })
      }
      done(status.value)
    } catch (err) {
      fail(`入库失败：${toMessage(err)}`, () => {
        void storeIn()
      })
    } finally {
      downloading.value = false
    }
  }

  /**
   * 查询当前作品的游戏状态：exe 是否还在、是否正在运行。
   *
   * 进入作品详情时调一次；页面打开期间定时轮询（游戏启动/退出要能实时反映到
   * 「游戏启动 ↔ 运行中」）。exe 不存在时给一句提示，启动按钮由 `launchBlocked` 禁用。
   * 状态是附加信息，查询失败不打扰用户（保留上一次状态）。
   */
  async function refreshGameStatus(): Promise<void> {
    const current = work.value
    // 只要求已入库：Steam 方式没记本地 exe 时也要轮询（动作栏的上次启动时间 /
    // 运行总时长来自 Status，不能因为"没有本地程序"就不刷新）。
    if (!current || !stored.value || gameStatusLoading.value) return
    if (typeof document !== 'undefined' && document.hidden) return

    gameStatusLoading.value = true
    try {
      const status = await gameApi.status(current.id, source.value)
      if (work.value?.id !== current.id) return // 期间换作品了，丢弃旧响应
      monitorPath.value = status.monitorPath ?? ''
      monitorPathExists.value = status.monitorExists
      launchPath.value = status.launchPath ?? ''
      launchPathExists.value = status.launchExists
      launchArgs.value = status.launchArgs ?? ''
      runAsAdmin.value = Boolean(status.runAsAdmin)
      preLaunchScript.value = status.preLaunchScript ?? ''
      postExitScript.value = status.postExitScript ?? ''
      gameRunning.value = status.running
      gamePid.value = status.pid ?? 0
      // 游玩统计以后端为准（总时长里含当前正在跑的这一段，5 秒轮询能看到它在涨）
      lastLaunchAt.value = status.lastLaunchAt ?? ''
      playTimeTotalSeconds.value = status.playTimeTotalSeconds ?? 0
      quitGameTimeStamp.value = status.quitGameTimeStamp ?? ''
      // 生效方式以后端为准（默认值已按来源解析）：切换过方式后状态轮询也能对齐
      const reportedMode = (status.launchMode ?? '').toLowerCase()
      if (reportedMode === 'steam' || reportedMode === 'exe') launchMode.value = reportedMode
      // Steam 方式不依赖本地 exe：没装/换了目录都不该提示"程序已被删除"
      const warning =
        effectiveLaunchMode.value === 'steam' || status.launchExists || !launchTarget.value
          ? ''
          : '启动程序已被删除或移动了位置，请到「启动设置」重新选择启动程序'
      // 只在「从无到有」时提示一次，别让 5 秒轮询反复弹同一条
      if (warning && warning !== gameWarning.value) {
        toastError('游戏程序不可用', { description: warning })
      }
      gameWarning.value = warning
    } catch {
      // 静默：轮询偶尔失败不该弹错误打断浏览
    } finally {
      gameStatusLoading.value = false
    }
  }

  /**
   * 「游戏启动」按钮：用库里记录的位置启动游戏。
   *
   * 没有位置（老数据 / 手动搜索入库）时弹系统文件框选一次 exe，存好再启动；
   * 已经记录位置 → 直接启动。exe 不存在的禁用态由 `launchBlocked` 在按钮层挡掉。
   */
  async function launchGame(): Promise<void> {
    const current = work.value
    if (!current || !stored.value || launching.value || launchBlocked.value) return
    launching.value = true
    error.value = ''
    status.value = ''
    try {
      let result = await gameApi.launch(current.id, source.value)
      // 只有 exe 方式才需要"第一次先选程序"；Steam 方式不需要本地 exe
      if (result.missing && effectiveLaunchMode.value === 'exe') {
        const picked = await gameApi.pickExecutable(`选择「${current.name}」的游戏程序`)
        if (!picked) return // 用户取消：什么都不做
        const savedPath = await gameApi.setMonitorPath(current.id, picked, source.value)
        monitorPath.value = savedPath.path
        monitorPathExists.value = true
        launchPathExists.value = true
        result = await gameApi.launch(current.id, source.value)
      }
      if (!result.started) throw new Error(result.message || '启动失败')
      if (result.monitorPath) {
        monitorPathExists.value = true
      }
      if (result.launchPath && result.monitorPath) launchPathExists.value = true
      gameRunning.value = result.running
      gameWarning.value = ''
      status.value = result.message || `已启动游戏：${result.launchPath || result.monitorPath}`
      done(status.value)
      // 稍后复核一次（进程可能秒退；Steam 方式下 Steam 客户端拉起游戏也需要几秒）
      void refreshGameStatus()
    } catch (err) {
      fail(`启动游戏失败：${toMessage(err)}`)
      // 启动失败可能正是因为 exe 变了，刷新状态让按钮/提示回到真实情况
      void refreshGameStatus()
    } finally {
      launching.value = false
    }
  }

  /** 更换游戏程序（已经设置过位置、但选错了 exe / 换了安装目录时用；选择框沿用原来的） */
  async function changeMonitorPath(): Promise<void> {
    const current = work.value
    if (!current || !stored.value || launching.value) return
    error.value = ''
    try {
      const picked = await gameApi.pickExecutable(`选择「${current.name}」的游戏程序`)
      if (!picked) return
      const savedPath = await gameApi.setMonitorPath(current.id, picked, source.value)
      monitorPath.value = savedPath.path
      monitorPathExists.value = true
      launchPathExists.value = true
      gameRunning.value = false
      gameWarning.value = ''
      status.value = `已记录游戏位置：${savedPath.path}`
      done(status.value)
      void refreshGameStatus()
    } catch (err) {
      fail(`设置游戏位置失败：${toMessage(err)}`)
    }
  }

  /**
   * 切换启动方式（Steam 源作品才有两种可选）：
   *   - 'steam'：写库后下次启动跑 steam://rungameid/<appid>；
   *   - 'exe'：还没记录本地程序时先弹系统文件框选一次 exe（取消则保持原样），再写库。
   * 只改「下次怎么启动」，不会顺手启动游戏。
   */
  async function setGameLaunchMode(mode: 'steam' | 'exe'): Promise<void> {
    const current = work.value
    if (!current || !stored.value || launching.value) return
    // 已经在目标方式上（且 exe 方式下已经有程序）就不必重复写库
    if (effectiveLaunchMode.value === mode && (mode === 'steam' || Boolean(monitorPath.value))) return

    error.value = ''
    try {
      if (mode === 'exe' && !monitorPath.value) {
        const picked = await gameApi.pickExecutable(`选择「${current.name}」的游戏程序`)
        if (!picked) return // 用户取消：保持原启动方式
        const savedPath = await gameApi.setMonitorPath(current.id, picked, source.value)
        monitorPath.value = savedPath.path
        monitorPathExists.value = true
        launchPathExists.value = true
        gameWarning.value = ''
      }
      const state = await gameApi.setLaunchMode(current.id, mode, source.value)
      const reported = (state.mode ?? '').toLowerCase()
      launchMode.value = reported === 'steam' || reported === 'exe' ? reported : mode
      status.value =
        mode === 'steam'
          ? `启动方式已切换：通过 Steam 启动（steam://rungameid/${current.id}）`
          : `启动方式已切换：本地程序启动（${monitorPath.value}）`
      done(status.value)
      void refreshGameStatus()
    } catch (err) {
      fail(`切换启动方式失败：${toMessage(err)}`)
    }
  }

  /**
   * 保存「启动设置」tab 的整份配置（方式 / 启动程序 / 参数 / 监视程序 / 管理员 / 脚本）。
   * 成功后用后端归一化结果回填，并刷新运行状态；失败提示并返回 false。
   */
  async function saveLaunchConfig(config: GameLaunchConfigInput): Promise<boolean> {
    const current = work.value
    if (!current || !stored.value) return false
    try {
      const state = await gameApi.updateLaunchConfig(current.id, config, source.value)
      launchPath.value = state.launchPath ?? ''
      launchArgs.value = state.launchArgs ?? ''
      monitorPath.value = state.monitorPath ?? ''
      runAsAdmin.value = Boolean(state.runAsAdmin)
      preLaunchScript.value = state.preLaunchScript ?? ''
      postExitScript.value = state.postExitScript ?? ''
      const reported = (state.mode ?? '').toLowerCase()
      if (reported === 'steam' || reported === 'exe') launchMode.value = reported
      launchPathExists.value = true
      monitorPathExists.value = Boolean(monitorPath.value)
      await refreshGameStatus()
      done('启动设置已保存')
      return true
    } catch (err) {
      fail(`保存启动设置失败：${toMessage(err)}`)
      return false
    }
  }

  /**
   * 切换游玩状态（hero 右上角胶囊点选后调用）。
   *
   * 规则：
   *   - 五个状态必须选一个，没有"未标记"，所以这里不接受空值；
   *   - **只对手动操作生效**：启动游戏、累计时长都不会调它；
   *   - 只对已入库的作品有效（未入库时后端会报错，胶囊本身也不显示）。
   * 失败时把状态回滚成改之前的值，界面上那颗胶囊不会停在错的位置。
   */
  async function setPlayStatus(next: LibraryPlayStatus): Promise<void> {
    const current = work.value
    if (!current || !stored.value || playStatusSaving.value) return
    const target = normalizePlayStatus(next)
    const previous = playStatus.value
    if (target === previous) return

    error.value = ''
    // 先乐观改本地（点下去就变），失败再回滚 —— 写库是本地 SQLite，正常几毫秒
    playStatus.value = target
    playStatusSaving.value = true
    try {
      const saved = await libraryApi.setPlayStatus(current.id, target, source.value)
      if (work.value?.id !== current.id) return // 期间换作品了：别把结果贴到别的作品上
      playStatus.value = saved
      status.value = `游玩状态已改为「${playStatusLabel(saved)}」`
      note(status.value)
    } catch (err) {
      if (work.value?.id === current.id) playStatus.value = previous
      fail(`修改游玩状态失败：${toMessage(err)}`)
    } finally {
      playStatusSaving.value = false
    }
  }

  /**
   * 写用户自定义评价（作品信息页那颗可点的星）。
   *
   * 规则：
   *   - 0 = 清空（再点一次同一个档位就是取消评价，与初始 0 代表没有评价一致）；
   *   - 0.5 一档，最多 5 星（后端 NormalizeUserRating 还会再收一次）；
   *   - 只对**已入库**的作品有效（未入库时星是只读的）；
   *   - 与网上缓存评分完全独立：这条路径只写 user_rating。
   * 乐观更新 + 失败回滚，与 setPlayStatus 同一套写法。
   */
  async function setUserRating(next: number): Promise<void> {
    const current = work.value
    if (!current || !stored.value || userRatingSaving.value) return
    const target = Math.min(5, Math.max(0, Math.round(next * 2) / 2))
    const previous = userRating.value
    if (target === previous) return

    error.value = ''
    userRating.value = target
    userRatingSaving.value = true
    try {
      const saved = await libraryApi.setUserRating(current.id, target, source.value)
      if (work.value?.id !== current.id) return // 期间换作品了：别把结果贴到别的作品上
      userRating.value = saved
      status.value = saved > 0 ? `我的评价已改为 ${saved} 星` : '已清除我的评价'
      note(status.value)
    } catch (err) {
      if (work.value?.id === current.id) userRating.value = previous
      fail(`保存我的评价失败：${toMessage(err)}`)
    } finally {
      userRatingSaving.value = false
    }
  }

  /** 标签去重（保序）：抓取来的 tags 与库里存的标签可能重叠 */  function dedupeTags(list: string[]): string[] {
    const seen = new Set<string>()
    const out: string[] = []
    for (const tag of list) {
      const value = tag.trim()
      if (!value || seen.has(value)) continue
      seen.add(value)
      out.push(value)
    }
    return out
  }

  /**
   * 读当前作品的标签集合，拼出编辑稿：
   *   - 库里存的是用户整理过的整份列表（edited=true）→ 直接用它（重抓也不会被冲掉）；
   *   - 还没整理过 → 抓取来的 tags 打底，逐条加过的标签接在后面（去重）。
   * 失败就当没有：标签是辅助功能，不该让详情页整体报错。
   */
  async function loadTags(workId: string) {
    tagError.value = ''
    const fallback = () => {
      tagsEdited.value = false
      const initial = dedupeTags(work.value?.tags ?? [])
      tagSaved.value = initial
      tagList.value = [...initial]
    }
    try {
      const state = await libraryApi.getTags(workId, source.value)
      // 期间换作品了：丢弃旧响应（否则会把上一部的标签贴到当前作品上）
      if (work.value?.id !== workId) return
      const saved = dedupeTags(state.tags ?? [])
      const initial = state.edited ? saved : dedupeTags([...(work.value?.tags ?? []), ...saved])
      tagsEdited.value = state.edited
      tagSaved.value = initial
      tagList.value = [...initial]
    } catch {
      if (work.value?.id !== workId) return
      fallback()
    }
  }

  /** 添加一个标签：只改本地编辑稿，等「保存」才写库；重复的不加 */
  function addTag(tag: string): boolean {
    const value = tag.trim()
    if (!value || tagList.value.includes(value)) return false
    tagList.value = [...tagList.value, value]
    return true
  }

  /** 删掉一个标签：同样只改编辑稿，等「保存」才写库 */
  function removeTag(tag: string) {
    tagList.value = tagList.value.filter((item) => item !== tag)
  }

  /**
   * 把当前编辑稿**整份**写进数据库（用户点「保存」时唯一会写标签的入口）。
   * 成功后用后端返回的列表当新的基准（后端会清洗/去重，顺序以它为准）。
   */
  async function saveTags(): Promise<boolean> {
    const current = work.value
    if (!current || tagsSaving.value) return false
    tagError.value = ''
    tagsSaving.value = true
    try {
      const state = await libraryApi.setTags(current.id, tagList.value, source.value)
      if (work.value?.id !== current.id) return false
      const saved = dedupeTags(state.tags ?? [])
      tagSaved.value = saved
      tagList.value = [...saved]
      tagsEdited.value = state.edited
      // 「编辑保存后」弹一次
      toastSuccess('标签已保存', { description: `整份列表已写进数据库（${saved.length} 个）` })
      return true
    } catch (err) {
      tagError.value = `保存标签失败：${toMessage(err)}`
      toastError(tagError.value)
      return false
    } finally {
      tagsSaving.value = false
    }
  }

  /**
   * 保存「编辑」页对元数据的修改（**打补丁**）：只传改过的字段，
   * 后端把 raw_json 与对应的公共列一起更新，返回的作品直接 applyWork 刷新 store。
   * 只对已入库的作品开放（未入库时后端会报错，按钮在组件里挡掉）。
   * 成功后返回 true（页面据此提示，游戏库列表在返回时自己会重新加载）。
   */
  async function saveMeta(fields: Record<string, unknown>): Promise<boolean> {
    const current = work.value
    if (!current || !stored.value || metaSaving.value) return false
    metaSaving.value = true
    error.value = ''
    try {
      const data = await libraryApi.updateMeta(current.id, fields, source.value)
      applyWork(data)
      status.value = '元数据已保存'
      toastSuccess('元数据已保存', { description: '写入游戏库，重新抓取不会覆盖这次修改' })
      return true
    } catch (err) {
      fail(`保存元数据失败：${toMessage(err)}`)
      return false
    } finally {
      metaSaving.value = false
    }
  }

  /** 读取 covers/ 的绝对路径（失败就留空，不打扰用户） */
  async function refreshCoversDir() {
    try {
      coversPath.value = await metaApi.coversDir()
    } catch {
      coversPath.value = ''
    }
    coversLoaded.value = true
  }

  /** 进页面时调：只问一次后端，之后靠「刷新」按钮手动更新 */
  function ensureCoversDir() {
    if (!coversLoaded.value) void refreshCoversDir()
  }

  /**
   * 用户自己换一张图。
   *
   * 这是 `编辑` tab 里那两个「选择图片」按钮最终落到的地方。三件事：
   *   1. 调后端 setWorkImage（copyInto 决定"复制进 covers"还是"只记路径"）；
   *   2. 把返回里的**指针字段**并回 meta.work；
   *   3. 把返回的 data URL 立刻写进封面 / hero 显示缓存。
   *
   * workCoverSrc 单独维护：封面通常由 libraryStore 按 `来源:编号` 缓存，
   * 编辑页只需要显示当前这一张，换图接口已把新图一起返回。
   */
  const workCoverSrc = ref('')
  const imageSaving = ref(false)

  /**
   * 换图 / 裁剪共用的结果落地：把指针字段并回 work、立刻刷新封面或 hero 的显示缓存。
   * 期间切走作品就丢弃这次结果（否则会把上一部的图贴到当前作品上）。
   */
  function applyImageResult(
    currentId: string,
    kind: WorkImageKind,
    result: Awaited<ReturnType<typeof libraryApi.setWorkImage>>,
  ): boolean {
    if (work.value?.id !== currentId) return false

    // 指针字段并回 work：后端返回的键名与 LibraryMeta 上的完全一致，
    // 直接展开即可（多出来的 workId/kind/DataUrl 对 WorkMeta 是多余的键，
    // 它有索引签名，不会报错）。
    const next = { ...(work.value as Record<string, unknown>) }
    for (const [key, value] of Object.entries(result)) {
      if (key.endsWith('DataUrl') || key === 'copied' || key === 'kind') continue
      next[key] = value
    }
    work.value = next as WorkMeta

    if (kind === 'hero') {
      // hero 的显示源就是 heroSrc（页面 <img> 只读它），先用接口带回来的那张顶上，
      // 保证点完立刻看到新图；随后交给 refreshHero 对齐后端缓存。
      heroSrc.value = result.heroDataUrl ?? ''
      void refreshHero()
    } else {
      // 封面：编辑页与信息页都会用到，直接接住这张新图
      workCoverSrc.value = result.coverDataUrl ?? ''
      // coverAbsPath 是「这个作品有没有本地封面」的判据之一，换完图它必须跟上
      if (result.coverAbsPath) coverAbsPath.value = result.coverAbsPath
    }
    return true
  }

  async function setWorkImage(
    kind: WorkImageKind,
    absPath: string,
    copyInto: boolean,
  ): Promise<boolean> {
    const current = work.value
    const path = absPath.trim()
    if (!current || !stored.value || imageSaving.value) return false
    if (!path) {
      toastError('请先选择一张图片，或填写图片的绝对路径')
      return false
    }
    imageSaving.value = true
    try {
      const result = await libraryApi.setWorkImage({
        workId: current.id,
        source: source.value,
        kind,
        absPath: path,
        copyInto,
      })
      if (!applyImageResult(current.id, kind, result)) return false

      toastSuccess(kind === 'hero' ? 'hero 大图已更换' : '封面已更换', {
        description: copyInto
          ? `已复制到 covers/（${result.coverPath || result.heroPath || 'covers'}）`
          : '只记录了图片路径，原图移走后需要重新选择',
      })
      return true
    } catch (err) {
      // 换图是显式操作，失败必须说清楚原因（路径写错 / 不是图片 / 超体积）
      fail(`更换图片失败：${toMessage(err)}`)
      return false
    } finally {
      imageSaving.value = false
    }
  }

  /**
   * 保存裁剪后的图片：新图由裁剪弹窗导出成 data URL，
   * 后端负责备份原图到 covers/*.orig、写入规范文件并替换指针。
   */
  async function setWorkImageData(kind: WorkImageKind, dataUrl: string): Promise<boolean> {
    const current = work.value
    const payload = dataUrl.trim()
    if (!current || !stored.value || imageSaving.value) return false
    if (!payload.startsWith('data:')) {
      toastError('裁剪结果为空，无法保存')
      return false
    }
    imageSaving.value = true
    try {
      const result = await libraryApi.setWorkImageData({
        workId: current.id,
        source: source.value,
        kind,
        dataUrl: payload,
      })
      if (!applyImageResult(current.id, kind, result)) return false

      toastSuccess(kind === 'hero' ? 'hero 大图已裁剪' : '封面已裁剪', {
        description: `原图已备份到 covers/（${result.heroPath || result.coverPath || 'covers'}）`,
      })
      return true
    } catch (err) {
      fail(`保存裁剪图片失败：${toMessage(err)}`)
      return false
    } finally {
      imageSaving.value = false
    }
  }

  /**
   * 重新取当前作品的封面图（进入详情页 / 换图之后调）；失败就留空，不打扰用户。
   *
   * 已入库作品读 covers/ 里的本地图；未入库或本地封面缺失时，
   * 用 work.coverUrl 走后端 cache/ 转 data URL（与候选缩略图同一条链路）。
   */
  async function refreshWorkCover() {
    const current = work.value
    if (!current) {
      workCoverSrc.value = ''
      return
    }
    const currentId = current.id
    const currentSource = source.value
    const stillCurrent = () => work.value?.id === currentId && source.value === currentSource
    let url = ''
    try {
      url = await libraryApi.coverDataUrl(currentId, currentSource)
    } catch {
      url = ''
    }
    if (!stillCurrent()) return
    if (!url && typeof current.coverUrl === 'string' && current.coverUrl.trim()) {
      try {
        url = await metaApi.cacheCover(currentId, current.coverUrl.trim(), currentSource)
      } catch {
        url = ''
      }
      if (!stillCurrent()) return
    }
    workCoverSrc.value = url
  }

  // 换作品 / 换来源时先清掉上一部那张封面图。
  // workCoverSrc 是独立缓存，applyWork / clearResult 不清它；不清会把上一部的封面贴到新作品编辑页。
  watch(
    () => [work.value?.id ?? '', source.value] as const,
    (next, prev) => {
      // 注意：必须自己比一遍值：getter 每次返回新数组，依赖里有任何一格变化都会触发回调，
      // 而 `work.value = next`（保存元数据、换图成功）同样会触发。
      // 不比的话，刚换好的封面会被这条 watch 立刻抹掉，表现为"点了没反应"。
      if (prev && next[0] === prev[0] && next[1] === prev[1]) return
      workCoverSrc.value = ''
      if (work.value) void refreshWorkCover()
    },
    { immediate: true },
  )

  // 刚入库 / 刚取消入库（stored 变化）时封面来源也变了：本地 covers/ 图与 cache/ 图二选一，
  // 重新取一次，避免详情页 hero 还停在入库前那张缓存缩略图。
  watch(stored, (isStored) => {
    if (isStored && work.value) void refreshWorkCover()
  })

  /**
   * 后台自动补源完成：把补上的字段合并进当前正在看的作品页。
   * 只更新事件里列出的字段（后端按「只补空值、尊重用户编辑」算出来的），不整体重载，
   * 避免把用户正在编辑的表单/标签草稿冲掉；不是当前作品就什么都不做。
   * 返回 true = 确实合并到了当前页（调用方据此决定要不要提示）。
   */
  async function syncAutoSupplementFields(sourceId: string, workId: string, fields: string[]): Promise<boolean> {
    if (!fields?.length) return false
    if (work.value?.id !== workId || source.value !== sourceId) return false
    try {
      const data = await libraryApi.fetch('', workId, false, sourceId as LibrarySource)
      if (work.value?.id !== workId || source.value !== sourceId) return false
      const current = work.value as Record<string, unknown>
      const next = data as unknown as Record<string, unknown>
      let changed = false
      for (const field of fields) {
        if (field in next) {
          current[field] = next[field]
          changed = true
        }
      }
      if (next.filledFrom) current.filledFrom = next.filledFrom
      if (typeof next.coverAbsPath === 'string' && next.coverAbsPath) {
        current.coverAbsPath = next.coverAbsPath
        coverAbsPath.value = next.coverAbsPath
      }
      if (typeof next.coverPath === 'string') current.coverPath = next.coverPath
      if (typeof next.coverUrl === 'string') current.coverUrl = next.coverUrl
      if (!changed) return false
      work.value = { ...(work.value as Record<string, unknown>) } as WorkMeta
      if (fields.includes('coverUrl') || next.coverAbsPath) void refreshWorkCover()
      return true
    } catch {
      return false
    }
  }

  return {
    // State
    keyword,
    loading,
    downloading,
    error,
    status,
    blockedMessage,
    work,
    saved,
    coversPath,
    candidateCovers,
    searchCandidates,
    searchPage,
    searchPageCount,
    searchTotal,
    searchSettled,
    pageLoading,
    raw,
    cached,
    source,
    libraryUpdatedAt,
    coverAbsPath,
    monitorPath,
    launchMode,
    launchPath,
    launchArgs,
    runAsAdmin,
    preLaunchScript,
    postExitScript,
    playStatus,
    playStatusSaving,
    userRating,
    userRatingSaving,
    monitorPathExists,
    launchPathExists,
    launchTarget,
    gameRunning,
    gamePid,
    gameWarning,
    launching,
    tagList,
    tagsEdited,
    tagsSaving,
    tagError,
    metaSaving,
    searchNotice,
    manualSearchSource,
    multiSearching,
    searchFailed,
    steamStats,
    steamStatsLoading,
    heroSrc,
    // 自定义图像
    workCoverSrc,
    imageSaving,
    setWorkImage,
    setWorkImageData,
    refreshWorkCover,
    syncAutoSupplementFields,
    lastLaunchAt,
    playTimeTotalSeconds,
    quitGameTimeStamp,
    // Getters
    rawJson,
    hasResult,
    stored,
    launchBlocked,
    effectiveLaunchMode,
    tagsDirty,
    heroFallbackUrl,
    candidates,
    // Actions
    runSearch,
    runMultiSearch,
    setManualSearchSource,
    setSearchPage,
    loadSteamStats,
    loadById,
    searchBySample,
    storeIn,
    launchGame,
    changeMonitorPath,
    setGameLaunchMode,
    saveLaunchConfig,
    setPlayStatus,
    setUserRating,
    refreshGameStatus,
    addTag,
    removeTag,
    saveTags,
    saveMeta,
    refreshCoversDir,
    ensureCoversDir,
    clearResult,
    dismissBlocked,
    retryBlocked,
  }
})

/** 从若干候选里挑第一个非空字符串（Steam 原始数据的字段类型是 unknown） */
function firstImageUrl(values: unknown[]): string {
  for (const value of values) {
    if (typeof value === 'string' && value.trim()) return value.trim()
  }
  return ''
}

/**
 * 旧缓存没有 previewImages 时，从封面 URL 推一张预览大图
 * （`_img_main.jpg` → `_img_smp1.jpg`）。推出来的图未必存在，加载失败时由 <img> 报错兜底。
 */
function deriveDlsitePreviewUrl(coverUrl: unknown): string {
  if (typeof coverUrl !== 'string' || !coverUrl) return ''
  return coverUrl.replace(/_img_main(?:_\d+x\d+)?\.[a-z0-9]+$/i, '_img_smp1.jpg')
}
