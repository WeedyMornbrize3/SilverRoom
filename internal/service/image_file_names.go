// internal/service/image_file_names.go
//
// 图片缓存文件名的小工具：来源归一化 + 文件名安全 token。

package service

import (
	"regexp"
	"strings"
)

// 文件名里只保留字母/数字/下划线/连字符，避免编号里出现路径分隔符。
var unsafeFileToken = regexp.MustCompile(`[^A-Za-z0-9_-]+`)

// normalizeImageSource 把来源标识规整成可用于缓存文件名的形式（非法/空值按 dlsite）。
func normalizeImageSource(source string) string {
	src := strings.ToLower(strings.TrimSpace(source))
	if unsafeFileToken.MatchString(src) || src == "" {
		return "dlsite"
	}
	return src
}

func safeFileToken(value string) string {
	cleaned := unsafeFileToken.ReplaceAllString(value, "_")
	cleaned = strings.Trim(cleaned, "_")
	if cleaned == "" {
		return "work"
	}
	return cleaned
}
