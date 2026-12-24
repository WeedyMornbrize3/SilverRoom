//go:build windows

// internal/service/screenshot/osd_live_windows_test.go
//
// 可选的真实 OSD 验证（默认跳过）：在桌面创建分层提示窗，验证置顶/不激活/穿透/工具窗样式、
// 位置、文字遮罩可渲染、连续显示复用与重置计时、到期销毁。

package screenshot

import (
	"os"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procFindWindowW = osdUser32.NewProc("FindWindowW")

// TestLiveOSD 需要可见桌面，设置环境变量后运行：
//
//	SILVERROOM_LIVE_OSD=1 go test ./internal/service/screenshot/ -run TestLiveOSD -v
func TestLiveOSD(t *testing.T) {
	if os.Getenv("SILVERROOM_LIVE_OSD") != "1" {
		t.Skip("设置 SILVERROOM_LIVE_OSD=1 才运行真实 OSD 验证")
	}
	if windows.GetForegroundWindow() == 0 {
		t.Skip("当前环境没有可见桌面（可能是无头会话），跳过真实 OSD 验证")
	}

	className, _ := windows.UTF16PtrFromString("SilverRoomScreenshotOSD")
	findOSD := func() uintptr {
		h, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(className)), 0)
		return h
	}

	// 文字遮罩：GDI 用 Microsoft YaHei UI 把「截图已保存」画进遮罩，中文区域应有足够多非零像素。
	mask, err := renderOSDTextMask()
	if err != nil {
		t.Fatalf("渲染 OSD 文字遮罩失败: %v", err)
	}
	covered := 0
	for y := 0; y < osdHeight; y++ {
		for x := osdTextLeft; x < osdTextRight; x++ {
			if mask[y*osdWidth+x] > 0 {
				covered++
			}
		}
	}
	if covered < 100 {
		t.Fatalf("文字遮罩覆盖率过低，中文可能未渲染：%d 像素", covered)
	}

	place := osdPlacement{x: 200, y: 160}
	foregroundBefore := windows.GetForegroundWindow()
	osdRequestShow(place)

	var hwnd uintptr
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if hwnd = findOSD(); hwnd != 0 && windows.IsWindowVisible(windows.HWND(hwnd)) {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if hwnd == 0 || !windows.IsWindowVisible(windows.HWND(hwnd)) {
		t.Fatal("OSD 窗口未在预期时间内显示")
	}
	t.Cleanup(func() {
		if h := findOSD(); h != 0 {
			procDestroyWindow.Call(h)
		}
	})

	// 窗口样式：置顶、不激活、鼠标穿透、分层、工具窗（不占任务栏）。
	exStyle, _, _ := procGetWindowLongW.Call(hwnd, uintptr(gwlExStyle))
	wantBits := uint32(wsExTopmost | wsExNoActivate | wsExTransparent | wsExLayered | wsExToolWindow)
	if got := uint32(exStyle) & wantBits; got != wantBits {
		t.Fatalf("扩展样式缺少必要位：期望 %#x，实际 %#x", wantBits, got)
	}
	// 位置与尺寸：由 UpdateLayeredWindow 放到请求的屏幕坐标。
	var wr winRect
	if r, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&wr))); r == 0 {
		t.Fatal("读取 OSD 窗口矩形失败")
	}
	if wr.Left != place.x || wr.Top != place.y || wr.Right-wr.Left != osdWidth || wr.Bottom-wr.Top != osdHeight {
		t.Fatalf("OSD 窗口矩形不符：期望 (%d,%d) %dx%d，实际 %+v", place.x, place.y, osdWidth, osdHeight, wr)
	}
	// 不抢焦点：前台窗口保持不变。
	time.Sleep(300 * time.Millisecond)
	if fg := windows.GetForegroundWindow(); fg != foregroundBefore {
		t.Fatalf("OSD 显示后前台窗口发生变化：之前 %v 现在 %v", foregroundBefore, fg)
	}

	// 连续显示：第二次请求复用同一窗口并重置计时，1.5 秒后窗口仍在且位置已更新。
	osdRequestShow(osdPlacement{x: 260, y: 200})
	time.Sleep(1500 * time.Millisecond)
	reused := findOSD()
	if reused == 0 || reused != hwnd {
		t.Fatalf("连续截图的 OSD 应复用同一窗口：原 %v 现 %v", hwnd, reused)
	}
	var moved winRect
	if r, _, _ := procGetWindowRect.Call(reused, uintptr(unsafe.Pointer(&moved))); r == 0 || moved.Left != 260 || moved.Top != 200 {
		t.Fatalf("连续显示应移动到新位置 (260,200)，实际 %+v", moved)
	}
	// 到期销毁：从最后一次请求起算约 2.5 秒后窗口应消失。
	hideBy := time.Now().Add(3 * time.Second)
	for time.Now().Before(hideBy) && findOSD() != 0 {
		time.Sleep(100 * time.Millisecond)
	}
	if h := findOSD(); h != 0 {
		t.Fatal("OSD 窗口应在显示约 2.5 秒后销毁")
	}
}
