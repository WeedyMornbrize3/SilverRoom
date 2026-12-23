// internal/service/source_fill_test.go
//
// 多源补缺规则测试（补缺实现见 internal/service/library_supplement.go）。
//
// 锁住四件事：
//  1. 主源已有的字段一律不被覆盖（主源优先）；
//  2. 主源缺失（空串 / 空数组 / 0）的字段用其他来源补上；
//  3. 补上的字段在 raw_json 的 filledFrom 里记录来源；
//  4. 未知来源 / 与主源相同的来源被跳过，不影响主记录。
//
// 补缺来源直接读库里的完整 raw_json，所以测试不联网。

package service

import (
	"context"
	"testing"

	"SilverRoom/internal/database"
	"SilverRoom/internal/model"
	getmeta "SilverRoom/internal/service/getMeta"
)

func seedSupplementWork(t *testing.T, db *database.SQLiteService, source, workID, rawJSON string) {
	t.Helper()
	if err := db.UpsertLibraryWork(context.Background(), &model.LibraryWork{
		Source:  source,
		WorkID:  workID,
		Name:    "补缺来源作品",
		RawJSON: rawJSON,
	}); err != nil {
		t.Fatalf("准备补缺来源作品失败: %v", err)
	}
}

func TestFillMissingFromSupplements(t *testing.T) {
	db := newTestDB(t)
	// Steam 侧的补缺来源：有社团、发售日、简介、标签、封面、好评率
	seedSupplementWork(t, db, database.SourceSteam, "123456", `{
		"id":"123456",
		"name":"Steam 名称",
		"maker":"Steam 开发商",
		"workType":"游戏",
		"releaseDate":"2025-03-01",
		"summary":"Steam 的简介",
		"tags":["动作","冒险"],
		"coverUrl":"https://example.com/steam.jpg",
		"webRating":4.8,
		"webRatingCount":1200
	}`)

	svc := &LibraryService{DB: db}
	// 主源（DLsite）：社团/名称已有值，发售日/简介/标签/封面/评分缺失
	work := map[string]any{
		"id":    "RJ00000001",
		"name":  "主源名称",
		"maker": "主源社团",
		"tags":  []any{},
	}
	svc.fillMissingFromSupplements(context.Background(), database.SourceDLsite, "RJ00000001", work,
		[]StoreSupplement{
			{Source: database.SourceSteam, WorkID: "123456"},
			{Source: "unknown-source", WorkID: "x"},
			{Source: database.SourceDLsite, WorkID: "RJ00000001"},
		})

	// 1) 主源已有值不被覆盖
	if work["name"] != "主源名称" || work["maker"] != "主源社团" {
		t.Errorf("主源已有字段被覆盖了: name=%v maker=%v", work["name"], work["maker"])
	}
	// 2) 缺失字段被补上
	if work["releaseDate"] != "2025-03-01" {
		t.Errorf("releaseDate 未被补上: %v", work["releaseDate"])
	}
	if work["summary"] != "Steam 的简介" {
		t.Errorf("summary 未被补上: %v", work["summary"])
	}
	if work["coverUrl"] != "https://example.com/steam.jpg" {
		t.Errorf("coverUrl 未被补上: %v", work["coverUrl"])
	}
	if tags, ok := work["tags"].([]any); !ok || len(tags) != 2 {
		t.Errorf("tags 未被补上: %#v", work["tags"])
	}
	// 评分：主源没有有效评分 → 用补缺来源的（0–5 制）
	if rating, _ := webRatingOf(work); rating != 4.8 {
		t.Errorf("webRating 未被补上: %v", rating)
	}
	// 3) filledFrom 记录来源（只记补上的字段）
	filled, ok := work["filledFrom"].(map[string]any)
	if !ok {
		t.Fatalf("filledFrom 未写入: %#v", work["filledFrom"])
	}
	for _, field := range []string{"releaseDate", "summary", "coverUrl", "tags", "webRating"} {
		if filled[field] != database.SourceSteam {
			t.Errorf("filledFrom[%s] = %v，期望 steam", field, filled[field])
		}
	}
	if _, exists := filled["maker"]; exists {
		t.Errorf("主源已有的 maker 不应出现在 filledFrom: %v", filled)
	}
}

func TestFillMissingFromSupplementsPrimaryWins(t *testing.T) {
	db := newTestDB(t)
	seedSupplementWork(t, db, database.SourceVNDB, "V17", `{
		"id":"V17",
		"name":"VNDB 名称",
		"maker":"VNDB 开发商",
		"releaseDate":"2020-01-01",
		"summary":"VNDB 简介",
		"tags":["视觉小说"],
		"webRating":4.2,
		"webRatingCount":300
	}`)
	svc := &LibraryService{DB: db}
	work := map[string]any{
		"id":          "RJ00000002",
		"name":        "主源名称",
		"maker":       "主源社团",
		"releaseDate": "2024-12-31",
		"summary":     "主源简介",
		"tags":        []any{"主源标签"},
		"webRating":   4.9,
	}
	svc.fillMissingFromSupplements(context.Background(), database.SourceDLsite, "RJ00000002", work,
		[]StoreSupplement{{Source: database.SourceVNDB, WorkID: "v17"}})

	if work["releaseDate"] != "2024-12-31" || work["summary"] != "主源简介" {
		t.Errorf("主源已有字段被 VNDB 覆盖了: releaseDate=%v summary=%v", work["releaseDate"], work["summary"])
	}
	if tags, ok := work["tags"].([]any); !ok || len(tags) != 1 || tags[0] != "主源标签" {
		t.Errorf("主源标签被覆盖了: %#v", work["tags"])
	}
	if rating, _ := webRatingOf(work); rating != 4.9 {
		t.Errorf("主源评分被覆盖了: %v", rating)
	}
	if _, exists := work["filledFrom"]; exists {
		t.Errorf("没有字段被补时不应写 filledFrom: %#v", work["filledFrom"])
	}
}

func TestSourceRegistry(t *testing.T) {
	ids := getmeta.SourceIDs()
	want := []string{database.SourceDLsite, database.SourceSteam, database.SourceVNDB, database.SourceBangumi, database.SourceHikarinagi}
	if len(ids) != len(want) {
		t.Fatalf("注册来源数量 = %v，期望 %v", ids, want)
	}
	for i := range want {
		if ids[i] != want[i] {
			t.Errorf("来源顺序 = %v，期望 %v", ids, want)
		}
	}
	// 编号归一化：dlsite 大写 RJ；steam 纯数字；vndb 大写 V 编号
	dlsite, _ := getmeta.GetSource("dlsite")
	if got := dlsite.NormalizeID("rj01721474"); got != "RJ01721474" {
		t.Errorf("dlsite NormalizeID = %q", got)
	}
	steam, _ := getmeta.GetSource("steam")
	if got := steam.NormalizeID(" 1229490 "); got != "1229490" {
		t.Errorf("steam NormalizeID = %q", got)
	}
	if got := steam.NormalizeID("abc"); got != "" {
		t.Errorf("steam 非数字应归一化为空，实际 %q", got)
	}
	vndb, _ := getmeta.GetSource("vndb")
	if got := vndb.NormalizeID("17"); got != "V17" {
		t.Errorf("vndb NormalizeID = %q", got)
	}
	bangumi, _ := getmeta.GetSource("bangumi")
	if got := bangumi.NormalizeID(" 12345 "); got != "12345" {
		t.Errorf("bangumi NormalizeID = %q", got)
	}
	if got := bangumi.NormalizeID("v17"); got != "" {
		t.Errorf("bangumi 非数字应归一化为空，实际 %q", got)
	}
	hikarinagi, _ := getmeta.GetSource("hikarinagi")
	if got := hikarinagi.NormalizeID(" 42 "); got != "42" {
		t.Errorf("hikarinagi NormalizeID = %q", got)
	}
	if got := hikarinagi.NormalizeID("abc"); got != "" {
		t.Errorf("hikarinagi 非数字应归一化为空，实际 %q", got)
	}
	if _, ok := getmeta.GetSource("nope"); ok {
		t.Error("未知来源不应命中注册表")
	}
}
