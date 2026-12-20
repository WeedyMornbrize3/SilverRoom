// internal/service/getMeta/vndb_tag_zh.go
//
// #60（2026-12-20 用户口径）：VNDB 标签只存 / 只显示中文。
// 数据来源：GitHub JodieRuth/VNDB-Profile-Search 的 public/data/vndb-meta-translations.json
// （VNDB Profile Search contributors 维护的 Tag/Trait 中文翻译，CC BY 4.0；
// 见同目录 vndb_tag_zh.NOTICE.txt）。这里只抽出 tags 的 name（en → zh），
// 统一转成小写英文名当键；表里没有的标签保留原名。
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

// TranslateVNDBTagName 供包外（历史数据迁移）复用的导出包装。
func TranslateVNDBTagName(name string) string {
	return translateVndbTagName(name)
}
