//go:build windows

// 用系统默认浏览器打开 URL（ShellExecuteW 的 "open" 动作，不经过 cmd、不闪黑框）。

package service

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
