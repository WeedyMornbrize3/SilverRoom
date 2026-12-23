//go:build !windows

// internal/service/game/open_folder_other.go
// 非 Windows 平台占位：本项目主要运行在 Windows，其它平台返回明确错误。

package game

import "errors"

func openGameFolderInExplorer(folder, exe string) error {
	return errors.New("打开游戏文件夹目前仅支持 Windows")
}
