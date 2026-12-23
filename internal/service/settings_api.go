// internal/service/settings_api.go
//
// SettingsService 的对外接口声明（Wails 绑定与前端调用的契约）；实现在同包其他文件。

package service

import (
	"context"

	getmeta "SilverRoom/internal/service/getMeta"
)

// SettingsApi 是 SettingsService 对外暴露的方法集合。
type SettingsApi interface {
	AuthorizeSource(ctx context.Context, source string) (SourceAuthState, error)
	CancelAuthorizeSource(source string) error
	Get(ctx context.Context, key string) (string, error)
	GetAll(ctx context.Context) (map[string]string, error)
	GetProxyConfig(ctx context.Context) (getmeta.ProxyConfig, error)
	GetSourceAuth(ctx context.Context, source string) (SourceAuthState, error)
	GetSourceSettings(ctx context.Context) ([]SourceSetting, error)
	LogoutSource(ctx context.Context, source string) error
	SaveSourceAuth(ctx context.Context, req SourceAuthRequest) (SourceAuthState, error)
	Set(ctx context.Context, key, value string) error
	SetProxyConfig(ctx context.Context, cfg getmeta.ProxyConfig) (getmeta.ProxyConfig, error)
	SetSourceSettings(ctx context.Context, settings []SourceSetting) error
	TestProxyConfig(ctx context.Context, cfg getmeta.ProxyConfig) getmeta.ProxyTestResult
}

var _ SettingsApi = (*SettingsService)(nil)
