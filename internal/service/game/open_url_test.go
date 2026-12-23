// internal/service/game/open_url_test.go
//
// 外链校验测试：http/https 通过，缺域名与非 http(s) 协议被拒绝。

package game

import "testing"

func TestValidateExternalURL(t *testing.T) {
	valid := []string{
		"https://dlsite.com/maniax/work/=/product_id/RJ01234567.html",
		"http://example.com/a?b=c",
		"  https://vndb.org/v17  ",
	}
	for _, raw := range valid {
		if _, err := validateExternalURL(raw); err != nil {
			t.Errorf("validateExternalURL(%q) 应通过，实际报错: %v", raw, err)
		}
	}
	invalid := []string{
		"",
		"file:///C:/Windows/win.ini",
		"javascript:alert(1)",
		"steam://rungameid/123",
		"https://",
		"example.com/no-scheme",
	}
	for _, raw := range invalid {
		if _, err := validateExternalURL(raw); err == nil {
			t.Errorf("validateExternalURL(%q) 应被拒绝", raw)
		}
	}
}
