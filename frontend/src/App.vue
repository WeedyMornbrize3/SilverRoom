<!-- 应用根组件：注入 naive-ui 全局主题与中文文案，挂载路由出口，并监听截图保存与后台补源事件。
     关联：frontend/src/router/index.ts、frontend/src/stores/Theme.ts、frontend/src/stores/metaStore.ts。 -->
<script setup lang="ts">
import { onMounted, onUnmounted, watch } from 'vue'
import { NConfigProvider } from 'naive-ui'
import { Events } from '@wailsio/runtime'
import './styles/global.css'
import { naiveConfig, naiveDateLocale, naiveLocale, syncNaiveTheme } from './styles/naive'
import { useThemeStore } from './stores/Theme'
import { useMetaStore } from './stores/metaStore'
import { toastError, toastSuccess } from './utils/toast'

const themeStore = useThemeStore()

// 主题切换（明暗模式或四色主题）后重新读取 token 并同步 naive 主题。
// flush: 'post' 保证 store 的 applyTheme() 已经把新的 --color-* 写到 <html> 上，
// 否则会读到上一套主题的变量。
// 依赖用 themeSignature 而不是 `${effectiveTheme}:${themeId}`：自定义主题调色时
// id 不变、只有四色变，只看 id 会读到上一套四色配色（见 frontend/src/stores/Theme.ts）。
watch(
  () => themeStore.themeSignature,
  () => syncNaiveTheme(themeStore.isDark),
  { immediate: true, flush: 'post' },
)

// F11 截图结果提示：热键由后端全局注册，保存成功后通过事件通知前端。
let offShotSaved: (() => void) | null = null
let offShotError: (() => void) | null = null
let offAutoSupplement: (() => void) | null = null

onMounted(() => {
  offShotSaved = Events.On('screenshot-saved', (event: { data?: { name?: string; path?: string } }) => {
    const payload = event?.data
    toastSuccess('截图已保存', {
      description: payload?.name ? `已保存到 ${payload.name}` : payload?.path || undefined,
    })
  })
  offShotError = Events.On('screenshot-error', (event: { data?: { message?: string } }) => {
    toastError('截图失败', { description: event?.data?.message || undefined })
  })
  // 后台自动补源完成后，把补上的字段合进当前作品页并提示补了几项。
  offAutoSupplement = Events.On(
    'library-auto-supplement',
    (event: { data?: { source?: string; workId?: string; fields?: string[] } }) => {
      const payload = event?.data
      if (!payload?.source || !payload?.workId || !payload.fields?.length) return
      void useMetaStore()
        .syncAutoSupplementFields(payload.source, payload.workId, payload.fields)
        .then((updated) => {
          if (!updated) return
          toastSuccess('后台补源完成', {
            description: `已补全 ${payload.fields!.length} 项缺失信息`,
          })
        })
    },
  )
})

onUnmounted(() => {
  offShotSaved?.()
  offShotError?.()
  offAutoSupplement?.()
  offShotSaved = null
  offShotError = null
  offAutoSupplement = null
})
</script>

<template>
  <!-- naive-ui 的全局入口：主题、主题覆盖、中文文案都在这里注入 -->
  <n-config-provider
    :theme="naiveConfig.theme"
    :theme-overrides="naiveConfig.themeOverrides"
    :locale="naiveLocale"
    :date-locale="naiveDateLocale"
    class="h-full"
  >
    <!-- 这里必须是 router-view，不能直接写 <MainLayout />：
         MainLayout 已经是路由 '/' 的布局组件（见 frontend/src/router/index.ts），直接挂一份会让
         router-view 再按 '/' 匹配渲染第二份 MainLayout，DOM 里出现两套 Sidebar / TitleBar，
         页面还会被套两层 padding。 -->
    <router-view />
  </n-config-provider>
</template>

<style>
/* 全局设置文字不能选中 */
* {
  user-select: none;
  -webkit-user-select: none;
}

input,
textarea,
[contenteditable="true"],
.selectable,
.selectable * {
  user-select: text !important;
  -webkit-user-select: text !important;
}
</style>
