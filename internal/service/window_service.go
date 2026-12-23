// internal/service/window_service.go
//
// 主窗口控制：最小化 / 最大化 / 关闭 / 隐藏与恢复、状态查询、平滑移动系统鼠标指针。
// 窗口创建与系统托盘见 main.go。

package service

import (
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// WindowService 主窗口控制服务，包装 application.WebviewWindow。
type WindowService struct {
	Window *application.WebviewWindow
}

// MinimizeWindow 最小化窗口。
func (w *WindowService) MinimizeWindow() {
	if w.Window != nil {
		w.Window.Minimise()
	}
}

// ToggleMaximizeWindow 在最大化与还原之间切换。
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

// CloseWindow 关闭主窗口。
func (w *WindowService) CloseWindow() {
	if w.Window != nil {
		w.Window.Close()
	}
}

// IsWindowMaximised 返回窗口当前是否最大化。
func (w *WindowService) IsWindowMaximised() bool {
	if w.Window != nil {
		return w.Window.IsMaximised()
	}
	return false
}

// HideWindow 隐藏到后台（不占任务栏）。
// 注意：与 MinimizeWindow 的区别是隐藏后完全不可见，只能靠系统托盘图标唤回；
// 调用前托盘必须已创建（见 main.go 的 setupSystemTray）。
func (w *WindowService) HideWindow() {
	if w.Window != nil {
		w.Window.Hide()
	}
}

// ShowWindow 从后台恢复显示并聚焦。
func (w *WindowService) ShowWindow() {
	if w.Window != nil {
		w.Window.Show().Focus()
	}
}

// IsWindowVisible 返回窗口当前是否可见（前端据此判断是否处于后台）。
func (w *WindowService) IsWindowVisible() bool {
	if w.Window != nil {
		return w.Window.IsVisible()
	}
	return false
}

// MoveCursorToWindowPoint 把系统鼠标指针平滑移动到窗口内容区内的某个点。
//
// 坐标来自前端 getBoundingClientRect() 的 CSS 像素（x/y 为相对内容区左上角，
// viewportW/H 为内容区宽高）。Windows 下用窗口 HWND 的 GetClientRect + ClientToScreen
// 映射到物理屏幕坐标，再用 easeOutCubic 分步移动指针；
// scale 参数仅用于兼容已生成的绑定签名（实际换算按物理客户区与视口比例做）。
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
