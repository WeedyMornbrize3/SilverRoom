//go:build !windows

// internal/service/cursor_other.go
// 非 Windows 平台占位：不支持移动系统鼠标指针。

package service

import "time"

func moveCursorSmoothInWindow(hwnd uintptr, x, y, viewportW, viewportH float64, duration time.Duration) bool {
	return false
}
