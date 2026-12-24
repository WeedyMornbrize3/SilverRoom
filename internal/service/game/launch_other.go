//go:build !windows

// internal/service/game/launch_other.go
//
// 非 Windows 的编译占位；本项目只构建 Windows，实际启动逻辑见 launch_windows.go。

package game

import (
	"errors"
	"os/exec"
	"path/filepath"
)

func startDetachedExe(path, _ string) (uint32, error) {
	cmd := exec.Command(path)
	cmd.Dir = filepath.Dir(path)
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	pid := uint32(cmd.Process.Pid)
	_ = cmd.Process.Release()
	return pid, nil
}

func launchProgram(target, _ string, _ bool) (uint32, error) {
	return startDetachedExe(target, "")
}

func runPreLaunchScript(string) error { return errors.New("当前平台不支持启动脚本") }

func startPostExitScript(string) {}

func startURL(url string) error {
	return errors.New("当前平台不支持通过系统协议启动: " + url)
}
