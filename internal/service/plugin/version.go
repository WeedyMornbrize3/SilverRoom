// internal/service/plugin/version.go
//
// 插件宿主版本常量：插件 apiVersion / appVersion 与 manifest schemaVersion 的唯一来源。
// AppVersion 需与 build/config.yml 的 version 保持一致（应用长期为 beta 版本，引擎匹配时忽略预发布后缀）。

package plugin

const (
	// APIVersion 是 ctx.apiVersion 与 host.info 返回的插件接口版本（契约只增不改）。
	APIVersion = "1.0.0"
	// AppVersion 是宿主应用版本（与 build/config.yml 的 version 保持一致）。
	AppVersion = "0.2.0-beta"
	// ManifestSchemaVersion 是当前宿主支持的 manifest schemaVersion。
	ManifestSchemaVersion = 1
)
