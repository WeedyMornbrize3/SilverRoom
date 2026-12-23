//go:build windows

// internal/service/open_dir_windows.go
// 在资源管理器里打开目录（ShellExecuteW，不经过 cmd，不闪黑框）。

package service

import (
	"fmt"
	"strings"

	"golang.org/x/sys/windows"
)

func openDirectoryInExplorer(folder string) error {
	folder = strings.TrimSpace(folder)
	if folder == "" {
		return fmt.Errorf("文件夹路径为空")
	}
	verb, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	folderPtr, err := windows.UTF16PtrFromString(folder)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, folderPtr, nil, nil, windows.SW_SHOWNORMAL)
}
