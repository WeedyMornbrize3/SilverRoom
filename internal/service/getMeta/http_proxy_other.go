//go:build !windows

package getmeta

import (
	"net/http"
	"net/url"
)

// 非 Windows 平台只跟随环境变量代理。
func systemProxy(req *http.Request) (*url.URL, error) {
	return http.ProxyFromEnvironment(req)
}
