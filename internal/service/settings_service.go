// internal/service/settings_service.go
//
// 应用设置服务：
//   - 通用设置读写：app_settings 表（SQLite），主题配置等整份 JSON 存 value；
//   - 数据源配置：启用 / 是否作为补源 / 补源顺序，存在 app_settings 的 sources.config 键；
//     读取时与后端注册表（getMeta.ListSources）合并，新增数据源自动出现在设置界面。

package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"SilverRoom/internal/applog"
	"SilverRoom/internal/database"
	getmeta "SilverRoom/internal/service/getMeta"
)

// SettingsService 是暴露给前端的设置服务。
type SettingsService struct {
	DB *database.SQLiteService
}

// Get 读取一个设置项的原始值（不存在返回空串）。
func (s *SettingsService) Get(ctx context.Context, key string) (string, error) {
	if s == nil || s.DB == nil {
		return "", errors.New("数据库未就绪")
	}
	return s.DB.GetSetting(ctx, key)
}

// Set 写入一个设置项。
func (s *SettingsService) Set(ctx context.Context, key, value string) error {
	if s == nil || s.DB == nil {
		return errors.New("数据库未就绪")
	}
	if err := s.DB.SetSetting(ctx, key, value); err != nil {
		return err
	}
	if strings.TrimSpace(key) == "ui.theme" {
		applog.Debug("settings", "设置变更: %s", key)
	} else if strings.HasPrefix(strings.TrimSpace(key), "sources.auth.") {
		applog.Info("settings", "设置变更: %s（内容已隐藏）", key)
	} else {
		applog.Info("settings", "设置变更: %s", key)
	}
	return nil
}

// GetAll 读取全部设置项。
func (s *SettingsService) GetAll(ctx context.Context) (map[string]string, error) {
	if s == nil || s.DB == nil {
		return nil, errors.New("数据库未就绪")
	}
	return s.DB.GetAllSettings(ctx)
}

// SourceSetting 是设置界面里一个数据源的可配置项。
//
// 前五项可改（ID 只读，用来对应注册表）；AuthKind / AuthNote / DocsURL
// 由后端 sourceAuthMeta 给出：DLsite / Steam / VNDB 无需登录（none），
// Bangumi 与 Hikarinagi 都是用户级 OAuth 授权码（oauth，回调 silverroom://callback）。
type SourceSetting struct {
	ID         string `json:"id"`
	Label      string `json:"label"`
	Enabled    bool   `json:"enabled"`
	Supplement bool   `json:"supplement"`
	Order      int    `json:"order"`
	AuthKind   string `json:"authKind"`
	AuthNote   string `json:"authNote"`
	DocsURL    string `json:"docsUrl"`
}

// 数据源配置在 app_settings 里的键
const sourceSettingsKey = "sources.config"

// storedSourceSetting 是落库的精简形状（只存用户改过的项）
type storedSourceSetting struct {
	ID         string `json:"id"`
	Enabled    *bool  `json:"enabled,omitempty"`
	Supplement *bool  `json:"supplement,omitempty"`
	Order      *int   `json:"order,omitempty"`
}

// sourceAuthMeta 是各来源的登录 / 认证说明：
//   - DLsite：公开网页解析，无需登录；
//   - Steam：商店公开接口（appdetails / storesearch / GetItems），无需登录；
//   - VNDB：Kana API 公开读取，无需登录；个人列表管理才需要 Authorization: Token
//     （https://api.vndb.org/kana#user-authentication），本应用当前用不到。
func sourceAuthMeta(id string) (kind, note, docs string) {
	switch strings.ToLower(strings.TrimSpace(id)) {
	case database.SourceDLsite:
		return "none", "公开网页解析，无需登录", ""
	case database.SourceSteam:
		return "none", "Steam 商店公开接口，无需登录", ""
	case database.SourceVNDB:
		return "none", "Kana API 公开读取无需登录；API 令牌仅用于个人列表（本应用暂未使用）", "https://api.vndb.org/kana#user-authentication"
	case database.SourceBangumi:
		return "oauth",
			"未登录时仍可匿名读取公开数据（NSFW 条目受限）；点击授权登录会自动打开浏览器，授权完成后自动回到本应用",
			"https://github.com/bangumi/api/blob/master/docs-raw/How-to-Auth.md"
	case database.SourceHikarinagi:
		return "oauth",
			"点击授权登录会打开浏览器完成用户级授权，授权后令牌自动刷新并加密保存",
			"https://www.hikarinagi.org/developers/guide/user-flow"
	default:
		return "none", "", ""
	}
}

// defaultSourceSettings 按注册表顺序给出一份默认配置：全部启用、全部可作补源。
func defaultSourceSettings() []SourceSetting {
	infos := getmeta.ListSources()
	out := make([]SourceSetting, 0, len(infos))
	for i, info := range infos {
		kind, note, docs := sourceAuthMeta(info.ID)
		out = append(out, SourceSetting{
			ID:         info.ID,
			Label:      info.Label,
			Enabled:    true,
			Supplement: true,
			Order:      i,
			AuthKind:   kind,
			AuthNote:   note,
			DocsURL:    docs,
		})
	}
	return out
}

// loadSourceSettings 读库里的覆盖值并与注册表合并（新增来源自动补默认项）。
func loadSourceSettings(ctx context.Context, db *database.SQLiteService) ([]SourceSetting, error) {
	settings := defaultSourceSettings()
	if db == nil {
		return settings, nil
	}
	raw, err := db.GetSetting(ctx, sourceSettingsKey)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(raw) == "" {
		return settings, nil
	}
	var stored []storedSourceSetting
	if err := json.Unmarshal([]byte(raw), &stored); err != nil {
		// 坏数据不阻塞：当作没配置过，回默认
		return settings, nil
	}
	byID := make(map[string]SourceSetting, len(settings))
	for _, item := range settings {
		byID[item.ID] = item
	}
	for _, item := range stored {
		id := strings.ToLower(strings.TrimSpace(item.ID))
		current, ok := byID[id]
		if !ok {
			continue
		}
		if item.Enabled != nil {
			current.Enabled = *item.Enabled
		}
		if item.Supplement != nil {
			current.Supplement = *item.Supplement
		}
		if item.Order != nil {
			current.Order = *item.Order
		}
		byID[id] = current
	}
	out := make([]SourceSetting, 0, len(byID))
	for _, item := range settings {
		out = append(out, byID[item.ID])
	}
	// 稳定排序：先按 Order，再按注册顺序（settings 原顺序即注册顺序）
	orderIndex := make(map[string]int, len(settings))
	for i, item := range settings {
		orderIndex[item.ID] = i
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Order != out[j].Order {
			return out[i].Order < out[j].Order
		}
		return orderIndex[out[i].ID] < orderIndex[out[j].ID]
	})
	return out, nil
}

// GetSourceSettings 返回合并后的数据源配置（Wails 方法）。
func (s *SettingsService) GetSourceSettings(ctx context.Context) ([]SourceSetting, error) {
	if s == nil || s.DB == nil {
		return defaultSourceSettings(), nil
	}
	return loadSourceSettings(ctx, s.DB)
}

// SetSourceSettings 保存数据源配置（Wails 方法）。
func (s *SettingsService) SetSourceSettings(ctx context.Context, settings []SourceSetting) error {
	if s == nil || s.DB == nil {
		return errors.New("数据库未就绪")
	}
	known := map[string]bool{}
	for _, info := range getmeta.ListSources() {
		known[info.ID] = true
	}
	stored := make([]storedSourceSetting, 0, len(settings))
	for _, item := range settings {
		id := strings.ToLower(strings.TrimSpace(item.ID))
		if !known[id] {
			continue
		}
		enabled := item.Enabled
		supplement := item.Supplement
		order := item.Order
		stored = append(stored, storedSourceSetting{
			ID:         id,
			Enabled:    &enabled,
			Supplement: &supplement,
			Order:      &order,
		})
	}
	if len(stored) == 0 {
		return fmt.Errorf("数据源配置为空")
	}
	blob, err := json.Marshal(stored)
	if err != nil {
		return err
	}
	if err := s.DB.SetSetting(ctx, sourceSettingsKey, string(blob)); err != nil {
		return err
	}
	applog.Info("settings", "数据源设置已更新（%d 项）", len(stored))
	return nil
}
