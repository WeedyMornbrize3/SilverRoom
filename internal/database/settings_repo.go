// internal/database/settings_repo.go
//
// 应用设置的持久化：app_settings(key TEXT PRIMARY KEY, value TEXT, updated_at) 通用键值表。
// 主题配置（命名主题等）与数据源配置（启用 / 补源 / 顺序）都落在这里，整份配置由调用方序列化成 JSON 字符串存进 value。
// 关联：internal/service/settings_service.go。

package database

import (
	"context"
	"fmt"
	"strings"
)

// ensureSettingsTable 惰性创建 app_settings 表（幂等）。
func (s *SQLiteService) ensureSettingsTable(ctx context.Context) error {
	if s == nil || s.DB == nil {
		return fmt.Errorf("数据库未就绪")
	}
	return s.Execute(ctx, `CREATE TABLE IF NOT EXISTS app_settings (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL DEFAULT '',
		updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
	)`)
}

// GetSetting 读取一个设置项；不存在返回空串（nil 错误）。
func (s *SQLiteService) GetSetting(ctx context.Context, key string) (string, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return "", fmt.Errorf("设置键为空")
	}
	if err := s.ensureSettingsTable(ctx); err != nil {
		return "", err
	}
	rows, err := s.Query(ctx, `SELECT value FROM app_settings WHERE key = ?`, key)
	if err != nil {
		return "", fmt.Errorf("读取设置失败: %w", err)
	}
	if len(rows) == 0 {
		return "", nil
	}
	return textOf(rows[0]["value"]), nil
}

// SetSetting 写入 / 更新一个设置项。
func (s *SQLiteService) SetSetting(ctx context.Context, key, value string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return fmt.Errorf("设置键为空")
	}
	if err := s.ensureSettingsTable(ctx); err != nil {
		return err
	}
	if err := s.Execute(ctx,
		`INSERT INTO app_settings (key, value) VALUES (?, ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = CURRENT_TIMESTAMP`,
		key, value); err != nil {
		return fmt.Errorf("保存设置失败: %w", err)
	}
	return nil
}

// GetAllSettings 一次读出全部设置（key → value）。
func (s *SQLiteService) GetAllSettings(ctx context.Context) (map[string]string, error) {
	if err := s.ensureSettingsTable(ctx); err != nil {
		return nil, err
	}
	rows, err := s.Query(ctx, `SELECT key, value FROM app_settings`)
	if err != nil {
		return nil, fmt.Errorf("读取全部设置失败: %w", err)
	}
	out := make(map[string]string, len(rows))
	for _, row := range rows {
		out[textOf(row["key"])] = textOf(row["value"])
	}
	return out, nil
}
