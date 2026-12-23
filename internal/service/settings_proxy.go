// internal/service/settings_proxy.go
//
// 设置服务里的代理设置入口：读取 / 保存 / 测试代理。
// 代理规则与客户端实现见 internal/service/getMeta/http_proxy.go。

package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"SilverRoom/internal/applog"
	getmeta "SilverRoom/internal/service/getMeta"
)

// GetProxyConfig 读取当前代理设置（未配置时为默认：跟随系统代理）。
func (s *SettingsService) GetProxyConfig(ctx context.Context) (getmeta.ProxyConfig, error) {
	if s == nil || s.DB == nil {
		return getmeta.CurrentProxyConfig(), nil
	}
	raw, err := s.DB.GetSetting(ctx, getmeta.ProxySettingsKey)
	if err != nil {
		return getmeta.CurrentProxyConfig(), err
	}
	if strings.TrimSpace(raw) == "" {
		return getmeta.DefaultProxyConfig(), nil
	}
	// 用 LoadProxyConfig 统一解析坏数据与校验，避免两套解析口径。
	return getmeta.LoadProxyConfig(ctx, s.DB), nil
}

// SetProxyConfig 保存代理设置并立即生效。
func (s *SettingsService) SetProxyConfig(ctx context.Context, cfg getmeta.ProxyConfig) (getmeta.ProxyConfig, error) {
	if s == nil || s.DB == nil {
		return cfg, errors.New("数据库未就绪")
	}
	saved, err := getmeta.SaveProxyConfig(ctx, s.DB, cfg)
	if err != nil {
		return saved, err
	}
	applog.Info("settings", "代理设置已更新：模式=%s %s", saved.Mode, describeProxyConfig(saved))
	return saved, nil
}

// TestProxyConfig 用给定配置测试代理连通性，不改变当前设置。
func (s *SettingsService) TestProxyConfig(ctx context.Context, cfg getmeta.ProxyConfig) getmeta.ProxyTestResult {
	result := getmeta.TestProxyConfig(ctx, cfg)
	if result.Ok {
		applog.Info("network", "代理测试成功：%s %s", describeProxyConfig(getmeta.NormalizeProxyConfig(cfg)), result.Message)
	} else {
		applog.Warn("network", "代理测试失败：%s %s", describeProxyConfig(getmeta.NormalizeProxyConfig(cfg)), result.Message)
	}
	return result
}

func describeProxyConfig(cfg getmeta.ProxyConfig) string {
	switch cfg.Mode {
	case getmeta.ProxyModeDirect:
		return "直接连接"
	case getmeta.ProxyModeManual:
		return fmt.Sprintf("%s://%s:%s", cfg.Protocol, cfg.Host, cfg.Port)
	default:
		return "系统默认"
	}
}
