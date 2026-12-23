// internal/service/getMeta/http_proxy.go
//
// 后端 HTTP 客户端统一入口：带超时，并自动跟随系统代理（Windows 注册表 / 其他平台环境变量）。

package getmeta

import (
	"net/http"
	"time"
)

// newMetaHTTPClient 返回带超时的默认后端 HTTP 客户端（代理规则见 systemProxy）。
func newMetaHTTPClient(timeout time.Duration) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = systemProxy
	return &http.Client{Timeout: timeout, Transport: transport}
}
