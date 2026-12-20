//go:build !windows

// internal/service/game/open_url_other.go
// 非 Windows 平台占位：本项目主要运行在 Windows，其它平台先返回明确错误。
package game

import "errors"

func openExternalURL(target string) error {
	return errors.New("打开外部链接目前仅支持 Windows")
}
