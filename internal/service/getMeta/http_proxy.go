// internal/service/getMeta/http_proxy.go
//
// 后端 HTTP 客户端统一入口：带超时 + 自动跟随系统代理。
// 浏览器（Firefox/Chrome）一般走 Windows 系统代理（注册表 Internet Settings），
// 而 Go 的 http.ProxyFromEnvironment 只认环境变量；这里补上 Windows 系统代理，
// 否则用户开了 Clash 等代理时，浏览器能打开授权页/回调，后端请求令牌却会直连超时。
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
