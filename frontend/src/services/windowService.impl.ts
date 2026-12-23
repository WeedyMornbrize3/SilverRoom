// frontend/src/services/windowService.impl.ts
//
// 窗口控制的实现：封装 Wails 窗口绑定；声明见 ./windowService.ts。
import {
  MinimizeWindow,
  HideWindow,
  ToggleMaximizeWindow,
  CloseWindow,
  IsWindowMaximised,
  MoveCursorToWindowPoint,
} from '../../bindings/SilverRoom/internal/service/windowservice'
import type { WindowApi } from './windowService'

export const windowApi: WindowApi = {
  async minimize() {
    await MinimizeWindow()
  },
  async toggleMaximize() {
    await ToggleMaximizeWindow()
  },
  async isMaximised() {
    return await IsWindowMaximised()
  },
  async close() {
    await CloseWindow()
  },
  async hide() {
    await HideWindow()
  },
  async moveCursorToPoint(x, y, viewportW, viewportH, scale) {
    return await MoveCursorToWindowPoint(x, y, viewportW, viewportH, scale)
  },
}
