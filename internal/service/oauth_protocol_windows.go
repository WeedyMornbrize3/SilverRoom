//go:build windows

// 把当前可执行文件登记为 silverroom:// 自定义协议的处理程序（HKCU，无需管理员权限）。
// 浏览器跳到 silverroom://callback?code=... 时会启动 SilverRoom.exe 并把回调 URL 作为参数传入。

package service

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// registerOAuthProtocol 写入 HKCU\Software\Classes\<scheme>：
//
//	(默认)             = "URL:SilverRoom OAuth Callback"
//	URL Protocol       = ""
//	shell\open\command = "\"<当前 exe>\" \"%1\""
//
// 每次发起授权前都会调用（wails3 dev 下 exe 路径可能变化，所以写入最新路径）。
func registerOAuthProtocol(scheme string) error {
	scheme = strings.ToLower(strings.TrimSpace(scheme))
	if scheme == "" {
		return fmt.Errorf("OAuth 协议名为空")
	}
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("获取当前程序路径失败: %w", err)
	}
	if resolved, evalErr := filepath.EvalSymlinks(exe); evalErr == nil {
		exe = resolved
	}
	keyPath := `Software\Classes\` + scheme
	key, _, err := registry.CreateKey(registry.CURRENT_USER, keyPath, registry.SET_VALUE|registry.CREATE_SUB_KEY)
	if err != nil {
		return fmt.Errorf("登记 %s:// 协议失败（HKCU）: %w", scheme, err)
	}
	defer key.Close()
	if err := key.SetStringValue("", "URL:SilverRoom OAuth Callback"); err != nil {
		return fmt.Errorf("写入 %s:// 协议说明失败: %w", scheme, err)
	}
	if err := key.SetStringValue("URL Protocol", ""); err != nil {
		return fmt.Errorf("写入 %s:// 协议标记失败: %w", scheme, err)
	}
	cmdKey, _, err := registry.CreateKey(registry.CURRENT_USER, keyPath+`\shell\open\command`, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("登记 %s:// 启动命令失败: %w", scheme, err)
	}
	defer cmdKey.Close()
	command := fmt.Sprintf(`"%s" "%%1"`, exe)
	if err := cmdKey.SetStringValue("", command); err != nil {
		return fmt.Errorf("写入 %s:// 启动命令失败: %w", scheme, err)
	}
	return nil
}
