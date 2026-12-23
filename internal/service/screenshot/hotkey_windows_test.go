//go:build windows

// internal/service/screenshot/hotkey_windows_test.go
//
// F11 全局热键测试：注册、消息循环触发与注销；F11 被占用时跳过。

package screenshot

import (
	"testing"
	"time"
)

// TestF11Hotkey_RegisterTriggerUnregister 验证 F11 全局热键的注册 / 消息循环 / 注销：
// 用 PostThreadMessage 往热键线程投递一条 WM_HOTKEY 模拟按下 F11，确认回调被触发。
// 如果当前机器上 F11 已被其他程序占用（注册失败），跳过而不是让测试挂掉。
func TestF11Hotkey_RegisterTriggerUnregister(t *testing.T) {
	var h f11Hotkey
	called := make(chan struct{}, 4)
	if err := h.register(func() { called <- struct{}{} }); err != nil {
		t.Skipf("当前环境无法注册 F11 全局热键（可能已被占用）: %v", err)
	}
	defer h.unregister()

	// 重复注册应幂等（不报错、不新起消息循环）
	if err := h.register(func() {}); err != nil {
		t.Fatalf("重复注册应幂等: %v", err)
	}

	h.mu.Lock()
	tid := h.threadID
	h.mu.Unlock()
	if tid == 0 {
		t.Fatal("注册成功后应记录热键线程 ID")
	}
	if r, _, _ := procPostThreadMessageW.Call(uintptr(tid), wmHotkey, uintptr(hotkeyIDF11), 0); r == 0 {
		t.Fatal("PostThreadMessage(WM_HOTKEY) 失败")
	}
	select {
	case <-called:
	case <-time.After(3 * time.Second):
		t.Fatal("模拟 WM_HOTKEY 后热键回调未触发")
	}

	h.unregister()
	h.unregister() // 幂等
}
