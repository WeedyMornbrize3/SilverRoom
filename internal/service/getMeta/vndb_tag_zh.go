// internal/service/getMeta/vndb_tag_zh.go
//
// VNDB 标签中文映射：内嵌 vndb_tag_zh.json（来源与许可见 internal/service/getMeta/vndb_tag_zh.NOTICE.txt），
// VNDB 标签只存 / 只显示中文，没有译名时保留英文原名。

package getmeta

import (
	_ "embed"
	"encoding/json"
	"strings"
)

//go:embed vndb_tag_zh.json
var vndbTagZhJSON []byte

var vndbTagZh = map[string]string{}

func init() {
	if err := json.Unmarshal(vndbTagZhJSON, &vndbTagZh); err != nil {
		vndbTagZh = map[string]string{}
	}
}

// translateVndbTagName 把 VNDB 英文标签名翻成简体中文；没有译名时保留原文。
func translateVndbTagName(name string) string {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return ""
	}
	if zh, ok := vndbTagZh[strings.ToLower(trimmed)]; ok && strings.TrimSpace(zh) != "" {
		return zh
	}
	return trimmed
}

// TranslateVNDBTagName 供包外（历史数据迁移）复用的导出包装，语义同 translateVndbTagName。
func TranslateVNDBTagName(name string) string {
	return translateVndbTagName(name)
}
