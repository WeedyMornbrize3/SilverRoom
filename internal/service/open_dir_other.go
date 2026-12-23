//go:build !windows

// internal/service/open_dir_other.go
// 非 Windows 平台占位：打开目录目前只支持 Windows。

package service

import "errors"

func openDirectoryInExplorer(folder string) error {
	return errors.New("打开目录目前仅支持 Windows")
}
