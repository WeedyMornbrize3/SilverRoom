// internal/service/getMeta/oauth_credentials.go
//
// 数据源 OAuth 应用的全局凭据变量：
//   - BangumiBuiltinAppID / BangumiBuiltinAppSecret：Bangumi OAuth 应用凭据；
//   - HikarinagiBuiltinClientID：Hikarinagi 公共客户端 client_id。
//
// 默认由本机隐藏文件 oauth_credentials.local.go 的 init() 填充：
//   - 该文件已被 .gitignore 忽略，只存在于构建机，不会提交到 GitHub；
//   - 模板见同目录 oauth_credentials.local.go.example。
//
// 也可以在构建时用 -ldflags -X 注入（官方构建 / CI）：
//
//	-X SilverRoom/internal/service/getMeta.BangumiBuiltinAppID=...
//	-X SilverRoom/internal/service/getMeta.BangumiBuiltinAppSecret=...
//	-X SilverRoom/internal/service/getMeta.HikarinagiBuiltinClientID=...
//
// 没配置内置凭据时（普通 clone / 单测），Bangumi 会退回设置里保存的 App ID / App Secret，
// Hikarinagi 会退回 source_auth.go 里的测试常量。
// 注意：只要凭据被编译进客户端二进制，就无法防止被反编译提取；公开分发前请知悉风险。
package getmeta

import "strings"

// BangumiBuiltinAppID / BangumiBuiltinAppSecret / HikarinagiBuiltinClientID 是构建时内置的应用凭据。
// 必须是 var（不能是 const），-ldflags -X 只能注入 var。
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
// 隐藏文件里填了就用它，否则退回 fallback（source_auth.go 的测试常量）。
func HikarinagiEffectiveClientID(fallback string) string {
	if id := strings.TrimSpace(HikarinagiBuiltinClientID); id != "" {
		return id
	}
	return strings.TrimSpace(fallback)
}
