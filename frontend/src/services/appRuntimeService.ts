// frontend/src/services/appRuntimeService.ts
// 声明文件：类型 + AppRuntimeApi 接口 + 再导出，实现见 ./appRuntimeService.impl.ts。

import type { AppRuntimeDay } from '../../bindings/SilverRoom/internal/service/appruntime'

export type { AppRuntimeDay }

/** 应用自身运行时长接口（对应后端 AppRuntimeService） */
export interface AppRuntimeApi {
  /** 返回 [from, to]（本地日期 YYYY-MM-DD，闭区间；空串不限该侧）内每天的运行秒数 */
  dayTotals(from: string, to: string): Promise<AppRuntimeDay[]>
}

export { appRuntimeApi } from './appRuntimeService.impl'
