//go:build !windows

// 非 Windows 平台占位：SilverRoom 只发布 Windows 版，自定义协议注册仅在 Windows 可用。

package service

import "errors"

func registerOAuthProtocol(string) error {
	return errors.New("当前平台不支持自定义协议回调（仅 Windows 可用）")
}
