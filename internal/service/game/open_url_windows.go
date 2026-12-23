//go:build windows

// internal/service/game/open_url_windows.go
// 走 ShellExecuteW 的 "open" 动作，交给系统默认浏览器（不经过 cmd，不会闪黑框）。

package game

import "golang.org/x/sys/windows"

func openExternalURL(target string) error {
	verb, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	targetPtr, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, targetPtr, nil, nil, windows.SW_SHOWNORMAL)
}
