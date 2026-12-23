//go:build !windows

// internal/service/getMeta/secret_dpapi_other.go
// 非 Windows 平台占位：SilverRoom 只发布 Windows 版，DPAPI 加密仅在 Windows 可用。

package getmeta

import "errors"

func dpapiProtectBytes([]byte) ([]byte, error) {
	return nil, errors.New("当前平台不支持 Windows DPAPI 加密")
}

func dpapiUnprotectBytes([]byte) ([]byte, error) {
	return nil, errors.New("当前平台不支持 Windows DPAPI 解密")
}
