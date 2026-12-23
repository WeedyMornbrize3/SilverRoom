// internal/service/library_supplement_test.go
//
// ApplySupplement 的补缺与幂等测试（补缺来源直接读库里的候选详情，不联网）。

package service

import (
	"context"
	"encoding/json"
	"testing"

	"SilverRoom/internal/database"
	"SilverRoom/internal/model"
)

func TestApplySupplementFromStoredCandidate(t *testing.T) {
	db := newTestDB(t)
	svc := &LibraryService{DB: db}
	ctx := context.Background()

	// 主记录：缺 releaseDate / summary / tags；summary 被手动清空（userEdited 里有记录）
	primaryRaw := map[string]any{
		"id":         "RJ00000001",
		"name":       "主作品",
		"maker":      "主社团",
		"userEdited": []any{"summary"},
	}
	blob, _ := json.Marshal(primaryRaw)
	if err := db.UpsertLibraryWork(ctx, &model.LibraryWork{
		Source:  database.SourceDLsite,
		WorkID:  "RJ00000001",
		Name:    "主作品",
		Maker:   "主社团",
		RawJSON: string(blob),
	}); err != nil {
		t.Fatalf("准备主记录失败: %v", err)
	}

	// 补源（VNDB）：已在库里 → ApplySupplement 不用联网
	seedSupplementWork(t, db, database.SourceVNDB, "V17", `{
		"id":"V17",
		"name":"VNDB 名称",
		"maker":"VNDB 开发商",
		"releaseDate":"2020-01-01",
		"summary":"VNDB 简介",
		"tags":["悬疑"],
		"webRating":4.2,
		"webRatingCount":300,
		"vndb":{"id":"v17","title":"VNDB 名称"},
		"vndbReleases":[{"id":"r1","title":"Release"}],
		"vndbCharacters":[{"id":"c1","name":"Kid"}]
	}`)

	got, err := svc.ApplySupplement(ctx, ApplySupplementRequest{
		WorkID:           "RJ00000001",
		Source:           database.SourceDLsite,
		SupplementSource: database.SourceVNDB,
		SupplementWorkID: "v17",
	})
	if err != nil {
		t.Fatalf("ApplySupplement 失败: %v", err)
	}
	if got["maker"] != "主社团" || got["name"] != "主作品" {
		t.Errorf("主源已有字段被覆盖: maker=%v name=%v", got["maker"], got["name"])
	}
	if got["releaseDate"] != "2020-01-01" {
		t.Errorf("releaseDate 应被补上: %v", got["releaseDate"])
	}
	if _, has := got["summary"]; has {
		t.Errorf("用户清空过的 summary 不应被补回: %v", got["summary"])
	}
	filled, ok := got["filledFrom"].(map[string]any)
	if !ok || filled["releaseDate"] != database.SourceVNDB {
		t.Errorf("filledFrom 记录不对: %#v", got["filledFrom"])
	}
	if _, ok := got["vndb"]; !ok {
		t.Error("VNDB 附加区块应被补上")
	}

	// 已落库
	row, err := db.FindLibraryWork(ctx, database.SourceDLsite, "RJ00000001")
	if err != nil || row == nil {
		t.Fatalf("重新读取主记录失败: %v", err)
	}
	var stored map[string]any
	if err := json.Unmarshal([]byte(row.RawJSON), &stored); err != nil {
		t.Fatalf("解析落库 raw_json 失败: %v", err)
	}
	if stored["releaseDate"] != "2020-01-01" {
		t.Errorf("补全结果未写回库: %#v", stored["releaseDate"])
	}
}

func TestApplySupplementFromHikarinagiExtras(t *testing.T) {
	db := newTestDB(t)
	svc := &LibraryService{DB: db}
	ctx := context.Background()

	blob, _ := json.Marshal(map[string]any{
		"id":   "RJ00000002",
		"name": "主作品二",
	})
	if err := db.UpsertLibraryWork(ctx, &model.LibraryWork{
		Source:  database.SourceDLsite,
		WorkID:  "RJ00000002",
		Name:    "主作品二",
		RawJSON: string(blob),
	}); err != nil {
		t.Fatalf("准备主记录失败: %v", err)
	}
	seedSupplementWork(t, db, database.SourceHikarinagi, "42", `{
		"id":"42",
		"name":"Hikari 名称",
		"maker":"Hikari 开发商",
		"hikarinagi":{"id":42},
		"hikarinagiCharacters":[{"role":"MAIN","character":{"id":1,"name":"A"}}],
		"hikarinagiStaff":[{"role":"SCENARIO","person":{"id":2,"name":"B"}}],
		"hikarinagiRelations":[{"relation":"SEQUEL","galgame":{"id":43}}],
		"hikarinagiDevelopers":[{"id":5,"name":"Hikari 开发商"}],
		"hikarinagiProducers":[{"role":"PUBLISHER","producer":{"id":6,"name":"P"}}]
	}`)

	got, err := svc.ApplySupplement(ctx, ApplySupplementRequest{
		WorkID:           "RJ00000002",
		Source:           database.SourceDLsite,
		SupplementSource: database.SourceHikarinagi,
		SupplementWorkID: "42",
	})
	if err != nil {
		t.Fatalf("ApplySupplement 失败: %v", err)
	}
	if got["maker"] != "Hikari 开发商" {
		t.Errorf("maker 应被补上: %v", got["maker"])
	}
	for _, field := range []string{
		"hikarinagi", "hikarinagiCharacters", "hikarinagiStaff",
		"hikarinagiRelations", "hikarinagiDevelopers", "hikarinagiProducers",
	} {
		if _, ok := got[field]; !ok {
			t.Errorf("Hikarinagi 附加区块 %s 应被补上", field)
		}
	}
	filled, ok := got["filledFrom"].(map[string]any)
	if !ok || filled["hikarinagiCharacters"] != database.SourceHikarinagi {
		t.Errorf("filledFrom 记录不对: %#v", got["filledFrom"])
	}
}

func TestMigrateLegacyTags(t *testing.T) {
	db := newTestDB(t)
	svc := &LibraryService{DB: db}
	ctx := context.Background()

	vndbRaw := `{
		"id":"V17",
		"name":"Ever17",
		"tags":["Mystery","Mystery","Unknown English Tag","Romance"],
		"vndb":{"tags":[{"id":"g1","name":"Mystery"},{"id":"g2","name":"Unknown English Tag"}]}
	}`
	if err := db.UpsertLibraryWork(ctx, &model.LibraryWork{
		Source: database.SourceVNDB, WorkID: "V17", Name: "Ever17", RawJSON: vndbRaw,
	}); err != nil {
		t.Fatalf("准备 VNDB 记录失败: %v", err)
	}
	steamRaw := `{
		"id":"1229490",
		"name":"ULTRAKILL",
		"tags":["动作","单人","完全支持控制器","Steam 云","家庭共享","#category_foo","Steam 成就"]
	}`
	if err := db.UpsertLibraryWork(ctx, &model.LibraryWork{
		Source: database.SourceSteam, WorkID: "1229490", Name: "ULTRAKILL", RawJSON: steamRaw,
	}); err != nil {
		t.Fatalf("准备 Steam 记录失败: %v", err)
	}

	if err := svc.MigrateLegacyTags(ctx); err != nil {
		t.Fatalf("迁移历史标签失败: %v", err)
	}
	// 幂等：第二次不应报错也不应再改
	if err := svc.MigrateLegacyTags(ctx); err != nil {
		t.Fatalf("第二次迁移失败: %v", err)
	}

	vndbRow, _ := db.FindLibraryWork(ctx, database.SourceVNDB, "V17")
	var vndbWork map[string]any
	_ = json.Unmarshal([]byte(vndbRow.RawJSON), &vndbWork)
	tags := stringSlice(vndbWork["tags"])
	if len(tags) != 3 || tags[0] != "悬疑" || tags[1] != "Unknown English Tag" {
		t.Errorf("VNDB 标签迁移结果不对: %v", tags)
	}
	for _, tag := range tags {
		if tag == "Mystery" || tag == "Romance" {
			t.Errorf("英文标签未翻译: %v", tags)
		}
	}
	vndbBlock, _ := vndbWork["vndb"].(map[string]any)
	rawTags, _ := vndbBlock["tags"].([]any)
	if len(rawTags) != 2 {
		t.Fatalf("vndb.tags 数量不对: %#v", vndbBlock["tags"])
	}
	first, _ := rawTags[0].(map[string]any)
	if first["name"] != "悬疑" {
		t.Errorf("vndb.tags 名称未翻译: %#v", first)
	}

	steamRow, _ := db.FindLibraryWork(ctx, database.SourceSteam, "1229490")
	var steamWork map[string]any
	_ = json.Unmarshal([]byte(steamRow.RawJSON), &steamWork)
	steamTags := stringSlice(steamWork["tags"])
	want := []string{"动作", "单人"}
	if len(steamTags) != len(want) {
		t.Fatalf("Steam 标签过滤结果 = %v，期望 %v", steamTags, want)
	}
	for i := range want {
		if steamTags[i] != want[i] {
			t.Errorf("Steam 标签[%d] = %q，期望 %q", i, steamTags[i], want[i])
		}
	}
}

func stringSlice(value any) []string {
	list, _ := value.([]any)
	out := make([]string, 0, len(list))
	for _, item := range list {
		if text, ok := item.(string); ok {
			out = append(out, text)
		}
	}
	return out
}
