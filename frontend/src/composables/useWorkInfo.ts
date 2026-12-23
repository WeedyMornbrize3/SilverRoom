// frontend/src/composables/useWorkInfo.ts
// 作品详情页的信息栏 / 作品信息 tab 用到的派生数据与格式化（2026-12-19 从 views/WorksPage.vue 抽出）。
// 只做「把 meta.work / library.works 拆成各栏要的形状」，不做任何请求；数据仍全部来自 store。
// 纯 computed + 纯函数（无内部状态），可在页面与子组件里各自调用。
import { computed } from 'vue'
import { useMetaStore } from '../stores/metaStore'
import { useLibraryStore } from '../stores/libraryStore'
import { sourceLabelOf } from '../services/sources'
import type { LibrarySource } from '../services/libraryService'

export interface WorkInfoRow {
  label: string
  value: string
  /** 这一行由哪个来源补上（后端 raw_json.filledFrom）；空 = 主源自带 */
  source?: string
}

export function useWorkInfo() {
  const meta = useMetaStore()
  const library = useLibraryStore()

  /** 来源名称：hero 的小字与「打开 xxx 作品页」按钮都用它 */
  const sourceLabel = computed(() => sourceLabelOf(meta.source))

  /**
   * hero 右侧的竖版小图：优先用游戏库卡片那张本地封面（用户要求）；
   * 入库前（或本地封面还没准备好）用 metaStore.workCoverSrc —— 那是走后端 cache/ 的
   * 同一张封面（data URL），不会再出现「手动搜索点详情进来封面空白」。
   */
  const coverSrc = computed(() => {
    const work = meta.work
    if (!work) return ''
    return meta.workCoverSrc || library.coverFor({ source: meta.source, workId: work.id })
  })

  /** hero 副标题（原名 / 系列名）：VNDB 的 alttitle / title（与主标题不同时）优先，其次系列 */
  const heroSubtitle = computed(() => {
    const work = meta.work
    if (!work) return ''
    const vn = work.vndb
    const alt = (vn?.alttitle ?? '').trim()
    if (alt && alt !== work.name.trim()) return alt
    const title = (vn?.title ?? '').trim()
    if (title && title !== work.name.trim()) return title
    return (work.series ?? '').trim()
  })

  /** 是否有 VNDB 附加区块（主源是 VNDB，或 Steam/DLsite 作品由 VNDB 补缺时也带这些键） */
  const vndbAvailable = computed(() => Boolean(meta.work?.vndb))

  /** 后端 raw_json.filledFrom（字段 → 补源标识）；格式不对就当没有 */
  const filledFromMap = computed<Record<string, string>>(() => {
    const raw = meta.work as Record<string, unknown> | null
    const value = raw?.filledFrom
    if (!value || typeof value !== 'object' || Array.isArray(value)) return {}
    const out: Record<string, string> = {}
    for (const [key, item] of Object.entries(value as Record<string, unknown>)) {
      if (typeof item === 'string' && item.trim()) out[key] = item.trim()
    }
    return out
  })

  /** 是否有 Hikarinagi 附加区块（制作人员 / 开发发行 / 关联作品）可显示在左栏 */
  const hikarinagiExtraAvailable = computed(() => {
    const work = meta.work
    if (!work) return false
    return Boolean(
      (work.hikarinagiStaff?.length ?? 0) ||
        (work.hikarinagiRelations?.length ?? 0) ||
        (work.hikarinagiProducers?.length ?? 0),
    )
  })

  /** Hikarinagi 数据署名链接（主源是 Hikarinagi，或由 Hikarinagi 补源补过字段时显示） */
  const hikarinagiAttributionUrl = computed(() => {
    const work = meta.work
    if (!work) return ''
    const filled = filledFromMap.value
    const usedFromHikarinagi =
      meta.source === 'hikarinagi' ||
      Object.values(filled).includes('hikarinagi') ||
      Boolean(
        (work.hikarinagiCharacters?.length ?? 0) ||
          (work.hikarinagiStaff?.length ?? 0) ||
          (work.hikarinagiRelations?.length ?? 0) ||
          (work.hikarinagiDevelopers?.length ?? 0) ||
          (work.hikarinagiProducers?.length ?? 0),
      )
    if (!usedFromHikarinagi) return ''
    if (meta.source === 'hikarinagi' && work.sourceUrl) return work.sourceUrl
    const raw = work.hikarinagi as { id?: number | string } | undefined
    const id = raw?.id !== undefined && raw?.id !== null ? String(raw.id) : ''
    return id ? `https://www.hikarinagi.org/galgames/${id}` : ''
  })

  /** 左栏信息表：只列"有值"的项（没抓到的字段不占一行，避免一堆空白） */
  const infoRows = computed<WorkInfoRow[]>(() => {
    const work = meta.work
    if (!work) return []
    const filled = filledFromMap.value
    const rows: WorkInfoRow[] = []
    const seen = new Set<string>()
    const push = (label: string, field: string, value?: string) => {
      const text = value?.trim()
      if (!text) return
      rows.push({ label, value: text, source: filled[field] || undefined })
      seen.add(label)
    }
    // #66：归一化字段统一排版（固定中文标签 / 固定顺序），各来源抓到什么就显示什么
    push('社团 / 开发商', 'maker', work.maker)
    push('社团编号', 'makerId', work.makerId)
    push('系列', 'series', work.series)
    push('系列编号', 'seriesId', work.seriesId)
    push('作品形式', 'workType', work.workType)
    push('年龄指定', 'ageRating', work.ageRating)
    push('文件格式', 'fileFormats', work.fileFormats?.length ? work.fileFormats.join(' / ') : '')
    push('容量', 'fileSize', work.fileSize)
    push('发售日', 'releaseDate', work.releaseDate)
    push('价格', 'price', work.price ? `${work.price} ${work.currency ?? ''}`.trim() : '')
    push('价格有效期', 'priceUntil', work.priceUntil)
    push('抓取时间', 'fetchedAt', fetchedDateText.value)
    push('入库时间', 'savedAt', savedDateText.value)

    // 各来源的 outline（DLsite 商品信息等）作为扩展条目并入同一张表；
    // 已经被上面归一化字段覆盖的常见标签不再重复显示。
    const coveredLabels = new Set([
      '社团名', '社团 / 开发商', 'サークル名', '品牌', 'ブランド',
      '发售日', '販売日', '発売日', 'Release date',
      '系列名', 'シリーズ名',
      '年龄指定', '年齢指定',
      '作品形式', '作品类型',
      '文件形式', 'ファイル形式', 'ファイル容量',
      '文件容量', '价格', '価格',
    ])
    for (const row of work.outline ?? []) {
      const label = typeof row?.label === 'string' ? row.label.trim() : ''
      const value = typeof row?.value === 'string' ? row.value.trim() : ''
      if (!label || !value) continue
      if (coveredLabels.has(label) || seen.has(label)) continue
      rows.push({ label, value, source: filled.outline || undefined })
      seen.add(label)
    }
    return rows
  })

  /** 入库时间（完整日期 + 时间）与只显示日期的版本（统计卡片里用短的） */
  const savedAtText = computed(() => {
    if (!meta.libraryUpdatedAt) return ''
    const time = new Date(meta.libraryUpdatedAt)
    return Number.isNaN(time.getTime()) ? '' : time.toLocaleString('zh-CN')
  })
  const savedDateText = computed(() => {
    if (!meta.libraryUpdatedAt) return ''
    const time = new Date(meta.libraryUpdatedAt)
    return Number.isNaN(time.getTime()) ? '' : time.toLocaleDateString('zh-CN')
  })

  /** 元数据抓取时间（raw_json 里的 fetchedAt；作品信息栏用） */
  const fetchedDateText = computed(() => {
    const fetchedAt = meta.work?.fetchedAt
    if (!fetchedAt) return ''
    const time = new Date(fetchedAt)
    return Number.isNaN(time.getTime()) ? '' : time.toLocaleDateString('zh-CN')
  })

  /** 上次启动时间：日期 + 时分（左窄栏「库与游玩」） */
  const lastLaunchText = computed(() => {
    if (!meta.lastLaunchAt) return ''
    const time = new Date(meta.lastLaunchAt)
    if (Number.isNaN(time.getTime())) return ''
    return time.toLocaleString('zh-CN', {
      month: 'numeric',
      day: 'numeric',
      hour: '2-digit',
      minute: '2-digit',
    })
  })

  /**
   * 运行总时长：不足 1 小时显示分钟，超过 1 小时显示一位小数的小时（左窄栏「库与游玩」）。
   * 后端每 5 秒轮询会带上"含当前会话"的实时总时长，所以运行中这个数字会自己涨。
   */
  const playTimeText = computed(() => {
    const seconds = meta.playTimeTotalSeconds
    if (!Number.isFinite(seconds) || seconds <= 0) return ''
    const minutes = Math.floor(seconds / 60)
    if (minutes < 1) return '不到 1 分钟'
    if (minutes < 60) return `${minutes} 分钟`
    const hours = seconds / 3600
    return `${hours >= 10 ? Math.round(hours) : Math.round(hours * 10) / 10} 小时`
  })

  /** 左窄栏「库与游玩」：库状态 / 入库时间 / 启动方式 / 上次启动 / 运行总时长 */
  const statusRows = computed<WorkInfoRow[]>(() => {
    const rows: WorkInfoRow[] = []
    rows.push({ label: '库状态', value: meta.stored ? '已入库' : '未入库' })
    if (!meta.stored) return rows
    if (savedDateText.value) rows.push({ label: '入库时间', value: savedDateText.value })
    rows.push({ label: '启动方式', value: meta.effectiveLaunchMode === 'steam' ? '通过 Steam' : '本地程序' })
    rows.push({ label: '上次启动', value: lastLaunchText.value || '尚未启动' })
    rows.push({ label: '运行总时长', value: playTimeText.value || '—' })
    return rows
  })

  /** Steam 好评率（百分数，0–100；没有就是 undefined） */
  const steamPercent = computed(() => {
    if (meta.source !== 'steam') return undefined
    const reviews = meta.steamStats?.reviews
    const percent = reviews?.percentPositive
    return typeof percent === 'number' && Number.isFinite(percent) ? percent : undefined
  })

  /** 把任意分数向上取到最近的 0.5 档（4.43 → 4.5，4.0 → 4.0，0 → 0） */
  function ceilToHalf(value: number): number {
    const clamped = Math.min(5, Math.max(0, value))
    return Math.min(5, Math.ceil(clamped * 2) / 2)
  }

  /** 有没有网上评分（库里的 webRating / raw rating / Steam 好评率任一有值） */
  const hasRating = computed(
    () =>
      Number(meta.work?.webRating ?? 0) > 0 ||
      Boolean(meta.work?.rating?.trim()) ||
      typeof steamPercent.value === 'number',
  )

  /** 有没有评价条数：没有时不要在星级后面挂一个「· —」 */
  const hasRatingCount = computed(
    () => Number(meta.work?.webRatingCount ?? 0) > 0 || Boolean(meta.work?.ratingCount?.trim()),
  )

  /**
   * 0–5 星评分（0.5 粒度），星级显示、排序都用它。
   * 库里的 `webRating`（规范化后的网上缓存评分列）优先；老记录/没入库的作品才回落到 raw rating。
   * Steam 源若拿到好评率，按 98% / 20 向上取整到 0.5（用户 2026-12-02 口径）。
   */
  const ratingStars = computed(() => {
    if (meta.source === 'steam') {
      if (steamPercent.value !== undefined) return ceilToHalf(steamPercent.value / 20)
      const stored = Number(meta.work?.webRating ?? 0)
      if (Number.isFinite(stored) && stored > 0) return ceilToHalf(stored)
      const raw = Number.parseFloat(meta.work?.rating ?? '')
      return Number.isFinite(raw) ? ceilToHalf(raw) : 0
    }
    const stored = Number(meta.work?.webRating ?? 0)
    if (Number.isFinite(stored) && stored > 0) return ceilToHalf(stored)
    const raw = Number.parseFloat(meta.work?.rating ?? '')
    return Number.isFinite(raw) ? ceilToHalf(raw) : 0
  })

  /** 评分与评价数：元数据里没有时显示占位符 */
  const ratingCountText = computed(() => {
    // 优先用库里的规范化列（web_rating_count），老记录才回落到 raw_json 的字符串
    const stored = Number(meta.work?.webRatingCount ?? 0)
    if (Number.isFinite(stored) && stored > 0) return `${stored} 条`
    const count = meta.work?.ratingCount?.trim()
    return count ? `${count} 条` : '—'
  })

  /**
   * hero 大图上的评分（2026-12-19 用户：「hero大图评分优先显示本地评分(用户评分) 没有则显示网络评分」）：
   *   · 用户评过分（meta.userRating > 0）→ 显示我的评分，文案「我的评分」；
   *   · 没评过（0）→ 回落到网络评分（ratingStars + 评价条数）。
   */
  const heroRating = computed(() => (meta.userRating > 0 ? meta.userRating : ratingStars.value))
  const heroRatingCountText = computed(() => {
    if (meta.userRating > 0) return '我的评分'
    return hasRatingCount.value ? ratingCountText.value : ''
  })

  /** 同社团的其他作品：从游戏库列表里按 maker 匹配（同一来源内更可信，所以优先同来源）。
   *  不联网、不额外请求 —— libraryStore 已经 load 过一次。 */
  const sameMakerWorks = computed(() => {
    const current = meta.work
    const maker = current?.maker?.trim()
    if (!current || !maker) return []
    return library.works
      .filter(
        (item) =>
          item.maker?.trim() === maker &&
          !(item.workId === current.id && item.source === meta.source),
      )
      .sort((a, b) => (b.releaseDate ?? '').localeCompare(a.releaseDate ?? ''))
      .slice(0, 8)
  })

  /** 发售日只取年份（同社团作品那一列放不下完整日期） */
  function yearOf(releaseDate?: string): string {
    const match = (releaseDate ?? '').match(/\d{4}/)
    return match ? match[0] : ''
  }

  /** 点「同社团作品」里的一条：换成那个作品的详情 */
  function openWork(item: { workId: string; source: string }) {
    void meta.loadById(item.workId, false, item.source as LibrarySource)
  }

  /** 点击 VNDB 关联作品：加载对应 VNDB 条目并留在 /works 查看 */
  function openVndbRelation(id: string) {
    if (!id) return
    void meta.loadById(id, false, 'vndb')
  }

  /** 点击 Hikarinagi 关联作品：加载对应 Hikarinagi 条目并留在 /works 查看 */
  function openHikarinagiRelation(id: string) {
    if (!id) return
    void meta.loadById(id, false, 'hikarinagi')
  }

  /** 短评（存在 raw_json 的 review 键里，编辑页写入；重新抓取不会覆盖） */
  const reviewText = computed(() => {
    const value = meta.work?.review
    return typeof value === 'string' ? value.trim() : ''
  })

  /** Steam 评价汇总（只有 Steam 源才有）：好评如潮 97%（218,393 篇） */
  const steamReviewText = computed(() => {
    const reviews = meta.steamStats?.reviews
    if (!reviews || !reviews.count) return ''
    return `${reviews.label?.trim() || '评价'} ${reviews.percentPositive}%`
  })

  return {
    sourceLabel,
    coverSrc,
    heroSubtitle,
    vndbAvailable,
    hikarinagiExtraAvailable,
    hikarinagiAttributionUrl,
    infoRows,
    savedAtText,
    savedDateText,
    fetchedDateText,
    lastLaunchText,
    playTimeText,
    statusRows,
    hasRating,
    hasRatingCount,
    ratingStars,
    ratingCountText,
    heroRating,
    heroRatingCountText,
    sameMakerWorks,
    yearOf,
    openWork,
    openVndbRelation,
    openHikarinagiRelation,
    reviewText,
    steamReviewText,
  }
}
