// frontend/src/services/appRuntimeService.impl.ts
// 实现文件：声明见 ./appRuntimeService.ts。

import { AppRuntimeService } from '../../bindings/SilverRoom/internal/service/appruntime'
import type { AppRuntimeApi, AppRuntimeDay } from './appRuntimeService'

export const appRuntimeApi: AppRuntimeApi = {
  async dayTotals(from: string, to: string): Promise<AppRuntimeDay[]> {
    const rows = await AppRuntimeService.DayTotals(from, to)
    return Array.isArray(rows) ? rows : []
  },
}
