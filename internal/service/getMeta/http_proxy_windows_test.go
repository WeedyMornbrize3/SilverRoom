//go:build windows

// internal/service/getMeta/http_proxy_windows_test.go
// Windows 系统代理解析测试：ProxyServer 按协议选择、ProxyOverride 匹配规则。

package getmeta

import (
	"net/http"
	"testing"
)

func TestSelectProxyForScheme(t *testing.T) {
	cases := []struct {
		raw, scheme, want string
	}{
		{"127.0.0.1:7890", "https", "127.0.0.1:7890"},
		{"http=127.0.0.1:8080;https=127.0.0.1:8443", "https", "127.0.0.1:8443"},
		{"http=127.0.0.1:8080;https=127.0.0.1:8443", "http", "127.0.0.1:8080"},
		{"http=127.0.0.1:8080", "https", "127.0.0.1:8080"},
		{"", "https", ""},
	}
	for _, tc := range cases {
		if got := selectProxyForScheme(tc.raw, tc.scheme); got != tc.want {
			t.Errorf("selectProxyForScheme(%q, %q) = %q，期望 %q", tc.raw, tc.scheme, got, tc.want)
		}
	}
}

func TestMatchesProxyOverride(t *testing.T) {
	cases := []struct {
		host, port, override string
		want                 bool
	}{
		{"localhost", "", "", false},
		{"api.bgm.tv", "", "<local>;*.bgm.tv", true},
		{"bgm.tv", "", "*.bgm.tv", false},
		{"example.com", "443", "example.com:443", true},
		{"example.com", "80", "example.com:443", false},
		{"intranet", "", "<local>", true},
	}
	for _, tc := range cases {
		if got := matchesProxyOverride(tc.host, tc.port, tc.override); got != tc.want {
			t.Errorf("matchesProxyOverride(%q, %q, %q) = %v，期望 %v", tc.host, tc.port, tc.override, got, tc.want)
		}
	}
}

func TestSystemProxyWindowsRegistry(t *testing.T) {
	server, _ := readWindowsProxySettings()
	if server == "" {
		t.Skip("当前系统未开启固定代理")
	}
	req, err := http.NewRequest(http.MethodGet, "https://bgm.tv/oauth/access_token", nil)
	if err != nil {
		t.Fatalf("构造请求失败: %v", err)
	}
	proxyURL, err := systemProxy(req)
	if err != nil || proxyURL == nil {
		t.Fatalf("开启系统代理时应返回代理地址: url=%v err=%v", proxyURL, err)
	}
	// 回环地址永远直连
	localReq, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1:47820/callback", nil)
	if localProxy, _ := systemProxy(localReq); localProxy != nil {
		t.Errorf("回环地址不应走代理: %v", localProxy)
	}
}
