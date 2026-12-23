// frontend/src/services/windowService.ts
//
// 窗口控制（最小化 / 最大化 / 关闭 / 隐藏 / 鼠标移动）的声明文件；实现见 ./windowService.impl.ts。

/** 窗口控制接口。 */
export interface WindowApi {
  /** 最小化窗口。 */
  minimize(): Promise<void>
  /** 切换最大化状态。 */
  toggleMaximize(): Promise<void>
  /** 窗口当前是否最大化。 */
  isMaximised(): Promise<boolean>
  /** 关闭窗口。 */
  close(): Promise<void>
  /** 隐藏窗口到系统托盘。 */
  hide(): Promise<void>
  /** 把系统鼠标指针平滑移到窗口客户区坐标 (x, y)，scale 为 devicePixelRatio。 */
  moveCursorToPoint(
    x: number,
    y: number,
    viewportW: number,
    viewportH: number,
    scale: number,
  ): Promise<boolean>
}

export { windowApi } from './windowService.impl'
