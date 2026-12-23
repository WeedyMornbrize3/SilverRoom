//go:build windows

// internal/service/screenshot/open_folder_windows.go
//
// 在资源管理器里打开作品截图文件夹（走 ShellExecuteW，不经过 cmd、不闪黑框；
// 写法与 internal/service/game/open_folder_windows.go / save/open_folder_windows.go 一致）。

package screenshot

import (
	"fmt"
	"strings"

	"golang.org/x/sys/windows"
)

func openFolderInExplorer(folder string) error {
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
