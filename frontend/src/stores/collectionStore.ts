// frontend/src/stores/collectionStore.ts
// 手动收藏库与首页陈列架的状态层：列表 / 成员 / 排序与陈列形式 / 首页视图与陈列架。
// 持久化走后端 LibraryService（library_collections / library_collection_works / library_shelves），
// 成员键格式 source:workId；关联：frontend/src/services/libraryService.ts。

import { defineStore } from 'pinia'
import { ref } from 'vue'
import { libraryApi } from '../services/libraryService'
import type { LibraryCollection, LibraryHomeShelf, LibraryHomeView, LibraryWork } from '../services/libraryService'
import { toMessage } from '../utils/metaFormat'
import { toastError } from '../utils/toast'
import { logError } from '../utils/log'

/** 作品的成员键（来源 + 编号）：与后端收藏库成员键保持一致 */
export function collectionWorkKey(work: Pick<LibraryWork, 'source' | 'workId'>): string {
  return `${work.source}:${work.workId}`
}

const DEFAULT_HOME_VIEW: LibraryHomeView = {
  displayForm: 'grid',
  sortKey: 'createdAt',
  sortOrder: 'desc',
  allSortKey: 'createdAt',
  allSortOrder: 'desc',
}

export const useCollectionStore = defineStore('collection', () => {
  // ===== State =====
  const collections = ref<LibraryCollection[]>([])
  const shelves = ref<LibraryHomeShelf[]>([])
  const homeView = ref<LibraryHomeView>({ ...DEFAULT_HOME_VIEW })
  const loading = ref(false)
  const loaded = ref(false)

  // ===== Getters =====
  function collectionById(id: number): LibraryCollection | null {
    return collections.value.find((item) => item.id === id) ?? null
  }

  /** 包含某个工作品的收藏库（作品页收藏按钮/批量操作显示用） */
  function collectionsOf(work: Pick<LibraryWork, 'source' | 'workId'>): LibraryCollection[] {
    const key = collectionWorkKey(work)
    return collections.value.filter((item) => (item.workKeys ?? []).includes(key))
  }

  // ===== Actions =====

  async function load(force = false): Promise<void> {
    if (loading.value) return
    if (loaded.value && !force) return
    loading.value = true
    try {
      const [collectionList, shelfList, view] = await Promise.all([
        libraryApi.listCollections(),
        libraryApi.listHomeShelves(),
        libraryApi.getHomeView(),
      ])
      collections.value = collectionList
      shelves.value = shelfList
      homeView.value = view
      loaded.value = true
    } catch (err) {
      logError('collection', err, '读取收藏库失败')
      toastError('读取收藏库失败', { description: toMessage(err) })
    } finally {
      loading.value = false
    }
  }

  async function reloadCollections(): Promise<void> {
    collections.value = await libraryApi.listCollections()
  }

  async function createCollection(name: string): Promise<LibraryCollection | null> {
    try {
      const created = await libraryApi.createCollection(name)
      collections.value = [...collections.value, created].sort((a, b) => a.id - b.id)
      return created
    } catch (err) {
      logError('collection', err, `新建收藏库失败: ${name}`)
      toastError('新建收藏库失败', { description: toMessage(err) })
      return null
    }
  }

  async function renameCollection(id: number, name: string): Promise<boolean> {
    try {
      await libraryApi.renameCollection(id, name)
      collections.value = collections.value.map((item) =>
        item.id === id ? { ...item, name: name.trim() } : item,
      )
      return true
    } catch (err) {
      logError('collection', err, `重命名收藏库失败: id=${id}`)
      toastError('重命名收藏库失败', { description: toMessage(err) })
      return false
    }
  }

  async function deleteCollection(id: number): Promise<boolean> {
    try {
      await libraryApi.deleteCollection(id)
      collections.value = collections.value.filter((item) => item.id !== id)
      shelves.value = shelves.value.filter((item) => item.collectionId !== id)
      return true
    } catch (err) {
      logError('collection', err, `删除收藏库失败: id=${id}`)
      toastError('删除收藏库失败', { description: toMessage(err) })
      return false
    }
  }

  /** 用给定成员键整份替换收藏库成员（失败返回 false 并保留原样） */
  async function setWorkKeys(id: number, keys: string[]): Promise<boolean> {
    try {
      const updated = await libraryApi.setCollectionWorkKeys(id, keys)
      collections.value = collections.value.map((item) => (item.id === id ? updated : item))
      return true
    } catch (err) {
      logError('collection', err, `保存收藏库成员失败: id=${id}`)
      toastError('保存收藏库成员失败', { description: toMessage(err) })
      return false
    }
  }

  /** 把作品加入收藏库（已存在的成员保持不动） */
  async function addWorks(id: number, works: Array<Pick<LibraryWork, 'source' | 'workId'>>): Promise<boolean> {
    const target = collectionById(id)
    if (!target) return false
    const merged = new Set(target.workKeys ?? [])
    for (const work of works) merged.add(collectionWorkKey(work))
    return setWorkKeys(id, [...merged])
  }

  /** 把作品从收藏库移除 */
  async function removeWorks(id: number, works: Array<Pick<LibraryWork, 'source' | 'workId'>>): Promise<boolean> {
    const target = collectionById(id)
    if (!target) return false
    const removing = new Set(works.map(collectionWorkKey))
    return setWorkKeys(
      id,
      (target.workKeys ?? []).filter((key) => !removing.has(key)),
    )
  }

  /** 保存收藏库的排序 / 陈列形式 / 折叠状态（乐观更新，失败回滚） */
  async function updateCollectionView(
    id: number,
    patch: Partial<Pick<LibraryCollection, 'sortKey' | 'sortOrder' | 'displayForm' | 'collapsed'>>,
  ): Promise<void> {
    const target = collectionById(id)
    if (!target) return
    const next: LibraryCollection = { ...target, ...patch }
    collections.value = collections.value.map((item) => (item.id === id ? next : item))
    try {
      await libraryApi.updateCollectionView(id, next.sortKey, next.sortOrder, next.displayForm, next.collapsed)
    } catch (err) {
      logError('collection', err, `保存收藏库视图失败: id=${id}`)
      toastError('保存收藏库设置失败', { description: toMessage(err) })
      try {
        await reloadCollections()
      } catch {
        // 回读失败保留乐观更新，下次进入页面再对齐
      }
    }
  }

  /** 首页添加陈列架：绑定已有收藏库，或新建收藏库并绑定 */
  async function createShelf(req: {
    collectionId: number
    newCollectionName: string
  }): Promise<LibraryHomeShelf | null> {
    try {
      const shelf = await libraryApi.createHomeShelf({
        collectionId: req.collectionId,
        newCollectionName: req.newCollectionName,
      })
      await Promise.all([reloadCollections(), reloadShelves()])
      return shelf
    } catch (err) {
      logError('collection', err, `添加陈列架失败: ${req.newCollectionName || req.collectionId}`)
      toastError('添加陈列架失败', { description: toMessage(err) })
      return null
    }
  }

  async function reloadShelves(): Promise<void> {
    shelves.value = await libraryApi.listHomeShelves()
  }

  /** 保存首页陈列架（乐观更新，失败回读） */
  async function updateShelf(shelf: LibraryHomeShelf): Promise<void> {
    shelves.value = shelves.value.map((item) => (item.id === shelf.id ? { ...shelf } : item))
    try {
      await libraryApi.updateHomeShelf(shelf)
    } catch (err) {
      logError('collection', err, `保存陈列架失败: id=${shelf.id}`)
      toastError('保存陈列架失败', { description: toMessage(err) })
      try {
        await Promise.all([reloadShelves(), reloadCollections()])
      } catch {
        // 回读失败保留乐观更新，下次进入页面再对齐
      }
    }
  }

  async function deleteShelf(id: number): Promise<boolean> {
    try {
      await libraryApi.deleteHomeShelf(id)
      shelves.value = shelves.value.filter((item) => item.id !== id)
      return true
    } catch (err) {
      logError('collection', err, `删除陈列架失败: id=${id}`)
      toastError('删除陈列架失败', { description: toMessage(err) })
      return false
    }
  }

  /** 只在本地位移陈列架（拖拽过程中的乐观重排），松手后由 reorderShelves 持久化 */
  function moveShelfTo(fromId: number, toId: number): void {
    const list = [...shelves.value]
    const from = list.findIndex((item) => item.id === fromId)
    const to = list.findIndex((item) => item.id === toId)
    if (from < 0 || to < 0 || from === to) return
    const [moved] = list.splice(from, 1)
    list.splice(to, 0, moved)
    shelves.value = list.map((item, index) => ({ ...item, position: index }))
  }

  /** 按当前顺序持久化陈列架排序 */
  async function reorderShelves(ids: number[]): Promise<void> {
    shelves.value = shelves.value.map((item, index) => ({
      ...item,
      position: Math.max(0, ids.indexOf(item.id) >= 0 ? ids.indexOf(item.id) : index),
    }))
    try {
      await libraryApi.reorderHomeShelves(ids)
    } catch (err) {
      logError('collection', err, '保存陈列架顺序失败')
      toastError('保存陈列架顺序失败', { description: toMessage(err) })
      try {
        await reloadShelves()
      } catch {
        // 回读失败保留本地顺序，下次进入页面再对齐
      }
    }
  }

  /** 保存首页视图设置（乐观更新，失败回读） */
  async function updateHomeView(patch: Partial<LibraryHomeView>): Promise<void> {
    const next = { ...homeView.value, ...patch }
    homeView.value = next
    try {
      await libraryApi.setHomeView(next)
    } catch (err) {
      logError('collection', err, '保存首页视图失败')
      toastError('保存首页视图失败', { description: toMessage(err) })
      try {
        homeView.value = await libraryApi.getHomeView()
      } catch {
        // 回读失败保留乐观更新
      }
    }
  }

  return {
    // State
    collections,
    shelves,
    homeView,
    loading,
    loaded,
    // Getters
    collectionById,
    collectionsOf,
    // Actions
    load,
    reloadCollections,
    createCollection,
    renameCollection,
    deleteCollection,
    setWorkKeys,
    addWorks,
    removeWorks,
    updateCollectionView,
    createShelf,
    updateShelf,
    deleteShelf,
    moveShelfTo,
    reorderShelves,
    updateHomeView,
  }
})
