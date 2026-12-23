//go:build !windows

// internal/service/save/open_folder_other.go
//
// 非 Windows 兜底：本项目只构建 Windows，这里只保证其他 GOOS 的 build 检查不炸。

package save

import "fmt"

func openFolderInExplorer(folder string) error {
	return fmt.Errorf("当前系统不支持在资源管理器中打开文件夹: %s", folder)
}
