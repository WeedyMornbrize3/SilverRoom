//go:build !windows

// internal/service/screenshot/open_folder_other.go
//
// 非 Windows 兜底：不支持用资源管理器打开文件夹（本项目只构建 Windows）。

package screenshot

import "errors"

func openFolderInExplorer(folder string) error {
	return errors.New("当前平台不支持在资源管理器中打开截图文件夹")
}
