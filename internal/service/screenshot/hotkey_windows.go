//go:build windows

// internal/service/screenshot/hotkey_windows.go
//
// F11 全局热键的注册 / 注销。
//
// 口径（用户拍板）：仅当本应用通过 GameService.Launch 启动的游戏正在运行时才注册 F11，
// 游戏退出 / 会话结算 / 应用关闭后立刻注销，避免长期抢占其他应用的 F11。
//
// 实现方式：RegisterHotKey 的 hwnd 传 0，WM_HOTKEY 会投递到注册线程的消息队列。
// 所以起一个 runtime.LockOSThread 的专用 goroutine：先强制创建线程消息队列，
// 再注册热键并跑 GetMessage 循环；收到 WM_HOTKEY 时异步触发回调（不阻塞消息循环）。
// 注销时 PostThreadMessage(WM_QUIT) 让循环退出，循环退出时 UnregisterHotKey。
package screenshot

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	hotkeyIDF11 = 0x5352 // 自定义热键 ID（"SR"）
	vkF11       = 0x7A
	wmHotkey    = 0x0312
	wmQuit      = 0x0012
	pmNoRemove  = 0x0000
)

var (
	hotkeyUser32           = windows.NewLazySystemDLL("user32.dll")
	procRegisterHotKey     = hotkeyUser32.NewProc("RegisterHotKey")
	procUnregisterHotKey   = hotkeyUser32.NewProc("UnregisterHotKey")
	procGetMessageW        = hotkeyUser32.NewProc("GetMessageW")
	procPeekMessageW       = hotkeyUser32.NewProc("PeekMessageW")
	procPostThreadMessageW = hotkeyUser32.NewProc("PostThreadMessageW")
)

// winMSG 对应 Win32 MSG 结构（amd64 布局：HWnd 8 + Message 4 + padding 4 + WParam 8 + LParam 8 + Time 4 + Pt 8）。
type winMSG struct {
	HWnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      struct {
		X int32
		Y int32
	}
}

// f11Hotkey 管理一个 F11 全局热键的注册状态（零值可用）。
// 调用方（ScreenshotService）用 hotkeyOpMu 串行化 register / unregister，
// 这里仍各自加锁保证字段读写安全。
type f11Hotkey struct {
	mu       sync.Mutex
	running  bool
	threadID uint32
	done     chan struct{}
}

// register 注册 F11 并开始消息循环；已经注册时直接返回 nil（幂等）。
func (h *f11Hotkey) register(callback func()) error {
	h.mu.Lock()
	if h.running {
		h.mu.Unlock()
		return nil
	}
	h.running = true
	ready := make(chan error, 1)
	done := make(chan struct{})
	h.done = done
	h.mu.Unlock()

	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(done)

		// 先调一次 PeekMessage(PM_NOREMOVE) 确保线程消息队列已创建：
		// 否则后面 PostThreadMessage(WM_QUIT) 可能因为线程还没有消息队列而失败。
		var msg winMSG
		procPeekMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, pmNoRemove)

		if err := registerF11HotKey(); err != nil {
			h.mu.Lock()
			h.running = false
			h.threadID = 0
			h.done = nil
			h.mu.Unlock()
			ready <- fmt.Errorf("注册 F11 全局热键失败（可能已被其他程序占用）: %w", err)
			return
		}
		tid := windows.GetCurrentThreadId()
		h.mu.Lock()
		h.threadID = tid
		h.mu.Unlock()
		ready <- nil

		defer func() {
			_, _, _ = procUnregisterHotKey.Call(0, hotkeyIDF11)
		}()

		for {
			ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
			if int32(ret) <= 0 { // 0 = WM_QUIT，-1 = 出错
				return
			}
			if msg.Message == wmHotkey && msg.WParam == hotkeyIDF11 && callback != nil {
				go callback()
			}
		}
	}()

	if err := <-ready; err != nil {
		return err
	}
	return nil
}

// unregister 注销 F11 并结束消息循环（未注册时是空操作，幂等）。
func (h *f11Hotkey) unregister() {
	h.mu.Lock()
	if !h.running {
		h.mu.Unlock()
		return
	}
	tid := h.threadID
	done := h.done
	h.mu.Unlock()

	if tid != 0 {
		_, _, _ = procPostThreadMessageW.Call(uintptr(tid), wmQuit, 0, 0)
	}
	if done != nil {
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	}
	h.mu.Lock()
	h.running = false
	h.threadID = 0
	h.done = nil
	h.mu.Unlock()
}

// registerF11HotKey 调用 RegisterHotKey(NULL, id, 0, VK_F11)（必须在目标消息线程上调用）。
func registerF11HotKey() error {
	r, _, err := procRegisterHotKey.Call(0, hotkeyIDF11, 0, vkF11)
	if r == 0 {
		if err == nil || errors.Is(err, syscall.Errno(0)) {
			return errors.New("RegisterHotKey 调用失败")
		}
		return err
	}
	return nil
}
