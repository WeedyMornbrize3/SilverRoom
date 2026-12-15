package service

import (
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

type WindowService struct {
	Window *application.WebviewWindow
}

// 窗口控制方法：最小化

func (w *WindowService) MinimizeWindow() {
	if w.Window != nil {
		w.Window.Minimise()
	}
}

// 窗口控制方法：最大化/还原
func (w *WindowService) ToggleMaximizeWindow() {
	if w.Window == nil {
		return
	}
	if w.Window.IsMaximised() {
		w.Window.UnMaximise()
	} else {
		w.Window.Maximise()
	}
}

// 窗口控制方法：关闭
func (w *WindowService) CloseWindow() {
	if w.Window != nil {
		w.Window.Close()
	}
}

// 窗口控制方法：获取窗口状态（让前端知道当前是否最大化）
func (w *WindowService) IsWindowMaximised() bool {
	if w.Window != nil {
		return w.Window.IsMaximised()
	}
	return false
}

// 窗口控制方法：隐藏到后台（不占任务栏）。
// ⚠️ 与 MinimizeWindow 的区别：最小化仍留在任务栏，隐藏则完全不可见，
// 只能靠系统托盘图标唤回——所以托盘必须已创建（见 main.go 的 setupSystemTray）。
func (w *WindowService) HideWindow() {
	if w.Window != nil {
		w.Window.Hide()
	}
}

// 窗口控制方法：从后台恢复显示并聚焦
func (w *WindowService) ShowWindow() {
	if w.Window != nil {
		w.Window.Show().Focus()
	}
}

// 窗口控制方法：当前是否可见（前端可据此判断自己是否处于后台）
func (w *WindowService) IsWindowVisible() bool {
	if w.Window != nil {
		return w.Window.IsVisible()
	}
	return false
}

// MoveCursorToWindowPoint 把系统鼠标指针**平滑移动**到窗口内容区内的某个点。
//
// 坐标来自前端 `getBoundingClientRect()` 的 CSS 像素（x/y 为相对内容区左上角，
// viewportW/H 为内容区宽高）。Windows 下直接用窗口 HWND 的 GetClientRect +
// ClientToScreen 映射到物理屏幕坐标，再用 easeOutCubic 分步移动指针；
// scale 参数保留是为了兼容已生成的绑定签名（实际换算按物理客户区/视口比例做）。
func (w *WindowService) MoveCursorToWindowPoint(x, y, viewportW, viewportH, scale float64) bool {
	if w.Window == nil || viewportW <= 0 || viewportH <= 0 {
		return false
	}
	_ = scale
	native := w.Window.NativeWindow()
	if native == nil {
		return false
	}
	return moveCursorSmoothInWindow(uintptr(native), x, y, viewportW, viewportH, 260*time.Millisecond)
}
