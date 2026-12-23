//go:build !windows

// internal/service/screenshot/hotkey_other.go
//
// 非 Windows 兜底：不注册全局热键（空实现），保证跨平台 build 检查通过。

package screenshot

// f11Hotkey 非 Windows 下的空实现：register 永远是空操作，unregister 也是。
type f11Hotkey struct{}

func (h *f11Hotkey) register(callback func()) error { return nil }

func (h *f11Hotkey) unregister() {}
