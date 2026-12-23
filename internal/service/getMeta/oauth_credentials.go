// internal/service/getMeta/oauth_credentials.go
//
// 数据源 OAuth 应用的全局凭据变量，构建时由 internal/service/getMeta/oauth_credentials.local.go 初始化或用 -ldflags -X 注入。

package getmeta

import "strings"

// BangumiBuiltinAppID / BangumiBuiltinAppSecret / HikarinagiBuiltinClientID 是构建时内置的应用凭据。
// 必须是 var（-ldflags -X 只能注入 var）；未配置时回退到设置或 internal/service/getMeta/source_auth.go 的测试常量。
// 注意：凭据编译进二进制后无法防止被反编译提取。
var (
	BangumiBuiltinAppID       = ""
	BangumiBuiltinAppSecret   = ""
	HikarinagiBuiltinClientID = ""
)

// BangumiHasBuiltinCredentials 判断当前构建是否内置了完整的 Bangumi 应用凭据。
func BangumiHasBuiltinCredentials() bool {
	return strings.TrimSpace(BangumiBuiltinAppID) != "" && strings.TrimSpace(BangumiBuiltinAppSecret) != ""
}

// BangumiEffectiveCredentials 返回实际用于 OAuth 的 App ID / App Secret：
// 有内置凭据用内置，否则退回配置里保存的（未内置凭据的开发构建 / 单测兜底）。
func BangumiEffectiveCredentials(fallbackID, fallbackSecret string) (string, string) {
	if BangumiHasBuiltinCredentials() {
		return strings.TrimSpace(BangumiBuiltinAppID), strings.TrimSpace(BangumiBuiltinAppSecret)
	}
	return strings.TrimSpace(fallbackID), strings.TrimSpace(fallbackSecret)
}

// HikarinagiEffectiveClientID 返回实际用于 OAuth 的 Hikarinagi 公共客户端 client_id：
// 隐藏文件里填了就用它，否则退回 fallback（internal/service/getMeta/source_auth.go 的测试常量）。
func HikarinagiEffectiveClientID(fallback string) string {
	if id := strings.TrimSpace(HikarinagiBuiltinClientID); id != "" {
		return id
	}
	return strings.TrimSpace(fallback)
}
