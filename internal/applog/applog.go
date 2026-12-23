// internal/applog/applog.go
//
// 应用日志：按天写入工作目录 logs/YYYY-MM-DD.log，支持开关、级别、按天保留或退出时删除。
// 不依赖其它内部包；标准库 log 的输出通过 StandardWriter 接入。

package applog

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// 日志级别
const (
	LevelError = "error"
	LevelWarn  = "warn"
	LevelInfo  = "info"
	LevelDebug = "debug"
)

// 日志保留策略
const (
	Retention30   = "30"
	Retention7    = "7"
	Retention3    = "3"
	RetentionExit = "exit"
)

// logsDir 是日志目录（相对工作目录）。
const logsDir = "logs"

// Config 是日志设置。
type Config struct {
	Enabled   bool   `json:"enabled"`
	Level     string `json:"level"`
	Retention string `json:"retention"`
}

// DefaultConfig 返回默认日志设置：开启、info、保留 30 天。
func DefaultConfig() Config {
	return Config{Enabled: true, Level: LevelInfo, Retention: Retention30}
}

// NormalizeConfig 把缺省 / 非法字段收敛成合法值。
func NormalizeConfig(cfg Config) Config {
	out := cfg
	switch strings.ToLower(strings.TrimSpace(out.Level)) {
	case LevelError:
		out.Level = LevelError
	case LevelWarn:
		out.Level = LevelWarn
	case LevelDebug:
		out.Level = LevelDebug
	default:
		out.Level = LevelInfo
	}
	switch strings.TrimSpace(out.Retention) {
	case Retention7:
		out.Retention = Retention7
	case Retention3:
		out.Retention = Retention3
	case RetentionExit:
		out.Retention = RetentionExit
	default:
		out.Retention = Retention30
	}
	return out
}

func levelRank(level string) int {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case LevelError:
		return 1
	case LevelWarn:
		return 2
	case LevelInfo:
		return 3
	case LevelDebug:
		return 4
	default:
		return 3
	}
}

var (
	mu             sync.Mutex
	cfg            = DefaultConfig()
	lastCleanupDay string
)

// Configure 应用日志设置：级别、开关、保留策略立即生效（切换保留策略时清理过期日志）。
func Configure(c Config) {
	mu.Lock()
	defer mu.Unlock()
	cfg = NormalizeConfig(c)
	if !cfg.Enabled {
		lastCleanupDay = ""
		return
	}
	lastCleanupDay = ""
	cleanupLocked(time.Now())
}

// CurrentConfig 返回当前生效的日志设置。
func CurrentConfig() Config {
	mu.Lock()
	defer mu.Unlock()
	return cfg
}

// Log 写一条日志；level 非法时按 info 处理。
func Log(level, category, format string, args ...any) {
	lv := strings.ToLower(strings.TrimSpace(level))
	if levelRank(lv) == 3 && lv != LevelInfo {
		lv = LevelInfo
	}
	mu.Lock()
	defer mu.Unlock()
	if !cfg.Enabled || levelRank(lv) > levelRank(cfg.Level) {
		return
	}
	now := time.Now()
	line := fmt.Sprintf("%s [%s] [%s] %s\n",
		now.Format("2006-01-02 15:04:05.000"),
		strings.ToUpper(lv),
		category,
		fmt.Sprintf(format, args...),
	)
	if writeLineLocked(now, line) {
		return
	}
	_, _ = os.Stderr.WriteString(line)
}

// Info 写 info 级别日志。
func Info(category, format string, args ...any) { Log(LevelInfo, category, format, args...) }

// Warn 写 warn 级别日志。
func Warn(category, format string, args ...any) { Log(LevelWarn, category, format, args...) }

// Error 写 error 级别日志。
func Error(category, format string, args ...any) { Log(LevelError, category, format, args...) }

// Debug 写 debug 级别日志。
func Debug(category, format string, args ...any) { Log(LevelDebug, category, format, args...) }

// writeLineLocked 把一行日志追加到当天文件（调用方持锁）；每次写完即关闭，避免长期占用文件句柄。
func writeLineLocked(now time.Time, line string) bool {
	day := now.Format("2006-01-02")
	if err := os.MkdirAll(logsDir, 0o755); err != nil {
		return false
	}
	path := filepath.Join(logsDir, day+".log")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return false
	}
	_, writeErr := f.WriteString(line)
	_ = f.Close()
	if lastCleanupDay != day {
		lastCleanupDay = day
		cleanupLocked(now)
	}
	return writeErr == nil
}

// cleanupLocked 按保留策略清理旧日志文件；退出删除策略在退出时统一处理。
func cleanupLocked(now time.Time) {
	if cfg.Retention == RetentionExit {
		return
	}
	days, err := strconv.Atoi(cfg.Retention)
	if err != nil || days <= 0 {
		return
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	cutoff := today.AddDate(0, 0, -(days - 1))
	entries, err := os.ReadDir(logsDir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".log") {
			continue
		}
		day, err := time.ParseInLocation("2006-01-02", strings.TrimSuffix(name, ".log"), now.Location())
		if err != nil {
			continue
		}
		if day.Before(cutoff) {
			if day.Format("2006-01-02") == now.Format("2006-01-02") {
				continue
			}
			_ = os.Remove(filepath.Join(logsDir, name))
		}
	}
}

// StandardWriter 把标准库 log 的输出转发到日志系统的 info 级别。
func StandardWriter() io.Writer {
	return stdWriter{}
}

type stdWriter struct{}

func (stdWriter) Write(p []byte) (int, error) {
	text := strings.TrimRight(string(p), "\r\n")
	if text != "" {
		Info("app", "%s", text)
	}
	return len(p), nil
}

// Dir 返回日志目录的绝对路径（不存在时创建）。
func Dir() (string, error) {
	if err := os.MkdirAll(logsDir, 0o755); err != nil {
		return "", fmt.Errorf("创建日志目录失败: %w", err)
	}
	abs, err := filepath.Abs(logsDir)
	if err != nil {
		return "", fmt.Errorf("解析日志目录失败: %w", err)
	}
	return abs, nil
}

// Clear 删除日志目录下的所有 .log 文件并关闭当前文件；返回删除的文件数。
func Clear() (int, error) {
	mu.Lock()
	defer mu.Unlock()
	entries, err := os.ReadDir(logsDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return 0, nil
		}
		return 0, fmt.Errorf("读取日志目录失败: %w", err)
	}
	removed := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".log") {
			continue
		}
		if err := os.Remove(filepath.Join(logsDir, entry.Name())); err == nil {
			removed++
		}
	}
	return removed, nil
}

// RemoveAllOnExit 用于「退出软件时删除」：关闭文件并删除全部日志。
func RemoveAllOnExit() {
	mu.Lock()
	defer mu.Unlock()
	entries, err := os.ReadDir(logsDir)
	if err != nil {
		return
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".log") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	for _, name := range names {
		_ = os.Remove(filepath.Join(logsDir, name))
	}
}

// Close 关闭当前日志文件。
func Close() {
	mu.Lock()
	defer mu.Unlock()
	// 日志按次写入并关闭文件，这里只清理按天清理的缓存状态。
	lastCleanupDay = ""
}
