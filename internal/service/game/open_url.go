// internal/service/game/open_url.go
//
// #68（2026-12-20 用户口径）：外链不再用应用内置 webview 打开，统一交给系统默认浏览器。
// 只放行 http / https；其它协议（file: / javascript: 等）一律拒绝。
package game

import (
	"fmt"
	"net/url"
	"strings"
)

// validateExternalURL 校验并返回要交给系统浏览器的地址。
func validateExternalURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("链接为空")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("链接格式不正确: %w", err)
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", fmt.Errorf("只允许打开 http / https 链接（收到 %q）", parsed.Scheme)
	}
	if strings.TrimSpace(parsed.Host) == "" {
		return "", fmt.Errorf("链接缺少域名")
	}
	return parsed.String(), nil
}

// OpenExternalURL 用系统默认浏览器打开一个 http(s) 链接（Wails 方法）。
func (s *GameService) OpenExternalURL(rawURL string) error {
	target, err := validateExternalURL(rawURL)
	if err != nil {
		return err
	}
	return openExternalURL(target)
}
