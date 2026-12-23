//go:build !windows

// 非 Windows 平台用系统命令打开 URL（macOS 用 open，其他用 xdg-open）。

package service

import (
	"os/exec"
	"runtime"
)

func openExternalURL(target string) error {
	var cmd *exec.Cmd
	if runtime.GOOS == "darwin" {
		cmd = exec.Command("open", target)
	} else {
		cmd = exec.Command("xdg-open", target)
	}
	return cmd.Start()
}
