// internal/service/getMeta/http_proxy.go
//
// 后端 HTTP 客户端的统一入口：代理模式（系统默认 / 直接连接 / 手动配置）、代理失败改直连重试、
// 以及给设置页用的代理测试。代理规则由 proxyForConfig 决定，实际请求走 fallbackTransport。
// 平台相关的系统代理读取见 http_proxy_windows.go 与 http_proxy_other.go。

package getmeta

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"SilverRoom/internal/applog"
	"SilverRoom/internal/database"
)

// 代理模式
const (
	ProxyModeSystem = "system"
	ProxyModeDirect = "direct"
	ProxyModeManual = "manual"
)

// ProxySettingsKey 是代理设置在 app_settings 中的键。
const ProxySettingsKey = "network.proxy"

// defaultProxyBypass 是手动代理的默认绕过列表。
const defaultProxyBypass = "localhost;127.0.0.1;::1"

// ProxyConfig 是代理设置（前端与设置服务共用的形状）。
type ProxyConfig struct {
	Mode     string `json:"mode"`     // system | direct | manual
	Protocol string `json:"protocol"` // http | https | socks5
	Host     string `json:"host"`
	Port     string `json:"port"`
	Bypass   string `json:"bypass"` // 用 ; 或换行分隔的绕过主机列表
}

// ProxyTestResult 是代理测试结果。
type ProxyTestResult struct {
	Ok         bool   `json:"ok"`
	Message    string `json:"message"`
	LatencyMs  int64  `json:"latencyMs"`
	StatusCode int    `json:"statusCode,omitempty"`
}

// DefaultProxyConfig 返回默认代理设置：跟随系统代理。
func DefaultProxyConfig() ProxyConfig {
	return ProxyConfig{
		Mode:     ProxyModeSystem,
		Protocol: "http",
		Host:     "127.0.0.1",
		Port:     "7890",
		Bypass:   defaultProxyBypass,
	}
}

// NormalizeProxyConfig 把缺省或非法字段收敛为合法值；不校验 host/port 是否可用。
func NormalizeProxyConfig(cfg ProxyConfig) ProxyConfig {
	out := cfg
	switch strings.ToLower(strings.TrimSpace(out.Mode)) {
	case ProxyModeDirect:
		out.Mode = ProxyModeDirect
	case ProxyModeManual:
		out.Mode = ProxyModeManual
	default:
		out.Mode = ProxyModeSystem
	}
	switch strings.ToLower(strings.TrimSpace(out.Protocol)) {
	case "https":
		out.Protocol = "https"
	case "socks5":
		out.Protocol = "socks5"
	default:
		out.Protocol = "http"
	}
	out.Host = strings.TrimSpace(out.Host)
	out.Port = strings.TrimSpace(out.Port)
	out.Bypass = normalizeBypass(out.Bypass)
	if out.Host == "" && out.Mode == ProxyModeManual {
		out.Host = "127.0.0.1"
	}
	if out.Port == "" && out.Mode == ProxyModeManual {
		out.Port = "7890"
	}
	return out
}

// ValidateProxyConfig 校验手动代理的主机与端口。
func ValidateProxyConfig(cfg ProxyConfig) error {
	cfg = NormalizeProxyConfig(cfg)
	if cfg.Mode != ProxyModeManual {
		return nil
	}
	host := strings.TrimSpace(cfg.Host)
	if host == "" {
		return errors.New("填写代理主机")
	}
	if strings.ContainsAny(host, " \t/\\") {
		return fmt.Errorf("代理主机格式不正确: %q", host)
	}
	if strings.HasPrefix(host, "http://") || strings.HasPrefix(host, "https://") || strings.HasPrefix(host, "socks5://") {
		return errors.New("代理主机只填主机名或 IP，不要带协议前缀")
	}
	port, err := strconv.Atoi(strings.TrimSpace(cfg.Port))
	if err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("代理端口必须是 1-65535 的数字（收到 %q）", cfg.Port)
	}
	return nil
}

// SetProxyConfig 立即切换当前代理配置。
func SetProxyConfig(cfg ProxyConfig) error {
	normalized := NormalizeProxyConfig(cfg)
	if err := ValidateProxyConfig(normalized); err != nil {
		return err
	}
	proxyConfig.Store(&normalized)
	return nil
}

// CurrentProxyConfig 返回当前生效的代理配置。
func CurrentProxyConfig() ProxyConfig {
	if p := proxyConfig.Load(); p != nil {
		return *p
	}
	return DefaultProxyConfig()
}

// SaveProxyConfig 保存到 app_settings 并立即生效。
func SaveProxyConfig(ctx context.Context, db *database.SQLiteService, cfg ProxyConfig) (ProxyConfig, error) {
	normalized := NormalizeProxyConfig(cfg)
	if err := ValidateProxyConfig(normalized); err != nil {
		return normalized, err
	}
	if db == nil {
		return normalized, errors.New("数据库未就绪")
	}
	blob, err := json.Marshal(normalized)
	if err != nil {
		return normalized, err
	}
	if err := db.SetSetting(ctx, ProxySettingsKey, string(blob)); err != nil {
		return normalized, err
	}
	if err := SetProxyConfig(normalized); err != nil {
		return normalized, err
	}
	return normalized, nil
}

// LoadProxyConfig 从 app_settings 读取代理设置并设为当前配置；没有配置或读取失败时保持默认。
func LoadProxyConfig(ctx context.Context, db *database.SQLiteService) ProxyConfig {
	if db == nil {
		return CurrentProxyConfig()
	}
	raw, err := db.GetSetting(ctx, ProxySettingsKey)
	if err != nil || strings.TrimSpace(raw) == "" {
		return CurrentProxyConfig()
	}
	var cfg ProxyConfig
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return CurrentProxyConfig()
	}
	normalized := NormalizeProxyConfig(cfg)
	if err := ValidateProxyConfig(normalized); err != nil {
		applog.Warn("network", "忽略无效的代理设置: %v", err)
		return CurrentProxyConfig()
	}
	proxyConfig.Store(&normalized)
	return normalized
}

// proxyConfig 保存当前代理设置；nil 表示系统默认。
var proxyConfig atomic.Pointer[ProxyConfig]

// ===== 代理选择 =====

// proxyForRequest 按当前代理设置决定请求使用哪个代理。
func proxyForRequest(req *http.Request) (*url.URL, error) {
	return proxyForConfig(CurrentProxyConfig(), req)
}

// proxyForConfig 按给定配置决定请求使用哪个代理；返回 nil 表示直连。
func proxyForConfig(cfg ProxyConfig, req *http.Request) (*url.URL, error) {
	if req == nil || req.URL == nil {
		return nil, nil
	}
	host := strings.ToLower(strings.TrimSpace(req.URL.Hostname()))
	if host == "" || isLoopbackHost(host) {
		return nil, nil
	}
	switch cfg.Mode {
	case ProxyModeDirect:
		return nil, nil
	case ProxyModeManual:
		if matchesProxyOverride(host, req.URL.Port(), cfg.Bypass) {
			return nil, nil
		}
		return manualProxyURL(cfg)
	default:
		return systemProxy(req)
	}
}

// manualProxyURL 把手动配置转成代理 URL。
func manualProxyURL(cfg ProxyConfig) (*url.URL, error) {
	if err := ValidateProxyConfig(cfg); err != nil {
		return nil, err
	}
	scheme := cfg.Protocol
	if scheme == "" {
		scheme = "http"
	}
	return &url.URL{
		Scheme: scheme,
		Host:   net.JoinHostPort(strings.TrimSpace(cfg.Host), strings.TrimSpace(cfg.Port)),
	}, nil
}

// normalizeBypass 把换行、逗号、分号统一换成 ;，并去掉空项。
func normalizeBypass(raw string) string {
	replacer := strings.NewReplacer("\r\n", ";", "\n", ";", "\r", ";", ",", ";", " ", ";", "\t", ";")
	parts := strings.Split(replacer.Replace(raw), ";")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		item := strings.TrimSpace(part)
		if item != "" {
			out = append(out, item)
		}
	}
	return strings.Join(out, ";")
}

// isLoopbackHost 判断是否本机回环地址（始终直连）。
func isLoopbackHost(host string) bool {
	host = strings.ToLower(strings.Trim(host, "[]"))
	return host == "localhost" || host == "127.0.0.1" || host == "::1" || strings.HasPrefix(host, "127.")
}

// matchesProxyOverride 判断目标主机是否命中绕过列表：支持 <local>（不带点的主机名）、
// 精确主机名、*.example.com / .example.com 通配与 host:port 写法。
func matchesProxyOverride(host, port, overrideRaw string) bool {
	host = strings.ToLower(strings.Trim(strings.TrimSpace(host), "[]"))
	if host == "" || strings.TrimSpace(overrideRaw) == "" {
		return false
	}
	hostPort := host
	if port != "" {
		hostPort = host + ":" + port
	}
	for _, item := range strings.Split(overrideRaw, ";") {
		pattern := strings.ToLower(strings.TrimSpace(item))
		if pattern == "" {
			continue
		}
		if pattern == "<local>" {
			if !strings.Contains(host, ".") && !strings.Contains(host, ":") {
				return true
			}
			continue
		}
		target := host
		if strings.Contains(pattern, ":") {
			target = hostPort
		}
		if pattern == "*" || pattern == target {
			return true
		}
		if strings.HasPrefix(pattern, ".") {
			if strings.HasSuffix(host, pattern) {
				return true
			}
			continue
		}
		if strings.ContainsAny(pattern, "*?") {
			if matched, err := path.Match(pattern, target); err == nil && matched {
				return true
			}
		}
	}
	return false
}

// ===== HTTP 客户端 =====

// newMetaHTTPClient 返回带超时的后端 HTTP 客户端：按当前代理设置走代理，代理失败时改直连重试一次。
func newMetaHTTPClient(timeout time.Duration) *http.Client {
	proxyTransport := http.DefaultTransport.(*http.Transport).Clone()
	proxyTransport.Proxy = proxyForRequest
	directTransport := http.DefaultTransport.(*http.Transport).Clone()
	directTransport.Proxy = nil
	return &http.Client{
		Timeout:   timeout,
		Transport: &fallbackTransport{proxy: proxyTransport, direct: directTransport},
	}
}

// NewProxyHTTPClient 把元数据抓取共用的 HTTP 客户端（代理设置 + 系统代理 + 代理失败改直连重试）
// 暴露给其它后端服务使用，例如插件 host.invoke('http.request')。
func NewProxyHTTPClient(timeout time.Duration) *http.Client {
	return newMetaHTTPClient(timeout)
}

// fallbackTransport 先走当前代理设置；代理请求失败（网络错误或 5xx）时改直连重试一次。
type fallbackTransport struct {
	proxy  *http.Transport
	direct *http.Transport
}

func (t *fallbackTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	proxyURL, proxyErr := proxyForRequest(req)
	if proxyURL == nil {
		// 没有可用代理（直接连接 / 命中绕过列表 / 系统未开代理）时直接走直连。
		return t.direct.RoundTrip(req)
	}
	if proxyErr != nil {
		applog.Warn("network", "解析代理配置失败，改为直连: %v", proxyErr)
		return t.direct.RoundTrip(req)
	}

	resp, err := t.proxy.RoundTrip(req)
	if err == nil && resp.StatusCode < http.StatusInternalServerError {
		return resp, nil
	}
	if req.Context().Err() != nil {
		if resp != nil {
			resp.Body.Close()
		}
		return resp, err
	}

	reason := ""
	if err != nil {
		reason = err.Error()
	} else {
		reason = fmt.Sprintf("HTTP %d", resp.StatusCode)
	}
	applog.Warn("network", "代理请求失败（%s %s，%s），改为直连重试", req.Method, req.URL.Host, reason)

	retry := req.Clone(req.Context())
	if req.Body != nil {
		if req.GetBody == nil {
			if resp != nil {
				resp.Body.Close()
			}
			if err != nil {
				return nil, err
			}
			return nil, fmt.Errorf("代理返回 HTTP %s，且请求体无法重放，未直连重试", reason)
		}
		body, bodyErr := req.GetBody()
		if bodyErr != nil {
			if resp != nil {
				resp.Body.Close()
			}
			if err != nil {
				return nil, err
			}
			return nil, fmt.Errorf("代理返回 HTTP %s，重建请求体失败: %w", reason, bodyErr)
		}
		retry.Body = body
	}
	if resp != nil {
		// 丢弃 5xx 响应体，避免连接无法复用。
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		resp.Body.Close()
	}

	directResp, directErr := t.direct.RoundTrip(retry)
	if directErr != nil {
		applog.Error("network", "直连重试也失败（%s %s）: %v", req.Method, req.URL.Host, directErr)
		if err != nil {
			return nil, fmt.Errorf("代理失败: %v；直连重试失败: %w", err, directErr)
		}
		return nil, fmt.Errorf("代理返回 HTTP %s；直连重试失败: %w", reason, directErr)
	}
	applog.Info("network", "直连重试成功（%s %s，HTTP %d）", req.Method, req.URL.Host, directResp.StatusCode)
	return directResp, nil
}

func (t *fallbackTransport) CloseIdleConnections() {
	t.proxy.CloseIdleConnections()
	t.direct.CloseIdleConnections()
}

// testProxyTarget 是代理测试请求的地址。
const testProxyTarget = "https://www.dlsite.com/"

// TestProxyConfig 用给定代理配置请求 DLsite 首页，返回是否成功与延迟（不改变当前设置）。
func TestProxyConfig(ctx context.Context, cfg ProxyConfig) ProxyTestResult {
	normalized := NormalizeProxyConfig(cfg)
	if err := ValidateProxyConfig(normalized); err != nil {
		return ProxyTestResult{Ok: false, Message: err.Error()}
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if normalized.Mode == ProxyModeDirect {
		transport.Proxy = nil
	} else {
		transport.Proxy = func(req *http.Request) (*url.URL, error) {
			return proxyForConfig(normalized, req)
		}
	}
	client := &http.Client{Timeout: 12 * time.Second, Transport: transport}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, testProxyTarget, nil)
	if err != nil {
		return ProxyTestResult{Ok: false, Message: err.Error()}
	}
	req.Header.Set("User-Agent", defaultUserAgent)
	start := time.Now()
	resp, err := client.Do(req)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		return ProxyTestResult{Ok: false, Message: friendlyProxyError(err), LatencyMs: latency}
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	result := ProxyTestResult{Ok: resp.StatusCode < 500, StatusCode: resp.StatusCode, LatencyMs: latency}
	if result.Ok {
		result.Message = fmt.Sprintf("连接成功（HTTP %d，%d ms）", resp.StatusCode, latency)
	} else {
		result.Message = fmt.Sprintf("目标站点返回 HTTP %d（%d ms）", resp.StatusCode, latency)
	}
	return result
}

// friendlyProxyError 把代理测试的常见网络错误整理成中文提示。
func friendlyProxyError(err error) string {
	text := err.Error()
	switch {
	case strings.Contains(text, "context deadline exceeded"), strings.Contains(text, "Client.Timeout"):
		return "连接超时"
	case strings.Contains(text, "connection refused"):
		return "连接被拒绝（代理未启动或端口不对）"
	case strings.Contains(text, "no such host"):
		return "主机名解析失败"
	default:
		return "连接失败: " + text
	}
}
