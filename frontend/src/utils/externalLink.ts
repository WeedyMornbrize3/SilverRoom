// frontend/src/utils/externalLink.ts
//
// #68（2026-12-20 用户口径）：外链不再用应用内置 webview 打开，统一改用系统默认浏览器。
// 在 document 捕获阶段统一拦截所有 http(s) 的 <a href>：
//   · 只拦 http / https，file:// 等本地链接保持原行为（WorkSavedNotice 用 file:// 直开）；
//   · 交给后端 GameService.OpenExternalURL（ShellExecute "open"）；
//   · 普通修饰键点击（Ctrl/⌘/Shift/中键）不拦截，保留浏览器的默认语义（如果还有的话）。
import { gameApi } from '../services/gameService'
import { toastError } from './toast'

function isHttpUrl(href: string): boolean {
  try {
    const parsed = new URL(href, window.location.href)
    return parsed.protocol === 'http:' || parsed.protocol === 'https:'
  } catch {
    return false
  }
}

/** 安装全局外链拦截（main.ts 启动时调用一次） */
export function installExternalLinkHandler(): void {
  document.addEventListener(
    'click',
    (event) => {
      if (event.defaultPrevented) return
      if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
      const target = event.target as Element | null
      const anchor = target?.closest?.('a[href]') as HTMLAnchorElement | null
      if (!anchor) return
      const href = anchor.getAttribute('href') ?? ''
      if (!isHttpUrl(href)) return
      event.preventDefault()
      event.stopPropagation()
      void gameApi.openExternalUrl(href).catch((err) => {
        toastError('打开链接失败', {
          description: err instanceof Error ? err.message : String(err),
        })
      })
    },
    true,
  )
}
