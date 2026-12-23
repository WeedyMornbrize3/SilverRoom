//go:build windows

// internal/service/getMeta/secret_dpapi_windows.go
//
// DPAPI 加解密：用 Windows 当前用户的密钥保护授权凭据（clientSecret / accessToken / refreshToken / idToken）。
// 注意：同一台电脑的同一 Windows 用户才能解密；换用户或换机器会解密失败。

package getmeta

import (
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

// dpapiProtectBytes 调 CryptProtectData 加密任意字节串。
func dpapiProtectBytes(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, nil
	}
	in := windows.DataBlob{Size: uint32(len(data)), Data: &data[0]}
	var out windows.DataBlob
	if err := windows.CryptProtectData(&in, nil, nil, 0, nil, 0, &out); err != nil {
		return nil, fmt.Errorf("DPAPI 加密失败: %w", err)
	}
	runtime.KeepAlive(data)
	defer func() {
		if out.Data != nil {
			_, _ = windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
		}
	}()
	result := make([]byte, out.Size)
	copy(result, unsafe.Slice(out.Data, out.Size))
	return result, nil
}

// dpapiUnprotectBytes 调 CryptUnprotectData 解密任意字节串。
func dpapiUnprotectBytes(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, nil
	}
	in := windows.DataBlob{Size: uint32(len(data)), Data: &data[0]}
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(&in, nil, nil, 0, nil, 0, &out); err != nil {
		return nil, fmt.Errorf("DPAPI 解密失败: %w", err)
	}
	runtime.KeepAlive(data)
	defer func() {
		if out.Data != nil {
			_, _ = windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
		}
	}()
	result := make([]byte, out.Size)
	copy(result, unsafe.Slice(out.Data, out.Size))
	return result, nil
}
