//go:build windows

// internal/service/getMeta/http_proxy_windows.go
// Windows 系统代理读取：环境变量优先，否则读注册表 Internet Settings 的固定代理配置。

package getmeta

import (
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const internetSettingsKey = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`

// systemProxy 返回请求应使用的代理：
//   - 只要设置了 HTTP_PROXY / HTTPS_PROXY / ALL_PROXY 等环境变量，按 Go 标准环境变量规则走（含 NO_PROXY）；
//   - 否则读取 Windows 当前用户的系统代理（Internet Settings 的 ProxyEnable / ProxyServer /
//     ProxyOverride），本机回环地址（127.0.0.1 / localhost / ::1）永远直连；
//   - 未开启系统代理时直连。
//
// 注意：PAC（AutoConfigURL）脚本不在这里解析，只支持固定代理服务器。
func systemProxy(req *http.Request) (*url.URL, error) {
	if envProxyConfigured() {
		return http.ProxyFromEnvironment(req)
	}
	if req == nil || req.URL == nil {
		return nil, nil
	}
	host := strings.ToLower(strings.TrimSpace(req.URL.Hostname()))
	if host == "" || isLoopbackHost(host) {
		return nil, nil
	}
	server, override := readWindowsProxySettings()
	if server == "" {
		return nil, nil
	}
	if matchesProxyOverride(host, req.URL.Port(), override) {
		return nil, nil
	}
	addr := selectProxyForScheme(server, strings.ToLower(req.URL.Scheme))
	if addr == "" {
		return nil, nil
	}
	if !strings.Contains(addr, "://") {
		addr = "http://" + addr
	}
	proxyURL, err := url.Parse(addr)
	if err != nil || proxyURL.Host == "" {
		return nil, nil
	}
	return proxyURL, nil
}

func envProxyConfigured() bool {
	for _, key := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "ALL_PROXY", "all_proxy"} {
		if strings.TrimSpace(os.Getenv(key)) != "" {
			return true
		}
	}
	return false
}

func isLoopbackHost(host string) bool {
	host = strings.ToLower(strings.Trim(host, "[]"))
	return host == "localhost" || host == "127.0.0.1" || host == "::1" || strings.HasPrefix(host, "127.")
}

// readWindowsProxySettings 读取当前用户的系统代理（注册表），返回 ProxyServer 与 ProxyOverride 原值。
func readWindowsProxySettings() (server, override string) {
	key, err := registry.OpenKey(registry.CURRENT_USER, internetSettingsKey, registry.QUERY_VALUE)
	if err != nil {
		return "", ""
	}
	defer key.Close()
	enabled, _, err := key.GetIntegerValue("ProxyEnable")
	if err != nil || enabled == 0 {
		return "", ""
	}
	server, _, err = key.GetStringValue("ProxyServer")
	if err != nil {
		return "", ""
	}
	override, _, _ = key.GetStringValue("ProxyOverride")
	return strings.TrimSpace(server), strings.TrimSpace(override)
}

// selectProxyForScheme 解析 ProxyServer：
//
//	"127.0.0.1:7890"                                     → 所有协议都用它
//	"http=127.0.0.1:7890;https=127.0.0.1:7890"           → 按协议取
//
// https 未单独配置时回退到 http 项（常见 Clash / v2ray 写法）。
func selectProxyForScheme(raw, scheme string) string {
	perScheme := map[string]string{}
	fallback := ""
	for _, part := range strings.Split(raw, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if idx := strings.Index(part, "="); idx > 0 {
			key := strings.ToLower(strings.TrimSpace(part[:idx]))
			value := strings.TrimSpace(part[idx+1:])
			if value != "" {
				perScheme[key] = value
			}
			continue
		}
		if fallback == "" {
			fallback = part
		}
	}
	if value := perScheme[scheme]; value != "" {
		return value
	}
	if scheme == "https" {
		if value := perScheme["http"]; value != "" {
			return value
		}
	}
	if fallback != "" {
		return fallback
	}
	return perScheme["http"]
}

// matchesProxyOverride 判断目标主机是否命中系统代理的「请勿对以下列条目开头的地址使用代理」列表：
// 支持 <local>（不带点的主机名）、精确主机名、*.example.com 通配与 host:port 写法。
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
		if strings.ContainsAny(pattern, "*?") {
			if matched, err := path.Match(pattern, target); err == nil && matched {
				return true
			}
		}
	}
	return false
}
