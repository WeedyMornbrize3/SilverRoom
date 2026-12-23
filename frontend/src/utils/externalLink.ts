// frontend/src/utils/externalLink.ts
// 外链统一用系统默认浏览器打开（GameService.OpenExternalURL）：捕获阶段拦截 http(s) 的 <a href>。
// file:// 与修饰键点击不拦截；关联：frontend/src/services/gameService.ts、frontend/src/main.ts 启动时安装。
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

/** 安装全局外链拦截（frontend/src/main.ts 启动时调用一次） */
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
