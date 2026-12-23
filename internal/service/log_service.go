// internal/service/log_service.go
//
// 日志服务：读写日志设置（app_settings 的 logging.config）、接收前端日志、提供打开目录与清空操作。
// 日志文件与按天轮转见 internal/applog/applog.go。

package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"SilverRoom/internal/applog"
	"SilverRoom/internal/database"
)

// loggingConfigKey 是日志设置在 app_settings 中的键。
const loggingConfigKey = "logging.config"

// maxFrontendLogLength 是单条前端日志的最大字符数，超出截断，避免把文件写爆。
const maxFrontendLogLength = 4000

// LogService 是暴露给前端的日志服务。
type LogService struct {
	DB *database.SQLiteService
}

func toAppLogConfig(cfg LogConfig) applog.Config {
	normalized := applog.NormalizeConfig(applog.Config{
		Enabled:   cfg.Enabled,
		Level:     cfg.Level,
		Retention: cfg.Retention,
	})
	return normalized
}

func fromAppLogConfig(cfg applog.Config) LogConfig {
	return LogConfig{Enabled: cfg.Enabled, Level: cfg.Level, Retention: cfg.Retention}
}

// GetConfig 读取日志设置；没有存过时返回默认设置（开启 / info / 保留 30 天）。
func (s *LogService) GetConfig(ctx context.Context) (LogConfig, error) {
	if s == nil || s.DB == nil {
		return fromAppLogConfig(applog.DefaultConfig()), nil
	}
	raw, err := s.DB.GetSetting(ctx, loggingConfigKey)
	if err != nil {
		return fromAppLogConfig(applog.DefaultConfig()), err
	}
	if strings.TrimSpace(raw) == "" {
		return fromAppLogConfig(applog.DefaultConfig()), nil
	}
	var cfg LogConfig
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		// 坏数据不阻塞：按默认设置处理
		return fromAppLogConfig(applog.DefaultConfig()), nil
	}
	return fromAppLogConfig(toAppLogConfig(cfg)), nil
}

// SetConfig 保存日志设置并立即生效。
func (s *LogService) SetConfig(ctx context.Context, cfg LogConfig) error {
	if s == nil || s.DB == nil {
		return errors.New("数据库未就绪")
	}
	normalized := toAppLogConfig(cfg)
	blob, err := json.Marshal(normalized)
	if err != nil {
		return err
	}
	if err := s.DB.SetSetting(ctx, loggingConfigKey, string(blob)); err != nil {
		return err
	}
	applog.Configure(normalized)
	applog.Info("settings", "日志设置已更新：启用=%v 级别=%s 保留=%s", normalized.Enabled, normalized.Level, normalized.Retention)
	return nil
}

// Write 接收前端写入的日志（category 固定为 frontend）。
func (s *LogService) Write(ctx context.Context, level, message string) error {
	text := strings.TrimSpace(message)
	if text == "" {
		return nil
	}
	if len([]rune(text)) > maxFrontendLogLength {
		text = string([]rune(text)[:maxFrontendLogLength]) + "…"
	}
	applog.Log(strings.ToLower(strings.TrimSpace(level)), "frontend", "%s", text)
	return nil
}

// Dir 返回日志目录的绝对路径（不存在时创建）。
func (s *LogService) Dir(ctx context.Context) (string, error) {
	return applog.Dir()
}

// OpenDir 在资源管理器里打开日志目录。
func (s *LogService) OpenDir(ctx context.Context) error {
	dir, err := applog.Dir()
	if err != nil {
		return err
	}
	if err := openDirectoryInExplorer(dir); err != nil {
		return fmt.Errorf("打开日志目录失败: %w", err)
	}
	return nil
}

// Clear 清空日志目录下的日志文件，返回删除的文件数。
func (s *LogService) Clear(ctx context.Context) (int, error) {
	removed, err := applog.Clear()
	if err != nil {
		return 0, err
	}
	applog.Info("settings", "已清空日志（%d 个文件）", removed)
	return removed, nil
}
