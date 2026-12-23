//go:build !windows

// internal/service/getMeta/http_proxy_other.go
// 非 Windows 平台：代理只跟随环境变量。

package getmeta

import (
	"net/http"
	"net/url"
)

// 非 Windows 平台只跟随环境变量代理。
func systemProxy(req *http.Request) (*url.URL, error) {
	return http.ProxyFromEnvironment(req)
}
