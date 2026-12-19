// frontend/src/composables/useWorkHeroImage.ts
// 作品详情页 hero 图像的右键菜单 / 更换 / 裁剪（2026-12-19 从 views/WorksPage.vue 抽出）。
//   · 右键 hero：只包含「更改 hero 图像」「裁剪 hero 图像」；
//   · 更换：选图 → WorkImageConfirmModal 三选一（保存到 covers/ / 仅使用路径 / 取消）；
//   · 裁剪：优先取后端原图备份（.orig）作裁剪源，没有则回退当前显示图。
import { ref } from 'vue'
import { useMetaStore } from '../stores/metaStore'
import { libraryApi } from '../services/libraryService'
import { toastError, toastWarning } from '../utils/toast'
import { richOption } from '../utils/dropdownMenu'

export function useWorkHeroImage() {
  const meta = useMetaStore()

  // ===== hero 右键菜单 =====
  const heroMenu = ref({ show: false, x: 0, y: 0 })
  const heroMenuOptions = [
    richOption({
      key: 'hero',
      label: '更改 hero 图像',
      description: '选择一张本地图片替换当前作品的背景大图',
      menuIcon: 'i-lucide-image',
    }),
    richOption({
      key: 'crop-hero',
      label: '裁剪 hero 图像',
      description: '对当前 hero 大图进行裁剪（原图会备份到 covers/）',
      menuIcon: 'i-lucide-crop',
    }),
  ]

  function openHeroMenu(x: number, y: number) {
    heroMenu.value = { show: true, x, y }
  }

  function closeHeroMenu() {
    heroMenu.value.show = false
  }

  function onHeroMenuSelect(key: string | number) {
    closeHeroMenu()
    if (key === 'hero') void startHeroImageChange()
    if (key === 'crop-hero') void startHeroCrop()
  }

  const heroImageOpen = ref(false)
  const heroPickPath = ref('')
  const heroImageSaving = ref(false)
  const heroCropOpen = ref(false)
  const heroCropSrc = ref('')
  const heroCropSaving = ref(false)
  const heroCropOriginalSrc = ref('')

  /** 选图 → 三选一确认（保存到 covers/ / 仅使用路径 / 取消） */
  async function startHeroImageChange() {
    const current = meta.work
    if (!current || !meta.stored || heroImageSaving.value) return
    let picked = ''
    try {
      picked = await libraryApi.pickImageFile(`选择「${current.name}」的 hero 图像`)
    } catch (err) {
      toastError('打开图片选择框失败', {
        description: err instanceof Error ? err.message : String(err),
      })
      return
    }
    if (!picked) return
    heroPickPath.value = picked
    heroImageOpen.value = true
  }

  async function applyHeroImageChange(copyInto: boolean) {
    const path = heroPickPath.value.trim()
    if (!path || heroImageSaving.value) return
    heroImageSaving.value = true
    try {
      const ok = await meta.setWorkImage('hero', path, copyInto)
      if (ok) heroImageOpen.value = false
    } finally {
      heroImageSaving.value = false
    }
  }

  /**
   * 右键「裁剪 hero 图像」：优先拿后端保存的原图备份（.orig）作为裁剪源
   * （2026-12-19 用户「裁剪添加使用原图裁剪」）；没有备份时后端会返回当前本地图，
   * 再没有才用页面正在显示的 heroSrc 兜底。
   */
  async function startHeroCrop() {
    const current = meta.work
    if (!current || !meta.stored || heroCropSaving.value) return
    let currentSrc = meta.heroSrc
    let originalSrc = ''
    try {
      const source = await libraryApi.workImageCropSource(current.id, 'hero', meta.source)
      if (source.currentUrl) currentSrc = source.currentUrl
      originalSrc = source.originalUrl
    } catch {
      // 取原图失败就退回当前显示图，不阻塞裁剪
    }
    if (meta.work?.id !== current.id) return
    if (!currentSrc && !originalSrc) {
      toastWarning('当前没有可裁剪的 hero 图像', { description: '先用「更改 hero 图像」选一张图' })
      return
    }
    heroCropSrc.value = currentSrc
    heroCropOriginalSrc.value = originalSrc
    heroCropOpen.value = true
  }

  /** 裁剪确认：新图写入 covers/ 并替换指针（原图由后端备份为 .orig） */
  async function applyHeroCrop(dataUrl: string) {
    if (heroCropSaving.value) return
    heroCropSaving.value = true
    try {
      const ok = await meta.setWorkImageData('hero', dataUrl)
      if (ok) heroCropOpen.value = false
    } finally {
      heroCropSaving.value = false
    }
  }

  /** 换作品时清掉待确认/裁剪状态（上一个作品的状态不能带到下一个） */
  function resetHeroImageState() {
    closeHeroMenu()
    heroImageOpen.value = false
    heroPickPath.value = ''
    heroCropOpen.value = false
    heroCropSrc.value = ''
    heroCropOriginalSrc.value = ''
  }

  return {
    heroMenu,
    heroMenuOptions,
    openHeroMenu,
    closeHeroMenu,
    onHeroMenuSelect,
    heroImageOpen,
    heroPickPath,
    heroImageSaving,
    heroCropOpen,
    heroCropSrc,
    heroCropSaving,
    heroCropOriginalSrc,
    applyHeroImageChange,
    applyHeroCrop,
    resetHeroImageState,
  }
}
