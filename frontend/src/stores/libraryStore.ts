// frontend/src/stores/libraryStore.ts
// 游戏库：已入库作品列表 + 本地封面/hero 缓存。
// 与 metaStore 分工：metaStore 描述一次搜索/抓取过程，libraryStore 描述库里现在有什么。

import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { libraryApi } from '../services/libraryService'
import type { LibrarySource, LibraryWork } from '../services/libraryService'
import { toMessage } from '../utils/metaFormat'
import { toastError } from '../utils/toast'

/** 封面缓存的 key：来源 + 编号（dlsite: RJ… / steam: appid） */
function coverKey(work: Pick<LibraryWork, 'source' | 'workId'>): string {
  return `${work.source}:${work.workId}`
}

/**
 * 库页顶部轮播的容量。
 *
 * 轮播一次只显示一张 hero，圆点也最多 5 个，因此固定为 5 而非设置项。
 */
export const RECENT_QUEUE_SIZE = 5

/**
 * last_launch_at → 毫秒时间戳；解析不出来（空串 / 老库的怪格式）返回 0。
 *
 * 这一列可能为空串或在入库时被写成"添加时间"，直接 new Date(...).getTime() 拿到 NaN
 * 会让排序整个失效；统一归到 0 只是排到队尾。
 */
function launchTimeOf(work: Pick<LibraryWork, 'lastLaunchAt'>): number {
  const raw = work.lastLaunchAt
  if (!raw) return 0
  const ms = new Date(raw).getTime()
  return Number.isFinite(ms) ? ms : 0
}

export const useLibraryStore = defineStore('library', () => {
  // ===== State =====
  const works = ref<LibraryWork[]>([])
  const loading = ref(false)
  const error = ref('')
  /** `来源:编号` → 本地封面 data URL（空串表示"查过了、没有封面"） */
  const covers = ref<Record<string, string>>({})
  /** 批量删除进行中（整表删除期间不许重复点） */
  const removing = ref(false)
  /** 是否已经加载过一次（避免每次进页面都闪一下 loading） */
  const loaded = ref(false)
  /** `来源:编号` → 本地 hero 大图 data URL（空串表示"查过了、没有 hero"） */
  const heroes = ref<Record<string, string>>({})

  // ===== Getters =====
  /** 已入库作品数（游戏库顶栏右侧显示） */
  const count = computed(() => works.value.length)

  /**
   * 「最近游玩的队列」—— 库页顶部 hero 轮播用。
   *
   * 排序：按 last_launch_at 降序取前 5，最近启动的在前，没启动过的不进队列。
   *   · 只看真的跑起来过的作品（last_launch_at 非空且能解析成合法时间）；
   *   · 不拿入库时间补位；
   *   · 队列可能不足 5 个（甚至 0 个），调用方要自己兜空态。
   *
   * 前端排序：列表接口已带 last_launch_at，不必为它多一次 IPC。
   */
  const recentQueue = computed<LibraryWork[]>(() => {
    return works.value
      .filter((item) => launchTimeOf(item) > 0)
      .sort((a, b) => launchTimeOf(b) - launchTimeOf(a))
      .slice(0, RECENT_QUEUE_SIZE)
  })

  // ===== Actions =====

  /** 拉列表（**所有来源**）+ 并发把每条的本地封面取成 data URL */
  async function load(force = false): Promise<boolean> {
    if (loading.value) return false
    if (loaded.value && !force) return true
    loading.value = true
    error.value = ''
    try {
      works.value = await libraryApi.list()
      loaded.value = true
      await loadCovers()
      // 封面补缺后台跑，不阻塞首屏；失败静默，下次进入再试
      void backfillMissingCovers()
      return true
    } catch (err) {
      error.value = `读取游戏库失败：${toMessage(err)}`
      toastError(error.value)
      return false
    } finally {
      loading.value = false
    }
  }

  /**
   * 顶栏「刷新」：重新读库 + 封面。
   *
   * 不弹刷新成功的 toast：这个函数也被 hero 轮播启动完游戏、右键菜单改状态后调用，
   * 弹成功提示会与「已启动游戏」重复。失败仍由 load() 里的 toastError 报出。
   */
  async function refresh(): Promise<void> {
    if (loading.value) return
    // 返回值只表达"读成功/失败"，失败已在 load() 里弹过错误，这里无需再处理
    await load(true)
  }

  /** 只取封面（新入库的作品、或封面刚下载完时单独调） */
  async function loadCovers(force = false) {
    // 逐条 await 会串行几十次 IPC；这里一次性并发，失败了那条就先留空
    const entries = await Promise.all(
      works.value.map(async (work) => {
        const key = coverKey(work)
        if (!force && covers.value[key]) return [key, covers.value[key]] as const
        try {
          const url = await libraryApi.coverDataUrl(work.workId, work.source as LibrarySource)
          return [key, url] as const
        } catch {
          return [key, ''] as const
        }
      }),
    )
    const next = { ...covers.value }
    for (const [key, url] of entries) next[key] = url
    covers.value = next
  }

  /** 某张卡片该显示的封面（模板只调这一个） */
  function coverFor(work: Pick<LibraryWork, 'source' | 'workId'>): string {
    return covers.value[coverKey(work)] ?? ''
  }

  /**
   * 某个作品的 hero 大图（库页顶部轮播用）。
   *
   * 与 coverFor 分开缓存：hero 是满幅大图、比封面大好几倍，
   * 混在一个 map 里会让"封面已缓存"的判据失效（两者的存在性互不相关）。
   * 空串表示"查过了、这个作品没有 hero"，调用方据此退回封面。
   */
  function heroFor(work: Pick<LibraryWork, 'source' | 'workId'>): string {
    return heroes.value[coverKey(work)] ?? ''
  }

  /**
   * 只取轮播需要的那几张 hero（不并发几十张）：
   * 队列最多 5 个，条数天然有限，所以这里逐条 await 也不会慢 ——
   * 而且 hero 是几百 KB 的图，一次并发 5 张已经够了，再多会明显卡顿。
   *
   * fallbackUrl 传作品自己的 heroUrl：后端本地没有缓存时才会去联网取一张
   * （见 libraryApi.heroImage 的说明），本地有缓存时它完全忽略这个参数。
   */
  async function loadHeroes(items: LibraryWork[]) {
    const next = { ...heroes.value }
    let dirty = false
    for (const item of items) {
      const key = coverKey(item)
      if (next[key] !== undefined) continue
      try {
        const url = await libraryApi.heroImage(item.workId, item.source as LibrarySource, item.heroUrl ?? '')
        next[key] = url
      } catch {
        // 取不到就是没有 hero：记成空串，下次进页面不再重试（与封面同一口径）
        next[key] = ''
      }
      dirty = true
    }
    if (dirty) heroes.value = next
  }

  /**
   * 批量从游戏库里删除（页面只保留批量操作栏的「删除所选」）。
   * 逐条调后端：后端会同时删掉这条作品在 covers/ 里的封面文件；
   * 成功的从本地列表与封面缓存里移除，失败的汇总进 error（其余照删，不整体回滚）。
   * 返回实际删掉的条数。
   */
  async function removeMany(items: LibraryWork[]): Promise<number> {
    const unique = new Map<string, LibraryWork>()
    for (const item of items) unique.set(coverKey(item), item)
    if (!unique.size) return 0

    removing.value = true
    error.value = ''
    const removedKeys = new Set<string>()
    const failures: string[] = []
    try {
      for (const item of unique.values()) {
        try {
          await libraryApi.remove(item.workId, item.source as LibrarySource)
          removedKeys.add(coverKey(item))
        } catch (err) {
          failures.push(`${item.name || item.workId}（${toMessage(err)}）`)
        }
      }
      if (removedKeys.size) {
        works.value = works.value.filter((w) => !removedKeys.has(coverKey(w)))
        const next = { ...covers.value }
        for (const key of removedKeys) delete next[key]
        covers.value = next
      }
      if (failures.length) {
        error.value = `有 ${failures.length} 款删除失败：${failures.join('；')}`
        toastError('有游戏没能删除', { description: error.value })
      }
    } finally {
      removing.value = false
    }
    return removedKeys.size
  }

  /** 作品刚被抓进库（或刚下完封面）时调：只刷新这一条的封面，不重拉整个列表 */
  async function refreshCover(workId: string, source: LibrarySource = 'dlsite') {
    try {
      const url = await libraryApi.coverDataUrl(workId, source)
      covers.value = { ...covers.value, [`${source}:${workId}`]: url }
    } catch {
      // 取不到就是没有封面，不打扰用户
    }
  }

  /**
   * 给缺本地封面的作品补封面。
   * 库页 load() 成功之后自动调一次；失败不写任何状态，下次进入自然会再试。
   * 模块级 promise 防止多个页面/多次 load 同时发起同一批补图。
   */
  let backfillPromise: Promise<void> | null = null
  function backfillMissingCovers(): Promise<void> {
    if (backfillPromise) return backfillPromise
    backfillPromise = (async () => {
      if (!works.value.some((work) => !work.coverAbsPath)) return
      try {
        const result = await libraryApi.ensureWorkImages()
        if (result.filled > 0) await loadCovers(true)
      } catch {
        // 自动补图失败不打扰用户：显示层还有 hero 裁切兜底，下次进入再试
      }
    })().finally(() => {
      backfillPromise = null
    })
    return backfillPromise
  }

  /** 判断某个作品是否已在库里（作品库详情用） */
  function has(workId: string, source?: string): boolean {
    return works.value.some(
      (w) => w.workId === workId && (source === undefined || w.source === source),
    )
  }

  return {
    // State
    works,
    loading,
    error,
    covers,
    heroes,
    removing,
    loaded,
    // Getters
    count,
    recentQueue,
    // Actions
    load,
    refresh,
    loadCovers,
    loadHeroes,
    coverFor,
    heroFor,
    removeMany,
    refreshCover,
    backfillMissingCovers,
    has,
  }
})
