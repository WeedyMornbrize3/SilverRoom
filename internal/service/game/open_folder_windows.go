//go:build windows

// internal/service/game/open_folder_windows.go
//
// 在资源管理器里打开游戏文件夹：有 exe 就 `/select,` 选中它，没有就打开目录。
// 走 ShellExecuteW，不经过 cmd，不会闪黑框。

package game

import (
	"fmt"
	"strings"

	"golang.org/x/sys/windows"
)

func openGameFolderInExplorer(folder, exe string) error {
	folder = strings.TrimSpace(folder)
	if folder == "" {
		return fmt.Errorf("文件夹路径为空")
	}
	verb, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	if strings.TrimSpace(exe) != "" {
		params := fmt.Sprintf(`/select,"%s"`, strings.TrimSpace(exe))
		paramsPtr, perr := windows.UTF16PtrFromString(params)
		if perr != nil {
			return perr
		}
		targetPtr, terr := windows.UTF16PtrFromString("explorer.exe")
		if terr != nil {
			return terr
		}
		if serr := windows.ShellExecute(0, verb, targetPtr, paramsPtr, nil, windows.SW_SHOWNORMAL); serr != nil {
			return serr
		}
		return nil
	}
	folderPtr, ferr := windows.UTF16PtrFromString(folder)
	if ferr != nil {
		return ferr
	}
	return windows.ShellExecute(0, verb, folderPtr, nil, nil, windows.SW_SHOWNORMAL)
}
