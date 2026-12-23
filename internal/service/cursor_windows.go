//go:build windows

// internal/service/cursor_windows.go
// Windows 下平滑移动系统鼠标指针到窗口内容区内的某个点（物理屏幕坐标）。

package service

import (
	"math"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32DLL          = windows.NewLazySystemDLL("user32.dll")
	procSetCursorPos   = user32DLL.NewProc("SetCursorPos")
	procGetCursorPos   = user32DLL.NewProc("GetCursorPos")
	procGetClientRect  = user32DLL.NewProc("GetClientRect")
	procClientToScreen = user32DLL.NewProc("ClientToScreen")
)

type winPoint struct {
	X int32
	Y int32
}

type winRect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

// moveCursorSmoothInWindow 把系统鼠标从当前位置平滑移动到窗口客户区内的 (x,y)。
//
// x/y 是前端 getBoundingClientRect 的 CSS 像素，viewportW/H 是内容区 CSS 尺寸；
// 用 Win32 GetClientRect 拿物理客户区尺寸，按比例映射（不依赖 DIP/DPR 换算），
// ClientToScreen 拿客户区在屏幕上的物理原点；再用 easeOutCubic 分步 SetCursorPos。
func moveCursorSmoothInWindow(hwnd uintptr, x, y, viewportW, viewportH float64, duration time.Duration) bool {
	if hwnd == 0 || viewportW <= 0 || viewportH <= 0 {
		return false
	}
	var rect winRect
	if r1, _, _ := procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rect))); r1 == 0 {
		return false
	}
	clientW := float64(rect.Right - rect.Left)
	clientH := float64(rect.Bottom - rect.Top)
	if clientW <= 0 || clientH <= 0 {
		return false
	}
	origin := winPoint{}
	if r1, _, _ := procClientToScreen.Call(hwnd, uintptr(unsafe.Pointer(&origin))); r1 == 0 {
		return false
	}
	targetX := int(origin.X) + int(math.Round(x/viewportW*clientW))
	targetY := int(origin.Y) + int(math.Round(y/viewportH*clientH))

	var cur winPoint
	if r1, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&cur))); r1 == 0 {
		cur.X = int32(targetX)
		cur.Y = int32(targetY)
	}
	startX, startY := int(cur.X), int(cur.Y)
	if startX == targetX && startY == targetY {
		return true
	}
	if duration <= 0 {
		duration = 260 * time.Millisecond
	}
	steps := int(duration / (16 * time.Millisecond))
	if steps < 8 {
		steps = 8
	}
	stepDelay := duration / time.Duration(steps)
	for i := 1; i <= steps; i++ {
		t := float64(i) / float64(steps)
		// easeOutCubic：先快后慢，指针落到目标时自然收住
		eased := 1 - math.Pow(1-t, 3)
		cx := startX + int(math.Round(float64(targetX-startX)*eased))
		cy := startY + int(math.Round(float64(targetY-startY)*eased))
		_, _, _ = procSetCursorPos.Call(uintptr(cx), uintptr(cy))
		if i < steps {
			time.Sleep(stepDelay)
		}
	}
	return true
}
