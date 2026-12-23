// internal/service/getMeta/vndb_test.go
//
// VNDB 源离线单测：编号归一化、简介格式清理、标签过滤与翻译、详情字段映射。

package getmeta

import (
	"strings"
	"testing"
)

func TestNormalizeVndbID(t *testing.T) {
	cases := map[string]string{
		"v17":   "v17",
		"V17":   "v17",
		"17":    "v17",
		" v123": "v123",
		"":      "",
		"abc":   "",
		"v":     "",
		"v17a":  "",
		"RJ123": "",
	}
	for input, want := range cases {
		if got := NormalizeVndbID(input); got != want {
			t.Errorf("NormalizeVndbID(%q) = %q，期望 %q", input, got, want)
		}
	}
	if !LooksLikeVndbID("17") || !LooksLikeVndbID("v17") || LooksLikeVndbID("ever17") {
		t.Errorf("LooksLikeVndbID 判定不符合预期")
	}
}

func TestCleanVndbText(t *testing.T) {
	raw := "第一段 [b]加粗[/b] 文字。\n\n[spoiler]这里剧透[/spoiler]\n\n[url=http://example.com]来源[/url]\n\n\n结束"
	got := cleanVndbText(raw)
	if strings.Contains(got, "这里剧透") {
		t.Errorf("spoiler 内容不应保留: %q", got)
	}
	if strings.Contains(got, "[url") || strings.Contains(got, "[/url]") || strings.Contains(got, "[b]") {
		t.Errorf("格式标记未清理: %q", got)
	}
	if !strings.Contains(got, "加粗") || !strings.Contains(got, "来源") || !strings.Contains(got, "结束") {
		t.Errorf("正文丢失: %q", got)
	}
	if strings.Contains(got, "\n\n\n") {
		t.Errorf("多余空行未合并: %q", got)
	}
}

func TestVndbTagNames(t *testing.T) {
	tags := []vndbTag{
		{ID: "g1", Name: "低权重", Rating: 1.0, Spoiler: 0},
		{ID: "g2", Name: "剧透标签", Rating: 2.8, Spoiler: 1},
		{ID: "g3", Name: "恋爱", Rating: 2.0, Spoiler: 0},
		{ID: "g4", Name: "悬疑", Rating: 2.9, Spoiler: 0},
		{ID: "g5", Name: "悬疑", Rating: 2.7, Spoiler: 0},
	}
	got := vndbTagNames(tags)
	want := []string{"悬疑", "恋爱"}
	if len(got) != len(want) {
		t.Fatalf("vndbTagNames = %v，期望 %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("vndbTagNames[%d] = %q，期望 %q", i, got[i], want[i])
		}
	}
}

func TestBuildVndbWork(t *testing.T) {
	rating := 84.5
	minutes := 1980
	released := "2002-08-29"
	desc := "简介 [b]正文[/b] [spoiler]剧透[/spoiler]"
	title := "Ever17 -the out of infinity-"
	alt := "Ever17"
	vn := vndbVn{
		ID:          "v17",
		Title:       title,
		Alttitle:    alt,
		Aliases:     []string{"E17"},
		Released:    &released,
		LengthMin:   &minutes,
		LengthVotes: 207,
		Description: &desc,
		Rating:      &rating,
		Votecount:   8894,
		Image:       &vndbImage{URL: "https://t.vndb.org/cv/12/79412.jpg"},
		Screenshots: []vndbImage{{URL: "https://t.vndb.org/sf/90/190.jpg"}},
		Tags:        []vndbTag{{Name: "Mystery", Rating: 2.8, Spoiler: 0}},
		Developers:  []vndbProducer{{ID: "p8", Name: "KID"}},
	}
	work := buildVndbWork(vn, []vndbRelease{{ID: "r1", Title: "Release"}}, []vndbCharacter{{ID: "c1", Name: "Kid"}})

	if work["id"] != "V17" || work["name"] != title {
		t.Errorf("id/name 映射不对: %v / %v", work["id"], work["name"])
	}
	if work["maker"] != "KID" || work["makerId"] != "p8" {
		t.Errorf("开发者映射不对: %v / %v", work["maker"], work["makerId"])
	}
	if work["coverUrl"] != "https://t.vndb.org/cv/12/79412.jpg" {
		t.Errorf("coverUrl 映射不对: %v", work["coverUrl"])
	}
	if work["sourceUrl"] != "https://vndb.org/v17" {
		t.Errorf("sourceUrl 映射不对: %v", work["sourceUrl"])
	}
	if work["summary"] != "简介 正文" {
		t.Errorf("summary 清理结果不对: %q", work["summary"])
	}
	if work["webRating"] != 84.5/20.0 || work["webRatingCount"] != 8894 {
		t.Errorf("评分映射不对: %v / %v", work["webRating"], work["webRatingCount"])
	}
	if work["vndb"] == nil || work["vndbReleases"] == nil || work["vndbCharacters"] == nil {
		t.Errorf("原始 VNDB 数据未保留")
	}
	previews, ok := work["previewImages"].([]string)
	if !ok || len(previews) != 1 || previews[0] != "https://t.vndb.org/sf/90/190.jpg" {
		t.Errorf("previewImages 映射不对: %v", work["previewImages"])
	}
	outline, ok := work["outline"].([]map[string]string)
	if !ok {
		t.Fatalf("outline 类型不对: %T", work["outline"])
	}
	joined := ""
	for _, row := range outline {
		joined += row["label"] + "=" + row["value"] + ";"
	}
	for _, wantPart := range []string{"原题=Ever17", "游玩时长=约 33 小时 0 分钟（207 人投票）", "VNDB 评分=84.5 / 100（8894 人评价）"} {
		if !strings.Contains(joined, wantPart) {
			t.Errorf("outline 缺少 %q: %s", wantPart, joined)
		}
	}
}
