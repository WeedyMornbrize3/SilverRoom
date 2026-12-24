// frontend/src/extensions/plugin/hostActions.ts
// 宿主动作 ctx.host.invoke(action, payload) 的前端实现：
//   · library / todo / stats 复用前端现有 service，映射成契约里的返回结构；
//   · http.request 交给后端 PluginService（代理 + 白名单 + 权限校验）；
//   · 每个动作按契约校验权限（manifest 声明且未被撤销）。

import { libraryApi, type LibrarySource, type LibraryWork } from '../../services/libraryService'
import { todoApi } from '../../services/todoService'
import { statsApi, type StatsRange, type StatsSource } from '../../services/statsService'
import { pluginServiceApi } from '../../services/pluginService'
import type { UpdateTodoDTO } from '../../../bindings/SilverRoom/internal/model'
import type { HTTPRequest } from '../../services/pluginService'
import { isPermissionGranted, pluginHost } from './state'

/** 动作 → 需要的权限（null = 无需权限） */
const ACTION_PERMISSIONS: Record<string, string | null> = {
  'host.info': null,
  'library.list': 'host.library.read',
  'library.get': 'host.library.read',
  'todo.list': 'host.todo.read',
  'todo.add': 'host.todo.write',
  'todo.update': 'host.todo.write',
  'todo.remove': 'host.todo.write',
  'stats.overview': 'host.stats.read',
  'stats.dayTotals': 'host.stats.read',
  'http.request': 'network',
}

/** 把 payload 当作普通对象读取（非对象按空对象处理） */
function asRecord(payload: unknown): Record<string, unknown> {
  return payload && typeof payload === 'object' ? (payload as Record<string, unknown>) : {}
}

/** 校验插件是否拥有动作所需权限 */
function assertPermission(pluginId: string, action: string, permission: string | null): void {
  if (!permission) return
  if (!isPermissionGranted(pluginId, permission)) {
    throw new Error(`插件 ${pluginId} 执行 ${action} 需要权限 ${permission}（未声明或已被撤销）`)
  }
}

/** LibraryWork → 契约里的 LibraryWorkSummary */
function toLibraryWorkSummary(work: LibraryWork) {
  return {
    source: work.source,
    workId: work.workId,
    name: work.name,
    maker: work.maker || undefined,
    coverUrl: work.coverUrl || undefined,
    playStatus: work.playStatus || undefined,
    metrics: {
      playSeconds: work.playTimeTotalSeconds ?? 0,
      userRating: work.userRating ?? 0,
      webRating: work.webRating ?? 0,
    },
  }
}

/** stats 动作的区间入参 → StatsRange */
function toStatsRange(data: Record<string, unknown>): StatsRange {
  return {
    from: typeof data.from === 'string' ? data.from : '',
    to: typeof data.to === 'string' ? data.to : '',
    source: (typeof data.source === 'string' ? data.source : '') as StatsSource,
  }
}

/** 执行宿主动作；未知动作或权限不足直接抛错 */
export async function invokeHostAction(
  pluginId: string,
  action: string,
  payload?: unknown,
): Promise<unknown> {
  if (!Object.prototype.hasOwnProperty.call(ACTION_PERMISSIONS, action)) {
    throw new Error(`未知的宿主动作 ${action}`)
  }
  assertPermission(pluginId, action, ACTION_PERMISSIONS[action])
  const data = asRecord(payload)

  switch (action) {
    case 'host.info':
      return {
        pluginId,
        apiVersion: pluginHost.hostInfo.apiVersion,
        appVersion: pluginHost.hostInfo.appVersion,
      }

    case 'library.list': {
      const source = typeof data.source === 'string' ? data.source : ''
      const keyword = typeof data.keyword === 'string' ? data.keyword.trim().toLowerCase() : ''
      const works = await libraryApi.list(source)
      return works
        .filter((work) => !keyword || work.name.toLowerCase().includes(keyword))
        .map(toLibraryWorkSummary)
    }

    case 'library.get': {
      const source = typeof data.source === 'string' ? data.source.trim() : ''
      const workId = typeof data.workId === 'string' ? data.workId.trim() : ''
      if (!source || !workId) throw new Error('library.get 需要 source 与 workId')
      return await libraryApi.fetch('', workId, false, source as LibrarySource)
    }

    case 'todo.list':
      return await todoApi.getAll()

    case 'todo.add': {
      const title = typeof data.title === 'string' ? data.title.trim() : ''
      if (!title) throw new Error('todo.add 需要 title')
      const description = typeof data.description === 'string' ? data.description : undefined
      return await todoApi.create({ title, description })
    }

    case 'todo.update': {
      const id = Number(data.id)
      if (!Number.isFinite(id)) throw new Error('todo.update 需要 id')
      const dto: UpdateTodoDTO = {}
      if (typeof data.title === 'string') dto.title = data.title
      if (typeof data.description === 'string') dto.description = data.description
      if (typeof data.completed === 'boolean') dto.completed = data.completed
      return await todoApi.update(id, dto)
    }

    case 'todo.remove': {
      const id = Number(data.id)
      if (!Number.isFinite(id)) throw new Error('todo.remove 需要 id')
      await todoApi.delete(id)
      return { ok: true }
    }

    case 'stats.overview':
      return await statsApi.overview(toStatsRange(data))

    case 'stats.dayTotals':
      return await statsApi.dayTotals(toStatsRange(data))

    case 'http.request': {
      if (typeof data.url !== 'string' || !data.url.trim()) throw new Error('http.request 需要 url')
      if (data.body !== undefined && typeof data.body !== 'string') {
        throw new Error('http.request 的 body 必须是字符串')
      }
      const headers: Record<string, string> = {}
      if (data.headers && typeof data.headers === 'object') {
        for (const [name, value] of Object.entries(data.headers as Record<string, unknown>)) {
          if (typeof value === 'string') headers[name] = value
        }
      }
      const request: HTTPRequest = {
        url: data.url,
        method: typeof data.method === 'string' ? data.method : undefined,
        headers: Object.keys(headers).length > 0 ? headers : undefined,
        body: typeof data.body === 'string' ? data.body : undefined,
        timeoutMs: typeof data.timeoutMs === 'number' ? data.timeoutMs : undefined,
      }
      return await pluginServiceApi.httpRequest(pluginId, request)
    }

    default:
      throw new Error(`未知的宿主动作 ${action}`)
  }
}
