// frontend/src/utils/log.ts
// 前端日志入口：把关键操作与错误写入后端日志（logs/YYYY-MM-DD.log 的 frontend 分类）。
// 后端 LogService 未就绪或写入失败时静默忽略，不影响界面流程。

import { logApi } from '../services/logService'

/** 把任意值整理成一行日志文本（Error 取 message，过长的对象截断）。 */
export function describeError(err: unknown): string {
  if (err instanceof Error) return err.message || err.name || 'Error'
  if (typeof err === 'string') return err
  try {
    const text = JSON.stringify(err)
    return text && text.length > 300 ? `${text.slice(0, 300)}…` : (text ?? String(err))
  } catch {
    return String(err)
  }
}

async function write(level: 'error' | 'warn' | 'info' | 'debug', scope: string, message: string) {
  try {
    await logApi.write(level, `[${scope}] ${message}`)
  } catch {
    // 日志失败不影响主流程
  }
}

/** 记录 info 级别前端日志 */
export function logInfo(scope: string, message: string): void {
  void write('info', scope, message)
}

/** 记录 warn 级别前端日志 */
export function logWarn(scope: string, message: string): void {
  void write('warn', scope, message)
}

/** 记录 error 级别前端日志 */
export function logError(scope: string, err: unknown, message?: string): void {
  const detail = describeError(err)
  void write('error', scope, message ? `${message}: ${detail}` : detail)
}

/** 记录 debug 级别前端日志 */
export function logDebug(scope: string, message: string): void {
  void write('debug', scope, message)
}
