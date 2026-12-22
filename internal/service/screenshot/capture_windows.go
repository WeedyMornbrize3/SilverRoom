//go:build windows

// internal/service/screenshot/capture_windows.go
//
// Windows 下的游戏窗口定位与内容捕获（参考 internal/service/game/process_windows.go、
// internal/service/game/open_folder_windows.go 的写法，x/sys/windows + LazyDLL，不新增依赖）。
//
// 捕获口径（用户拍板）：
//  1. 只截当前游戏窗口的内容（不是整屏）；
//  2. 优先 PrintWindow(PW_RENDERFULLCONTENT) 取整个窗口位图再裁到客户区；
//  3. PrintWindow 调用失败或结果全黑时，回退到屏幕 BitBlt 客户区
//     （GetClientRect + ClientToScreen）。
//
// 已知限制：独占全屏（exclusive fullscreen）游戏、受保护内容（DRM）或部分 DirectX
// 交换链窗口，PrintWindow 可能失败/全黑，屏幕 BitBlt 也只能抓到桌面合成后的画面，
// 这类情况会返回错误（热键路径发 screenshot-error 事件），不会写出坏图。
package screenshot

import (
	"errors"
	"fmt"
	"image"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	captureUser32 = windows.NewLazySystemDLL("user32.dll")
	captureGdi32  = windows.NewLazySystemDLL("gdi32.dll")

	procGetWindowRect  = captureUser32.NewProc("GetWindowRect")
	procGetClientRect  = captureUser32.NewProc("GetClientRect")
	procClientToScreen = captureUser32.NewProc("ClientToScreen")
	procGetWindowLongW = captureUser32.NewProc("GetWindowLongW")
	procGetWindowTextW = captureUser32.NewProc("GetWindowTextW")
	procIsIconic       = captureUser32.NewProc("IsIconic")
	procGetDC          = captureUser32.NewProc("GetDC")
	procReleaseDC      = captureUser32.NewProc("ReleaseDC")
	procPrintWindow    = captureUser32.NewProc("PrintWindow")

	procCreateCompatibleDC     = captureGdi32.NewProc("CreateCompatibleDC")
	procCreateCompatibleBitmap = captureGdi32.NewProc("CreateCompatibleBitmap")
	procSelectObject           = captureGdi32.NewProc("SelectObject")
	procDeleteObject           = captureGdi32.NewProc("DeleteObject")
	procDeleteDC               = captureGdi32.NewProc("DeleteDC")
	procBitBlt                 = captureGdi32.NewProc("BitBlt")
	procGetDIBits              = captureGdi32.NewProc("GetDIBits")
)

const (
	gwlExStyle       = 0xFFFFFFEC // GWL_EXSTYLE = -20（按 32 位无符号传参）
	wsExToolWindow   = 0x00000080
	pwRenderFullCont = 0x00000002 // PW_RENDERFULLCONTENT
	srcCopy          = 0x00CC0020
	captureBltFlag   = 0x40000000 // CAPTUREBLT：把分层/叠加窗口一起抓进来
	dibRGBColors     = 0
)

type winRect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

type winPoint struct {
	X int32
	Y int32
}

// bitmapInfoHeader 对应 Win32 BITMAPINFOHEADER。
type bitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

// bitmapInfo 对应 Win32 BITMAPINFO（BI_RGB 32bpp 不需要调色板，留一个占位元素对齐结构即可）。
type bitmapInfo struct {
	Header bitmapInfoHeader
	Colors [1]uint32
}

// foregroundProcessID 返回当前前台窗口所属进程 PID；取不到返回 0。
func foregroundProcessID() uint32 {
	hwnd := windows.GetForegroundWindow()
	if hwnd == 0 {
		return 0
	}
	var pid uint32
	if _, err := windows.GetWindowThreadProcessId(hwnd, &pid); err != nil {
		return 0
	}
	return pid
}

// normalizeExeKey 把 exe 路径归一化成比较键（Windows 路径大小写不敏感）。
func normalizeExeKey(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	return strings.ToLower(filepath.Clean(path))
}

// findProcessByExePath 扫系统进程找映像路径等于 path 的 PID（GameService 上报时通常已有 PID，
// 这里只作为 PID 缺失时的兜底）。
func findProcessByExePath(path string) (uint32, bool) {
	targetKey := normalizeExeKey(path)
	if targetKey == "" {
		return 0, false
	}
	targetName := filepath.Base(strings.TrimSpace(path))

	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return 0, false
	}
	defer windows.CloseHandle(snapshot)

	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err := windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		name := windows.UTF16ToString(entry.ExeFile[:])
		if !strings.EqualFold(name, targetName) {
			continue
		}
		if processImageMatchesPID(entry.ProcessID, targetKey) {
			return entry.ProcessID, true
		}
	}
	return 0, false
}

// processImageMatchesPID 打开进程并比对完整映像路径。
func processImageMatchesPID(pid uint32, targetKey string) bool {
	if pid == 0 || targetKey == "" {
		return false
	}
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(handle)

	buffer := make([]uint16, windows.MAX_LONG_PATH)
	size := uint32(len(buffer))
	if err := windows.QueryFullProcessImageName(handle, 0, &buffer[0], &size); err != nil {
		return false
	}
	full := windows.UTF16ToString(buffer[:size])
	return normalizeExeKey(full) == targetKey
}

// windowEnumState 通过 lparam 传给 EnumWindows 回调的枚举状态。
type windowEnumState struct {
	pid      uint32
	exeKey   string
	pidCache map[uint32]bool
	cands    []windowCandidate
}

// enumMu 串行化窗口枚举；enumActive 是当前正在进行的枚举状态。
// 不通过 lparam 传 Go 指针再转回来：那会触发 go vet 的 unsafeptr 告警。
var (
	enumMu     sync.Mutex
	enumActive *windowEnumState
)

// enumWindowsCallback 是 EnumWindows 的全局回调（syscall.NewCallback 每个函数只建一次，避免泄漏）。
// 回调里绝不能 panic：只做简单的 Win32 调用与切片追加。
var enumWindowsCallback = syscall.NewCallback(func(hwnd, lparam uintptr) uintptr {
	state := enumActive
	if state == nil || hwnd == 0 {
		return 1
	}
	h := windows.HWND(hwnd)
	if !windows.IsWindowVisible(h) {
		return 1
	}
	var pid uint32
	if _, err := windows.GetWindowThreadProcessId(h, &pid); err != nil || pid == 0 {
		return 1
	}
	if state.pid != 0 {
		if pid != state.pid {
			return 1
		}
	} else if state.exeKey != "" {
		matched, ok := state.pidCache[pid]
		if !ok {
			matched = processImageMatchesPID(pid, state.exeKey)
			if state.pidCache == nil {
				state.pidCache = make(map[uint32]bool)
			}
			state.pidCache[pid] = matched
		}
		if !matched {
			return 1
		}
	} else {
		return 1
	}

	var client winRect
	if r, _, _ := procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&client))); r == 0 {
		return 1
	}
	clientW := int(client.Right - client.Left)
	clientH := int(client.Bottom - client.Top)
	if clientW <= 0 || clientH <= 0 {
		return 1
	}

	// 工具窗口也要收录：排序时排在后面，万一游戏只有工具窗口还能兜底。
	exStyle, _, _ := procGetWindowLongW.Call(hwnd, uintptr(gwlExStyle))
	iconic := false
	if r, _, _ := procIsIconic.Call(hwnd); r != 0 {
		iconic = true
	}
	var titleBuf [256]uint16
	titleLen, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&titleBuf[0])), uintptr(len(titleBuf)))
	title := ""
	if titleLen > 0 {
		title = windows.UTF16ToString(titleBuf[:titleLen])
	}

	state.cands = append(state.cands, windowCandidate{
		hwnd:    hwnd,
		pid:     pid,
		title:   title,
		clientW: clientW,
		clientH: clientH,
		area:    int64(clientW) * int64(clientH),
		tool:    int32(exStyle)&wsExToolWindow != 0,
		iconic:  iconic,
		titled:  strings.TrimSpace(title) != "",
	})
	return 1
})

// enumerateGameWindows 枚举可见顶层窗口：
//   - pid != 0：只收该进程的窗口；
//   - pid == 0：按 exeKey（小写完整映像路径）匹配窗口所属进程。
func enumerateGameWindows(pid uint32, exeKey string) []windowCandidate {
	enumMu.Lock()
	defer enumMu.Unlock()
	state := &windowEnumState{pid: pid, exeKey: exeKey, pidCache: make(map[uint32]bool)}
	enumActive = state
	defer func() { enumActive = nil }()
	_ = windows.EnumWindows(enumWindowsCallback, nil)
	return state.cands
}

// findGameWindow 找到跟踪中游戏的主窗口句柄。
// 先按 PID 找；PID 找不到可见窗口时再按 exe 映像路径兜底匹配（启动器/子进程等场景）。
func findGameWindow(target trackedGame) (uintptr, error) {
	pid := target.pid
	if pid == 0 && strings.TrimSpace(target.exePath) != "" {
		if found, ok := findProcessByExePath(target.exePath); ok {
			pid = found
		}
	}
	if pid != 0 {
		if best, ok := pickCaptureWindow(enumerateGameWindows(pid, "")); ok {
			if best.iconic {
				return 0, errors.New("游戏窗口已最小化，无法截图")
			}
			return best.hwnd, nil
		}
	}
	if exeKey := normalizeExeKey(target.exePath); exeKey != "" {
		if best, ok := pickCaptureWindow(enumerateGameWindows(0, exeKey)); ok {
			if best.iconic {
				return 0, errors.New("游戏窗口已最小化，无法截图")
			}
			return best.hwnd, nil
		}
	}
	return 0, errors.New("没有找到正在运行的游戏窗口（可能还在启动中）")
}

// captureWindowClient 捕获游戏窗口客户区画面：
// PrintWindow 优先，失败/全黑回退屏幕 BitBlt；两者都拿不到有效画面时返回错误。
func captureWindowClient(hwnd uintptr) (*image.RGBA, error) {
	if hwnd == 0 {
		return nil, errors.New("游戏窗口句柄无效")
	}
	var clientRect winRect
	if r, _, _ := procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&clientRect))); r == 0 {
		return nil, errors.New("读取游戏窗口客户区失败")
	}
	clientW := int(clientRect.Right - clientRect.Left)
	clientH := int(clientRect.Bottom - clientRect.Top)
	if clientW <= 0 || clientH <= 0 {
		return nil, errors.New("游戏窗口客户区尺寸无效（窗口可能已最小化）")
	}

	// ① 优先 PrintWindow(PW_RENDERFULLCONTENT) + 裁到客户区
	printImg, printErr := captureViaPrintWindow(hwnd, clientW, clientH)
	if printErr == nil && !isLikelyBlank(printImg) {
		return printImg, nil
	}

	// ② 回退：屏幕 BitBlt 客户区（被其他窗口遮挡时会截到遮挡内容，这是已知取舍）
	bltImg, bltErr := captureViaScreenBitBlt(hwnd, clientW, clientH)
	if bltErr != nil {
		if printErr != nil {
			return nil, fmt.Errorf("窗口内容捕获失败（PrintWindow: %v；屏幕回退: %v）", printErr, bltErr)
		}
		return nil, fmt.Errorf("屏幕回退捕获失败: %w", bltErr)
	}
	if isLikelyBlank(bltImg) {
		return nil, errors.New("捕获到的画面为空（可能是独占全屏或受保护内容，无法截图）")
	}
	return bltImg, nil
}

// captureViaPrintWindow 用 PrintWindow 抓取整个窗口位图，再按客户区在窗口里的偏移裁剪。
func captureViaPrintWindow(hwnd uintptr, clientW, clientH int) (*image.RGBA, error) {
	var winRectVal winRect
	if r, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&winRectVal))); r == 0 {
		return nil, errors.New("读取窗口矩形失败")
	}
	winW := int(winRectVal.Right - winRectVal.Left)
	winH := int(winRectVal.Bottom - winRectVal.Top)
	if winW <= 0 || winH <= 0 {
		return nil, errors.New("窗口尺寸无效")
	}

	pixels, err := grabWindowBitmap(winW, winH, func(memDC uintptr) bool {
		r, _, _ := procPrintWindow.Call(hwnd, memDC, uintptr(pwRenderFullCont))
		return r != 0
	})
	if err != nil {
		return nil, err
	}
	full := bgraToRGBA(pixels, winW, winH)

	// 位图比客户区还小（DPI 虚拟化等异常）：裁不出完整客户区，退回整窗位图（好过报错）
	if winW < clientW || winH < clientH {
		return full, nil
	}
	offsetX, offsetY := 0, 0
	origin := winPoint{}
	if r, _, _ := procClientToScreen.Call(hwnd, uintptr(unsafe.Pointer(&origin))); r != 0 {
		offsetX = int(origin.X - winRectVal.Left)
		offsetY = int(origin.Y - winRectVal.Top)
	}
	if offsetX < 0 {
		offsetX = 0
	}
	if offsetY < 0 {
		offsetY = 0
	}
	if offsetX+clientW > winW {
		offsetX = winW - clientW
	}
	if offsetY+clientH > winH {
		offsetY = winH - clientH
	}
	rect := image.Rect(offsetX, offsetY, offsetX+clientW, offsetY+clientH)
	return cropRGBA(full, rect), nil
}

// captureViaScreenBitBlt 从屏幕 BitBlt 游戏客户区（GetClientRect + ClientToScreen）。
func captureViaScreenBitBlt(hwnd uintptr, clientW, clientH int) (*image.RGBA, error) {
	origin := winPoint{}
	if r, _, _ := procClientToScreen.Call(hwnd, uintptr(unsafe.Pointer(&origin))); r == 0 {
		return nil, errors.New("定位游戏窗口客户区失败")
	}
	pixels, err := grabWindowBitmap(clientW, clientH, func(memDC uintptr) bool {
		screenDC, _, _ := procGetDC.Call(0)
		if screenDC == 0 {
			return false
		}
		defer procReleaseDC.Call(0, screenDC)
		r, _, _ := procBitBlt.Call(
			memDC, 0, 0,
			uintptr(clientW), uintptr(clientH),
			screenDC,
			uintptr(int(origin.X)), uintptr(int(origin.Y)),
			uintptr(srcCopy|captureBltFlag),
		)
		return r != 0
	})
	if err != nil {
		return nil, err
	}
	return bgraToRGBA(pixels, clientW, clientH), nil
}

// grabWindowBitmap 建立与屏幕兼容的内存 DC + 32 位位图，交给 draw 回调绘制，
// 再通过 GetDIBits 读回 top-down 的 BGRA 像素。所有 GDI 对象都在这里成对释放。
func grabWindowBitmap(width, height int, draw func(memDC uintptr) bool) ([]byte, error) {
	if width <= 0 || height <= 0 {
		return nil, errors.New("位图尺寸无效")
	}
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

	bitmap, _, _ := procCreateCompatibleBitmap.Call(screenDC, uintptr(width), uintptr(height))
	if bitmap == 0 {
		return nil, errors.New("创建位图失败")
	}
	oldObject, _, _ := procSelectObject.Call(memDC, bitmap)
	restored := false
	restoreOld := func() {
		if !restored && oldObject != 0 {
			procSelectObject.Call(memDC, oldObject)
			restored = true
		}
	}
	defer func() {
		restoreOld()
		procDeleteObject.Call(bitmap)
	}()

	if !draw(memDC) {
		return nil, errors.New("窗口绘制调用失败")
	}

	// GetDIBits 要求位图没有被选进任何 DC：先恢复旧对象
	restoreOld()

	pixels := make([]byte, width*height*4)
	info := bitmapInfo{}
	info.Header.Size = uint32(unsafe.Sizeof(info.Header))
	info.Header.Width = int32(width)
	info.Header.Height = -int32(height) // 负数 = top-down 行序，和 Go 图片一致
	info.Header.Planes = 1
	info.Header.BitCount = 32
	info.Header.Compression = 0 // BI_RGB
	r, _, _ := procGetDIBits.Call(
		memDC, bitmap, 0, uintptr(height),
		uintptr(unsafe.Pointer(&pixels[0])),
		uintptr(unsafe.Pointer(&info)),
		uintptr(dibRGBColors),
	)
	if r == 0 {
		return nil, errors.New("读取位图像素失败")
	}
	return pixels, nil
}
