<!-- 应用根组件：注入 naive-ui 全局主题与中文文案，挂载路由出口，并监听截图保存与后台补源事件。
     关联：frontend/src/router/index.ts、frontend/src/stores/Theme.ts、frontend/src/stores/metaStore.ts。 -->
<script setup lang="ts">
import { onMounted, onUnmounted, ref, watch } from 'vue'
import { NButton, NConfigProvider, NModal } from 'naive-ui'
import { Events } from '@wailsio/runtime'
import { useRouter } from 'vue-router'
import './styles/global.css'
import { naiveConfig, naiveDateLocale, naiveLocale, syncNaiveTheme } from './styles/naive'
import { useThemeStore } from './stores/Theme'
import { useMetaStore } from './stores/metaStore'
import { settingsApi } from './services/settingsService'
import { toastError, toastSuccess } from './utils/toast'
import { toMessage } from './utils/metaFormat'
import { logError } from './utils/log'

const themeStore = useThemeStore()
const metaStore = useMetaStore()
const router = useRouter()
const switchingDirect = ref(false)

/** 切换为直接连接并重试被拦截的请求 */
async function switchDirectAndRetry() {
  if (switchingDirect.value) return
  switchingDirect.value = true
  try {
    const current = await settingsApi.getProxyConfig()
    await settingsApi.setProxyConfig({ ...current, mode: 'direct' })
    toastSuccess('已切换为直接连接，正在重试')
    metaStore.retryBlocked()
  } catch (err) {
    logError('network', err, '切换直接连接失败')
    toastError('切换直接连接失败', { description: toMessage(err) })
  } finally {
    switchingDirect.value = false
  }
}

function openNetworkSettings() {
  metaStore.dismissBlocked()
  void router.push('/settings')
}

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

    <!-- DLsite 被代理/地区拦截：给明确的切直连/网络设置入口 -->
    <n-modal
      :show="Boolean(metaStore.blockedMessage)"
      preset="card"
      title="数据源请求被拦截"
      :style="{ width: 'min(520px, 92vw)' }"
      :mask-closable="false"
      @update:show="(value: boolean) => !value && metaStore.dismissBlocked()"
    >
      <div class="flex flex-col gap-3">
        <p class="m-0 text-sm text-primary leading-relaxed">{{ metaStore.blockedMessage }}</p>
        <p class="m-0 text-xs text-tertiary leading-relaxed">
          当前代理出口可能被 DLsite 拒绝。可以切换为直接连接后重试；如果仍失败，请到「设置 → 网络」更换其他代理。
        </p>
        <div class="flex justify-end gap-2">
          <n-button size="small" @click="openNetworkSettings">打开网络设置</n-button>
          <n-button size="small" @click="metaStore.dismissBlocked()">取消</n-button>
          <n-button size="small" type="primary" :loading="switchingDirect" @click="switchDirectAndRetry">
            切为直接连接并重试
          </n-button>
        </div>
      </div>
    </n-modal>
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
