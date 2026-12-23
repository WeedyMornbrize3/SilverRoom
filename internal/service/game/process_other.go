//go:build !windows

// internal/service/game/process_other.go
//
// 非 Windows 兜底：不检测进程，状态永远显示未运行。
// 本项目只构建 Windows，这里只保证其他 GOOS 的 build 检查不炸

package game

import "time"

func findRunningProcess(path string) (uint32, bool) { return 0, false }

func processAlive(pid uint32, path string) bool { return false }

func processStartTime(pid uint32) (time.Time, bool) { return time.Time{}, false }
