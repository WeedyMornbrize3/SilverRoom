// internal/service/plugin/http.go
//
// 插件 host.invoke('http.request') 的后端实现：校验 network 权限、域名白名单与撤销状态，
// 走宿主代理客户端（与元数据抓取共用系统代理设置）发出请求，超时上限 30 秒。

package plugin

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	getmeta "SilverRoom/internal/service/getMeta"
)

const (
	// defaultPluginHTTPTimeout 是 http.request 未传 timeoutMs 时的默认超时。
	defaultPluginHTTPTimeout = 15 * time.Second
	// maxPluginHTTPTimeout 是 http.request 允许的最大超时（契约上限 30 秒）。
	maxPluginHTTPTimeout = 30 * time.Second
	// maxPluginHTTPResponseBytes 是响应体上限（避免插件一次读入异常大的内容）。
	maxPluginHTTPResponseBytes = 10 << 20
	// maxPluginHTTPRedirects 是允许的最大重定向次数。
	maxPluginHTTPRedirects = 5
)

// HTTPRequest 是 host.invoke('http.request') 的 payload。
type HTTPRequest struct {
	URL       string            `json:"url"`
	Method    string            `json:"method,omitempty"`
	Headers   map[string]string `json:"headers,omitempty"`
	Body      string            `json:"body,omitempty"`
	TimeoutMs int               `json:"timeoutMs,omitempty"`
}

// HTTPResponse 是 host.invoke('http.request') 的返回。
type HTTPResponse struct {
	Status  int               `json:"status"`
	Headers map[string]string `json:"headers"`
	Body    string            `json:"body"`
}

// allowedHTTPMethods 是插件请求允许的方法。
var allowedHTTPMethods = map[string]bool{
	http.MethodGet:     true,
	http.MethodPost:    true,
	http.MethodPut:     true,
	http.MethodPatch:   true,
	http.MethodDelete:  true,
	http.MethodHead:    true,
	http.MethodOptions: true,
}

// HTTPRequest 执行一次插件发起的 HTTP 请求（经宿主代理，受权限与域名白名单约束）。
func (s *PluginService) HTTPRequest(pluginID string, request HTTPRequest) (HTTPResponse, error) {
	manifest, _, err := s.readValidManifest(pluginID)
	if err != nil {
		return HTTPResponse{}, err
	}
	if !hasPermission(manifest, PermissionNetwork) {
		return HTTPResponse{}, errors.New("插件未声明 network 权限")
	}
	if s.permissionRevoked(pluginID, PermissionNetwork) {
		return HTTPResponse{}, errors.New("network 权限已被撤销")
	}

	rawURL := strings.TrimSpace(request.URL)
	if rawURL == "" {
		return HTTPResponse{}, errors.New("http.request 缺少 url")
	}
	target, err := url.Parse(rawURL)
	if err != nil {
		return HTTPResponse{}, fmt.Errorf("url 无法解析: %w", err)
	}
	scheme := strings.ToLower(target.Scheme)
	if scheme != "http" && scheme != "https" {
		return HTTPResponse{}, fmt.Errorf("只允许 http/https 请求（收到 %q）", target.Scheme)
	}
	host := strings.ToLower(target.Hostname())
	if host == "" {
		return HTTPResponse{}, errors.New("url 缺少主机名")
	}
	if !hostAllowed(host, manifest.Network.Hosts) {
		return HTTPResponse{}, fmt.Errorf("域名 %q 不在 network.hosts 白名单内", host)
	}

	method := strings.ToUpper(strings.TrimSpace(request.Method))
	if method == "" {
		method = http.MethodGet
	}
	if !allowedHTTPMethods[method] {
		return HTTPResponse{}, fmt.Errorf("不支持的 HTTP 方法 %q", method)
	}
	timeout := time.Duration(request.TimeoutMs) * time.Millisecond
	if request.TimeoutMs <= 0 {
		timeout = defaultPluginHTTPTimeout
	}
	if timeout > maxPluginHTTPTimeout {
		timeout = maxPluginHTTPTimeout
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	var bodyReader io.Reader
	if request.Body != "" {
		bodyReader = strings.NewReader(request.Body)
	}
	httpReq, err := http.NewRequestWithContext(ctx, method, rawURL, bodyReader)
	if err != nil {
		return HTTPResponse{}, fmt.Errorf("构造请求失败: %w", err)
	}
	for name, value := range request.Headers {
		name = strings.TrimSpace(name)
		if name == "" || strings.EqualFold(name, "Host") {
			continue
		}
		httpReq.Header.Set(name, value)
	}

	client := getmeta.NewProxyHTTPClient(timeout)
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= maxPluginHTTPRedirects {
			return fmt.Errorf("重定向超过 %d 次", maxPluginHTTPRedirects)
		}
		redirectScheme := strings.ToLower(req.URL.Scheme)
		if redirectScheme != "http" && redirectScheme != "https" {
			return fmt.Errorf("重定向目标只允许 http/https")
		}
		if !hostAllowed(req.URL.Hostname(), manifest.Network.Hosts) {
			return fmt.Errorf("重定向目标域名 %q 不在 network.hosts 白名单内", req.URL.Hostname())
		}
		return nil
	}

	resp, err := client.Do(httpReq)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return HTTPResponse{}, fmt.Errorf("请求超时（%dms）", timeout.Milliseconds())
		}
		return HTTPResponse{}, fmt.Errorf("请求失败: %w", err)
	}
	defer resp.Body.Close()

	limited := io.LimitReader(resp.Body, maxPluginHTTPResponseBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return HTTPResponse{}, fmt.Errorf("读取响应失败: %w", err)
	}
	if len(data) > maxPluginHTTPResponseBytes {
		return HTTPResponse{}, fmt.Errorf("响应体超过 %d MB 上限", maxPluginHTTPResponseBytes>>20)
	}
	headers := make(map[string]string, len(resp.Header))
	for name, values := range resp.Header {
		headers[name] = strings.Join(values, ", ")
	}
	return HTTPResponse{
		Status:  resp.StatusCode,
		Headers: headers,
		Body:    string(data),
	}, nil
}
