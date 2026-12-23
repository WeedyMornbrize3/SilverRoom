// frontend/src/stores/Sidebar.ts
// 侧边栏宽度与折叠状态：折叠 72 / 展开 250，主内容按侧栏宽度让位。
import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import { readStorageBool, writeStorageString } from '../utils/storage'

const COLLAPSED_KEY = 'sidebar-collapsed'

export const useSidebarStore = defineStore('sidebar', () => {
  // ===== State =====
  const isCollapsed = ref<boolean>(false)
  
  // ===== Getters =====
  // 全局侧边栏宽度设置（折叠 72 / 展开 250）
  const COLLAPSED_WIDTH: number = 72
  const EXPANDED_WIDTH: number = 250

  const sidebarWidth = computed(() => isCollapsed.value ? COLLAPSED_WIDTH : EXPANDED_WIDTH)
  // 主内容让位用的就是侧栏宽度本身（aside 是 fixed，不让位会把内容压住）。
  const isExpanded = computed(() => !isCollapsed.value)
  
  // ===== Actions =====
  const toggleSidebar = () => {
    isCollapsed.value = !isCollapsed.value
    writeStorageString(COLLAPSED_KEY, String(isCollapsed.value))
  }
  
  const setCollapsed = (value: boolean) => {
    isCollapsed.value = value
    writeStorageString(COLLAPSED_KEY, String(isCollapsed.value))
  }
  
  const restoreState = () => {
    isCollapsed.value = readStorageBool(COLLAPSED_KEY, false)
  }
  
  return {
    // State
    isCollapsed,
    // Getters
    sidebarWidth,
    isExpanded,
    // Actions
    toggleSidebar,
    setCollapsed,
    restoreState
  }
})
