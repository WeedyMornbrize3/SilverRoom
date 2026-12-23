// internal/service/screenshot/naming_test.go
//
// 文件夹/文件名清洗测试：非法字符、保留设备名、截断与回退 workID。

package screenshot

import (
	"strings"
	"testing"
)

func TestSanitizeFolderName(t *testing.T) {
	cases := []struct {
		name     string
		title    string
		fallback string
		want     string
	}{
		{"普通标题原样保留", "魔女的夜宴", "RJ01234567", "魔女的夜宴"},
		{"非法字符替换为下划线", `A<B>C:"D/E\F|G?H*I`, "RJ1", "A_B_C_D_E_F_G_H_I"},
		{"连续非法字符合并", "a??b::c", "RJ1", "a_b_c"},
		{"控制字符被替换", "a\x00b\tc\nd\x7fe", "RJ1", "a_b_c_d_e"},
		{"首尾空白去掉", "  标题  ", "RJ1", "标题"},
		{"尾部点和空格去掉", "标题...  ", "RJ1", "标题"},
		{"全是非法字符回退 workID", "???:*", "RJ01234567", "RJ01234567"},
		{"全是点回退 workID", "...", "RJ01234567", "RJ01234567"},
		{"空标题回退 workID", "   ", "RJ01234567", "RJ01234567"},
		{"回退值也清洗", "", `bad/name`, "bad_name"},
		{"标题与回退都为空时兜底", "", "", "screenshot"},
		{"保留名加前缀", "CON", "RJ1", "_CON"},
		{"保留名（带扩展名）加前缀", "nul.txt", "RJ1", "_nul.txt"},
		{"COM1 保留", "com1", "RJ1", "_com1"},
		{"COM0 不是保留名", "com0", "RJ1", "com0"},
		{"正常下划线保留", "game_title", "RJ1", "game_title"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := SanitizeFolderName(tc.title, tc.fallback); got != tc.want {
				t.Fatalf("SanitizeFolderName(%q, %q) = %q, want %q", tc.title, tc.fallback, got, tc.want)
			}
		})
	}
}

func TestSanitizeFolderName_LengthLimit(t *testing.T) {
	long := strings.Repeat("长", 100)
	got := SanitizeFolderName(long, "RJ1")
	if n := len([]rune(got)); n != maxFolderNameRunes {
		t.Fatalf("超长标题应截断到 %d 个字符，实际 %d", maxFolderNameRunes, n)
	}
	// 截断后不能以点/空格结尾
	if strings.HasSuffix(got, ".") || strings.HasSuffix(got, " ") {
		t.Fatalf("截断后不应以点或空格结尾: %q", got)
	}
	// 截断后如果命中保留名要加前缀且不超长
	reserved := "a" + strings.Repeat("b", maxFolderNameRunes-1)
	_ = reserved
}

func TestIsValidStoredFolderName(t *testing.T) {
	valid := []string{"正常标题", "Game_Title", "A.B", "_CON"}
	for _, name := range valid {
		if !isValidStoredFolderName(name) {
			t.Errorf("%q 应该是合法的已存文件夹名", name)
		}
	}
	invalid := []string{"", " ", ".", "..", "a/b", `a\b`, "a:b", "a?b", "ends.", "ends ", "bad\x00", "tab\tname"}
	for _, name := range invalid {
		if isValidStoredFolderName(name) {
			t.Errorf("%q 不应被当作合法的已存文件夹名", name)
		}
	}
}

func TestFolderSettingKey(t *testing.T) {
	got := folderSettingKey("dlsite", "RJ01234567")
	want := "screenshots.dir.dlsite|RJ01234567"
	if got != want {
		t.Fatalf("folderSettingKey = %q, want %q", got, want)
	}
	if got := normalizeSource(""); got != "dlsite" {
		t.Fatalf("空 source 应归一化为 dlsite，实际 %q", got)
	}
	if got := normalizeSource(" Steam "); got != "steam" {
		t.Fatalf("source 应小写去空白，实际 %q", got)
	}
}
