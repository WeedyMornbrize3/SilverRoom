// frontend/src/extensions/plugin/icons.ts
// 插件贡献项里的图标类名（如 i-lucide-clock）不在宿主源码里，UnoCSS 静态扫描生成不到对应 CSS。
// 这里在插件注册时按需从 @iconify/json 的 lucide 集合取 SVG，生成与 UnoCSS presetIcons 等价的样式规则。

interface IconifyIcon {
  body?: string
  width?: number
  height?: number
}

interface IconifyCollection {
  width?: number
  height?: number
  icons?: Record<string, IconifyIcon>
  aliases?: Record<string, { parent: string }>
}

let lucidePromise: Promise<IconifyCollection | null> | null = null
const ensuredIcons = new Set<string>()

/** 异步加载 lucide 图标集合（只有插件用到 lucide 图标时才会加载这个独立 chunk） */
async function loadLucide(): Promise<IconifyCollection | null> {
  if (!lucidePromise) {
    lucidePromise = import('@iconify/json/json/lucide.json')
      .then((module) => {
        const data = (module as { default?: unknown }).default ?? module
        return (data ?? null) as IconifyCollection | null
      })
      .catch(() => null)
  }
  return lucidePromise
}

/** 解析图标数据（支持 alias 指向 parent 的一层映射） */
function resolveIcon(data: IconifyCollection, name: string): IconifyIcon | null {
  let icon = data.icons?.[name]
  if (!icon) {
    const alias = data.aliases?.[name]
    if (alias?.parent) icon = data.icons?.[alias.parent]
  }
  return icon ?? null
}

/** 生成 `i-lucide-*` 类名对应的 CSS 规则并注入 <style>；非 lucide 类名交给宿主已有 CSS */
export async function ensureRuntimeIcons(iconClasses: string[]): Promise<void> {
  const pending = [...new Set(iconClasses.filter((name) => name.startsWith('i-lucide-') && !ensuredIcons.has(name)))]
  if (pending.length === 0) return
  const data = await loadLucide()
  if (!data) return
  const rules: string[] = []
  for (const className of pending) {
    ensuredIcons.add(className)
    const iconName = className.slice('i-lucide-'.length)
    const icon = resolveIcon(data, iconName)
    if (!icon?.body) continue
    const width = icon.width ?? data.width ?? 24
    const height = icon.height ?? data.height ?? 24
    const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="${width}" height="${height}" viewBox="0 0 ${width} ${height}">${icon.body}</svg>`
    const dataUrl = `url("data:image/svg+xml,${encodeURIComponent(svg)}")`
    rules.push(
      `.${className}{--svg:${dataUrl};display:inline-block;width:1em;height:1em;background-color:currentColor;-webkit-mask:var(--svg) no-repeat;mask:var(--svg) no-repeat;-webkit-mask-size:100% 100%;mask-size:100% 100%;vertical-align:middle;flex-shrink:0}`,
    )
  }
  if (rules.length === 0) return
  const style = document.createElement('style')
  style.dataset.silverroomPluginIcons = 'true'
  style.textContent = rules.join('\n')
  document.head.appendChild(style)
}
