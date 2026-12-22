//go:build !windows

// internal/service/screenshot/capture_other.go
//
// 非 Windows 兜底实现：本项目只构建 Windows（Taskfile GOOS 固定），
// 这里只是为了让 `GOOS=darwin go build ./...` 之类的检查不炸，
// 与 internal/service/game/launch_other.go 同一套思路。
package screenshot

import (
	"errors"
	"image"
)

func foregroundProcessID() uint32 { return 0 }

func findProcessByExePath(path string) (uint32, bool) { return 0, false }

func findGameWindow(target trackedGame) (uintptr, error) {
	return 0, errors.New("当前平台不支持游戏窗口截图")
}

func captureWindowClient(hwnd uintptr) (*image.RGBA, error) {
	return nil, errors.New("当前平台不支持游戏窗口截图")
}
