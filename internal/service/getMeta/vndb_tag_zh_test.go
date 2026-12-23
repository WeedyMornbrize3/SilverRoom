// internal/service/getMeta/vndb_tag_zh_test.go
//
// 标签中文映射与 Steam 无关标签过滤单测。

package getmeta

import "testing"

func TestTranslateVndbTagName(t *testing.T) {
	cases := map[string]string{
		"Mystery":        "悬疑",
		"mystery":        "悬疑", // 大小写不敏感
		"  Romance  ":    "恋爱",
		"Unknown Tag XY": "Unknown Tag XY",
		"":               "",
	}
	for raw, want := range cases {
		if got := translateVndbTagName(raw); got != want {
			t.Errorf("translateVndbTagName(%q) = %q，期望 %q", raw, got, want)
		}
	}
}

func TestSteamIrrelevantTags(t *testing.T) {
	bad := []string{"完全支持控制器", "DUALSHOCK 控制器支持", "Steam 云", "家庭共享", "Steam 成就", "#category_playable_at_your_own_pace", "Early Access"}
	for _, tag := range bad {
		if !IsIrrelevantSteamTag(tag) {
			t.Errorf("%q 应被视为无关标签", tag)
		}
	}
	good := []string{"动作", "单人", "视觉小说", "Fantasy", "New Blood Interactive"}
	for _, tag := range good {
		if IsIrrelevantSteamTag(tag) {
			t.Errorf("%q 不应被过滤", tag)
		}
	}
}
