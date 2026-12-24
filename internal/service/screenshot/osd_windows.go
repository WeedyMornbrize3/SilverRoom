//go:build windows

// internal/service/screenshot/osd_windows.go
//
// Windows 截图提醒 OSD：分层置顶工具窗（不激活、鼠标穿透），GDI 渲染文字遮罩后在 Go 里合成
// 圆角底色/对勾/文字的预乘 BGRA 像素，UpdateLayeredWindow 显示约 2.5 秒后销毁。
// 位置计算与像素合成见 osd_logic.go，保存成功后的调用点见 service.go。

package screenshot

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"SilverRoom/internal/applog"
	"golang.org/x/sys/windows"
)

const (
	wsPopup         = 0x80000000
	wsExTopmost     = 0x00000008
	wsExTransparent = 0x00000020
	wsExLayered     = 0x00080000
	wsExNoActivate  = 0x08000000

	swpNoSize     = 0x0001
	swpNoMove     = 0x0002
	swpNoActivate = 0x0010
	swpShowWindow = 0x0040
	hwndTopmost   = ^uintptr(0) // HWND_TOPMOST = -1

	ulwAlpha   = 0x00000002
	acSrcOver  = 0x00
	acSrcAlpha = 0x01

	dtLeft             = 0x00000000
	dtVCenter          = 0x00000004
	dtSingleLine       = 0x00000020
	dtNoPrefix         = 0x00000800
	bkTransparent      = 1
	defaultCharset     = 1
	antiAliasedQuality = 4
	fwNormal           = 400
)

var (
	osdUser32   = windows.NewLazySystemDLL("user32.dll")
	osdGdi32    = windows.NewLazySystemDLL("gdi32.dll")
	osdKernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procRegisterClassExW    = osdUser32.NewProc("RegisterClassExW")
	procCreateWindowExW     = osdUser32.NewProc("CreateWindowExW")
	procDestroyWindow       = osdUser32.NewProc("DestroyWindow")
	procSetWindowPos        = osdUser32.NewProc("SetWindowPos")
	procUpdateLayeredWindow = osdUser32.NewProc("UpdateLayeredWindow")
	procDefWindowProcW      = osdUser32.NewProc("DefWindowProcW")
	procDrawTextW           = osdUser32.NewProc("DrawTextW")

	procCreateDIBSection = osdGdi32.NewProc("CreateDIBSection")
	procCreateFontW      = osdGdi32.NewProc("CreateFontW")
	procSetBkMode        = osdGdi32.NewProc("SetBkMode")
	procSetTextColor     = osdGdi32.NewProc("SetTextColor")

	procGetModuleHandleW = osdKernel32.NewProc("GetModuleHandleW")
)

// wndClassExW 对应 Win32 WNDCLASSEXW。
type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

// blendFunction 对应 Win32 BLENDFUNCTION。
type blendFunction struct {
	BlendOp             byte
	BlendFlags          byte
	SourceConstantAlpha byte
	AlphaFormat         byte
}

// winSize 对应 Win32 SIZE。
type winSize struct {
	Cx int32
	Cy int32
}

var (
	osdClassName, _     = windows.UTF16PtrFromString("SilverRoomScreenshotOSD")
	osdWindowTitle, _   = windows.UTF16PtrFromString("SilverRoom 截图已保存")
	osdFontFaceUTF16, _ = windows.UTF16PtrFromString(osdFontFace)
	osdTextUTF16, _     = windows.UTF16PtrFromString(osdText)
	osdClassMu          sync.Mutex
	osdClassReady       bool
	osdPlaceCh          = make(chan osdPlacement, 1)
	osdStartOnce        sync.Once
)

// osdPlacement 是 OSD 窗口左上角的屏幕坐标。
type osdPlacement struct {
	x int32
	y int32
}

// osdWndProc 只把消息交给 DefWindowProcW；OSD 不处理消息，回调里不能 panic。
var osdWndProc = syscall.NewCallback(func(hwnd, msg, wparam, lparam uintptr) uintptr {
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wparam, lparam)
	return r
})

// showSavedOSD 在截图保存成功后异步显示游戏内提示；找不到对应游戏或显示失败只记日志，不影响主流程。
func (s *ScreenshotService) showSavedOSD(source, workID string) {
	if s == nil {
		return
	}
	target, ok := osdTrackedTarget(s, source, workID)
	if !ok {
		applog.Debug("screenshot", "未找到截图对应的跟踪游戏，跳过 OSD")
		return
	}
	go osdShowForTarget(target)
}

// osdTrackedTarget 从跟踪表里取回本次截图对应的游戏条目。
func osdTrackedTarget(s *ScreenshotService, source, workID string) (trackedGame, bool) {
	key := workKey(normalizeSource(source), normalizeWorkID(workID))
	for _, e := range s.snapshotTracked() {
		if e.key == key {
			return e, true
		}
	}
	return trackedGame{}, false
}

// osdShowForTarget 定位目标游戏的当前主窗口，把屏幕坐标投递给 OSD 线程。
func osdShowForTarget(target trackedGame) {
	defer func() {
		if r := recover(); r != nil {
			applog.Warn("screenshot", "显示截图 OSD 异常: %v", r)
		}
	}()
	hwnd, err := findGameWindow(target)
	if err != nil {
		applog.Debug("screenshot", "游戏窗口不可用，跳过 OSD: %v", err)
		return
	}
	var rect winRect
	if r, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rect))); r == 0 {
		applog.Debug("screenshot", "读取游戏窗口矩形失败，跳过 OSD")
		return
	}
	x, y := computeOSDPosition(rect.Left, rect.Top, rect.Right, rect.Bottom, osdWidth, osdHeight, osdMargin)
	osdRequestShow(osdPlacement{x: x, y: y})
}

// osdRequestShow 把显示请求投递给 OSD 线程；缓冲为 1，只保留最新请求，连续截图不会堆积。
func osdRequestShow(p osdPlacement) {
	osdStartOnce.Do(func() { go osdLoop() })
	select {
	case osdPlaceCh <- p:
	default:
		select {
		case <-osdPlaceCh:
		default:
		}
		select {
		case osdPlaceCh <- p:
		default:
		}
	}
}

// osdLoop 独占一个系统线程管理唯一的 OSD 窗口：收到请求就创建/移动并刷新内容、重置计时，
// 计时到期销毁窗口后等待下一次请求；连续截图复用同一窗口并重置计时。
func osdLoop() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	var hwnd uintptr
	timer := time.NewTimer(osdDuration)
	if !timer.Stop() {
		select {
		case <-timer.C:
		default:
		}
	}
	defer func() {
		timer.Stop()
		if hwnd != 0 {
			procDestroyWindow.Call(hwnd)
		}
	}()

	visible := false
	for {
		if !visible {
			p, ok := <-osdPlaceCh
			if !ok {
				return
			}
			hwnd = osdApply(hwnd, p)
			if hwnd != 0 {
				visible = true
				osdResetTimer(timer)
			}
			continue
		}
		select {
		case p := <-osdPlaceCh:
			hwnd = osdApply(hwnd, p)
			if hwnd != 0 {
				osdResetTimer(timer)
			}
		case <-timer.C:
			visible = false
			if hwnd != 0 {
				procDestroyWindow.Call(hwnd)
				hwnd = 0
			}
		}
	}
}

// osdResetTimer 把隐藏计时重置为完整时长。
func osdResetTimer(t *time.Timer) {
	if !t.Stop() {
		select {
		case <-t.C:
		default:
		}
	}
	t.Reset(time.Until(osdDeadline(time.Now())))
}

// osdApply 确保窗口存在并显示新位置与内容；失败时销毁窗口返回 0。
func osdApply(hwnd uintptr, p osdPlacement) uintptr {
	if hwnd == 0 {
		h, err := osdCreateWindow()
		if err != nil {
			applog.Debug("screenshot", "创建截图 OSD 窗口失败: %v", err)
			return 0
		}
		hwnd = h
	}
	if err := osdRenderAndShow(hwnd, p); err != nil {
		applog.Debug("screenshot", "显示截图 OSD 失败: %v", err)
		procDestroyWindow.Call(hwnd)
		return 0
	}
	return hwnd
}

// ensureOSDClass 注册一次 OSD 窗口类（已注册则直接通过）。
func ensureOSDClass() error {
	osdClassMu.Lock()
	defer osdClassMu.Unlock()
	if osdClassReady {
		return nil
	}
	hInstance, _, _ := procGetModuleHandleW.Call(0)
	wc := wndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		lpfnWndProc:   osdWndProc,
		hInstance:     hInstance,
		lpszClassName: osdClassName,
	}
	atom, _, errno := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	if atom == 0 && !errors.Is(errno, windows.ERROR_CLASS_ALREADY_EXISTS) {
		return fmt.Errorf("RegisterClassExW 失败: %v", errno)
	}
	osdClassReady = true
	return nil
}

// osdCreateWindow 创建隐藏的分层弹出窗：置顶、不激活、鼠标穿透、不占任务栏。
func osdCreateWindow() (uintptr, error) {
	if err := ensureOSDClass(); err != nil {
		return 0, err
	}
	hInstance, _, _ := procGetModuleHandleW.Call(0)
	exStyle := uintptr(wsExLayered | wsExToolWindow | wsExTopmost | wsExNoActivate | wsExTransparent)
	hwnd, _, errno := procCreateWindowExW.Call(
		exStyle,
		uintptr(unsafe.Pointer(osdClassName)),
		uintptr(unsafe.Pointer(osdWindowTitle)),
		uintptr(wsPopup),
		0, 0, uintptr(osdWidth), uintptr(osdHeight),
		0, 0, hInstance, 0,
	)
	if hwnd == 0 {
		return 0, fmt.Errorf("CreateWindowExW 失败: %v", errno)
	}
	return hwnd, nil
}

// osdRenderAndShow 生成 OSD 像素，经 32 位 DIB 交给 UpdateLayeredWindow 定位显示，并重申置顶但不激活。
func osdRenderAndShow(hwnd uintptr, p osdPlacement) error {
	pixels := make([]byte, osdWidth*osdHeight*4)
	renderOSDBackground(pixels, osdWidth, osdHeight)
	if mask, err := renderOSDTextMask(); err != nil {
		applog.Debug("screenshot", "渲染截图 OSD 文字失败: %v", err)
	} else {
		compositeOSDText(pixels, mask, osdWidth, osdHeight)
	}

	screenDC, _, _ := procGetDC.Call(0)
	if screenDC == 0 {
		return errors.New("获取屏幕 DC 失败")
	}
	defer procReleaseDC.Call(0, screenDC)
	memDC, _, _ := procCreateCompatibleDC.Call(screenDC)
	if memDC == 0 {
		return errors.New("创建内存 DC 失败")
	}
	defer procDeleteDC.Call(memDC)

	info := bitmapInfo{}
	info.Header.Size = uint32(unsafe.Sizeof(info.Header))
	info.Header.Width = int32(osdWidth)
	info.Header.Height = -int32(osdHeight) // 负数 = top-down 行序
	info.Header.Planes = 1
	info.Header.BitCount = 32
	info.Header.Compression = 0 // BI_RGB
	var bits unsafe.Pointer
	hbmp, _, _ := procCreateDIBSection.Call(
		screenDC, uintptr(unsafe.Pointer(&info)), uintptr(dibRGBColors),
		uintptr(unsafe.Pointer(&bits)), 0, 0,
	)
	if hbmp == 0 || bits == nil {
		return errors.New("创建分层窗口位图失败")
	}
	oldObject, _, _ := procSelectObject.Call(memDC, hbmp)
	restored := false
	restoreOld := func() {
		if !restored && oldObject != 0 {
			procSelectObject.Call(memDC, oldObject)
			restored = true
		}
	}
	defer func() {
		restoreOld()
		procDeleteObject.Call(hbmp)
	}()

	copy(unsafe.Slice((*byte)(bits), len(pixels)), pixels)

	pos := winPoint{X: p.x, Y: p.y}
	size := winSize{Cx: osdWidth, Cy: osdHeight}
	src := winPoint{}
	blend := blendFunction{BlendOp: acSrcOver, BlendFlags: 0, SourceConstantAlpha: 255, AlphaFormat: acSrcAlpha}
	r, _, errno := procUpdateLayeredWindow.Call(
		hwnd, screenDC,
		uintptr(unsafe.Pointer(&pos)), uintptr(unsafe.Pointer(&size)),
		memDC, uintptr(unsafe.Pointer(&src)),
		0, uintptr(unsafe.Pointer(&blend)), uintptr(ulwAlpha),
	)
	if r == 0 {
		return fmt.Errorf("UpdateLayeredWindow 失败: %v", errno)
	}
	// 注意：SWP_NOACTIVATE 保证显示/置顶不抢游戏焦点。
	r, _, errno = procSetWindowPos.Call(
		hwnd, hwndTopmost, 0, 0, 0, 0,
		uintptr(swpNoMove|swpNoSize|swpNoActivate|swpShowWindow),
	)
	if r == 0 {
		return fmt.Errorf("SetWindowPos 失败: %v", errno)
	}
	return nil
}

// renderOSDTextMask 用 GDI 把提示文字画到 32 位 DIB，返回每像素 1 字节的覆盖率遮罩（0-255）。
func renderOSDTextMask() ([]byte, error) {
	screenDC, _, _ := procGetDC.Call(0)
	if screenDC == 0 {
		return nil, errors.New("获取屏幕 DC 失败")
	}
	defer procReleaseDC.Call(0, screenDC)
	memDC, _, _ := procCreateCompatibleDC.Call(screenDC)
	if memDC == 0 {
		return nil, errors.New("创建内存 DC 失败")
	}
	defer procDeleteDC.Call(memDC)

	info := bitmapInfo{}
	info.Header.Size = uint32(unsafe.Sizeof(info.Header))
	info.Header.Width = int32(osdWidth)
	info.Header.Height = -int32(osdHeight)
	info.Header.Planes = 1
	info.Header.BitCount = 32
	info.Header.Compression = 0
	var bits unsafe.Pointer
	hbmp, _, _ := procCreateDIBSection.Call(
		screenDC, uintptr(unsafe.Pointer(&info)), uintptr(dibRGBColors),
		uintptr(unsafe.Pointer(&bits)), 0, 0,
	)
	if hbmp == 0 || bits == nil {
		return nil, errors.New("创建文字遮罩位图失败")
	}
	raw := unsafe.Slice((*byte)(bits), osdWidth*osdHeight*4)
	clear(raw)

	oldObject, _, _ := procSelectObject.Call(memDC, hbmp)
	restored := false
	restoreOld := func() {
		if !restored && oldObject != 0 {
			procSelectObject.Call(memDC, oldObject)
			restored = true
		}
	}
	defer func() {
		restoreOld()
		procDeleteObject.Call(hbmp)
	}()

	fontHeight := int32(-osdFontHeight)
	font, _, _ := procCreateFontW.Call(
		uintptr(fontHeight), 0, 0, 0, uintptr(fwNormal),
		0, 0, 0, uintptr(defaultCharset), 0, 0, uintptr(antiAliasedQuality), 0,
		uintptr(unsafe.Pointer(osdFontFaceUTF16)),
	)
	if font != 0 {
		oldFont, _, _ := procSelectObject.Call(memDC, font)
		defer func() {
			if oldFont != 0 {
				procSelectObject.Call(memDC, oldFont)
			}
			procDeleteObject.Call(font)
		}()
	}
	procSetBkMode.Call(memDC, uintptr(bkTransparent))
	procSetTextColor.Call(memDC, osdRGB(osdTextR, osdTextG, osdTextB))

	rect := winRect{Left: osdTextLeft, Top: 0, Right: osdTextRight, Bottom: osdHeight}
	procDrawTextW.Call(
		memDC, uintptr(unsafe.Pointer(osdTextUTF16)), ^uintptr(0),
		uintptr(unsafe.Pointer(&rect)),
		uintptr(dtLeft|dtVCenter|dtSingleLine|dtNoPrefix),
	)

	mask := make([]byte, osdWidth*osdHeight)
	for i := range mask {
		p := raw[i*4 : i*4+4]
		v := p[0]
		if p[1] > v {
			v = p[1]
		}
		if p[2] > v {
			v = p[2]
		}
		mask[i] = v
	}
	return mask, nil
}

// osdRGB 把 RGB 分量组装成 Win32 COLORREF。
func osdRGB(r, g, b byte) uintptr {
	return uintptr(r) | uintptr(g)<<8 | uintptr(b)<<16
}
