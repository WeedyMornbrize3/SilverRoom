// internal/service/window_api.go
//
// WindowService 的对外接口声明（Wails 绑定与前端调用的契约）；实现在同包其他文件。

package service

// WindowApi 是 WindowService 对外暴露的方法集合。
type WindowApi interface {
	CloseWindow()
	HideWindow()
	IsWindowMaximised() bool
	IsWindowVisible() bool
	MinimizeWindow()
	MoveCursorToWindowPoint(x, y, viewportW, viewportH, scale float64) bool
	ShowWindow()
	ToggleMaximizeWindow()
}

var _ WindowApi = (*WindowService)(nil)
