// internal/service/library_supplement_extras_test.go
//
// 附加区块补源规则测试：主源自带附加区块（VNDB / Hikarinagi）时不再从其它来源补附加区块，
// 主源没有附加区块时附加区块只认一个补源；启动清理会删掉旧版本跨源补入的附加区块。

package service

import (
	"SilverRoom/internal/database"
	"SilverRoom/internal/model"
	"context"
	"encoding/json"
	"testing"
)

func testRawJSON(t *testing.T, work map[string]any) string {
	t.Helper()
	blob, err := json.Marshal(work)
	if err != nil {
		t.Fatalf("序列化测试 raw_json 失败: %v", err)
	}
	return string(blob)
}

func testPlanFields(plan []supplementPlanItem) map[string]bool {
	fields := make(map[string]bool, len(plan))
	for _, item := range plan {
		fields[item.Field] = true
	}
	return fields
}

func TestPlanSupplementExtrasPrimaryRules(t *testing.T) {
	vndbExtra := map[string]any{
		"summary":        "VNDB 简介",
		"tags":           []any{"悬疑"},
		"vndb":           map[string]any{"id": "v1"},
		"vndbReleases":   []any{map[string]any{"id": "r1"}},
		"vndbCharacters": []any{map[string]any{"id": "c1"}},
	}

	// 主源 Hikarinagi 自带附加区块：VNDB 只补通用字段，不补 vndb / vndbReleases / vndbCharacters。
	hikarinagiWork := map[string]any{
		"hikarinagiCharacters": []any{map[string]any{"role": "MAIN"}},
	}
	fields := testPlanFields(planSupplementWork(database.SourceHikarinagi, database.SourceVNDB, hikarinagiWork, vndbExtra))
	for _, field := range []string{"vndb", "vndbReleases", "vndbCharacters"} {
		if fields[field] {
			t.Errorf("Hikarinagi 主源不应补入 VNDB 附加区块 %s", field)
		}
	}
	for _, field := range []string{"summary", "tags"} {
		if !fields[field] {
			t.Errorf("Hikarinagi 主源仍应补入通用字段 %s", field)
		}
	}

	// 主源 DLsite 没有附加区块：允许补入 VNDB 附加区块。
	dlFields := testPlanFields(planSupplementWork(database.SourceDLsite, database.SourceVNDB, map[string]any{}, vndbExtra))
	for _, field := range []string{"vndb", "vndbReleases", "vndbCharacters"} {
		if !dlFields[field] {
			t.Errorf("DLsite 主源应补入 VNDB 附加区块 %s", field)
		}
	}

	// 主源 DLsite 已经带有 VNDB 附加区块：Hikarinagi 的附加区块不再补，通用字段仍可补。
	hikarinagiExtra := map[string]any{
		"summary":              "Hikarinagi 简介",
		"hikarinagiCharacters": []any{map[string]any{"role": "MAIN"}},
	}
	dlWithVndb := map[string]any{"vndb": map[string]any{"id": "v1"}}
	plan := testPlanFields(planSupplementWork(database.SourceDLsite, database.SourceHikarinagi, dlWithVndb, hikarinagiExtra))
	if plan["hikarinagiCharacters"] {
		t.Error("已有 VNDB 附加区块时不应再补 Hikarinagi 附加区块")
	}
	if !plan["summary"] {
		t.Error("已有 VNDB 附加区块时仍应补通用字段")
	}
}

func TestApplySupplement_HikarinagiPrimarySkipsVndbExtras(t *testing.T) {
	db := newTestDB(t)
	svc := &LibraryService{DB: db}
	ctx := context.Background()

	hikarinagiRaw := map[string]any{
		"id":                   "54",
		"name":                 "星空列车与白的旅行",
		"hikarinagiCharacters": []any{map[string]any{"role": "MAIN"}},
	}
	if err := db.UpsertLibraryWork(ctx, &model.LibraryWork{
		Source:  database.SourceHikarinagi,
		WorkID:  "54",
		Name:    "星空列车与白的旅行",
		RawJSON: testRawJSON(t, hikarinagiRaw),
	}); err != nil {
		t.Fatalf("准备 Hikarinagi 主记录失败: %v", err)
	}
	seedSupplementWork(t, db, database.SourceVNDB, "V54", `{
		"id":"V54",
		"name":"VNDB 名称",
		"summary":"VNDB 简介",
		"tags":["悬疑"],
		"vndb":{"id":"v54","title":"VNDB 名称"},
		"vndbReleases":[{"id":"r1"}],
		"vndbCharacters":[{"id":"c1"}]
	}`)

	got, err := svc.ApplySupplement(ctx, ApplySupplementRequest{
		WorkID:           "54",
		Source:           database.SourceHikarinagi,
		SupplementSource: database.SourceVNDB,
		SupplementWorkID: "v54",
	})
	if err != nil {
		t.Fatalf("ApplySupplement 失败: %v", err)
	}
	for _, field := range []string{"vndb", "vndbReleases", "vndbCharacters"} {
		if _, has := got[field]; has {
			t.Errorf("手动补源也不应给 Hikarinagi 主源补入 %s", field)
		}
	}
	if got["summary"] != "VNDB 简介" {
		t.Errorf("主源缺失的通用字段应由 VNDB 补上: %v", got["summary"])
	}
	if _, ok := got["hikarinagiCharacters"]; !ok {
		t.Error("Hikarinagi 自己的角色信息应保留")
	}
	row, err := db.FindLibraryWork(ctx, database.SourceHikarinagi, "54")
	if err != nil || row == nil {
		t.Fatalf("读取补源结果失败: %v", err)
	}
	stored := map[string]any{}
	if err := json.Unmarshal([]byte(row.RawJSON), &stored); err != nil {
		t.Fatalf("解析补源结果失败: %v", err)
	}
	if _, has := stored["vndbCharacters"]; has {
		t.Error("补源结果不应把 vndbCharacters 写入库")
	}
}

func TestCleanupSupplementedExtraBlocks(t *testing.T) {
	db := newTestDB(t)
	svc := &LibraryService{DB: db}
	ctx := context.Background()

	seed := func(source, workID string, raw map[string]any) {
		t.Helper()
		if err := db.UpsertLibraryWork(ctx, &model.LibraryWork{
			Source:  source,
			WorkID:  workID,
			Name:    "作品",
			RawJSON: testRawJSON(t, raw),
		}); err != nil {
			t.Fatalf("准备 %s|%s 失败: %v", source, workID, err)
		}
	}
	seed(database.SourceHikarinagi, "54", map[string]any{
		"id":                   "54",
		"name":                 "星空列车与白的旅行",
		"summary":              "主源简介",
		"price":                "100",
		"hikarinagiCharacters": []any{map[string]any{"role": "MAIN"}},
		"vndb":                 map[string]any{"id": "v54"},
		"vndbReleases":         []any{map[string]any{"id": "r1"}},
		"vndbCharacters":       []any{map[string]any{"id": "c1"}},
		"filledFrom": map[string]any{
			"price":          database.SourceSteam,
			"vndb":           database.SourceVNDB,
			"vndbReleases":   database.SourceVNDB,
			"vndbCharacters": database.SourceVNDB,
		},
	})
	seed(database.SourceSteam, "4122860", map[string]any{
		"id":             "4122860",
		"name":           "Steam 作品",
		"summary":        "Steam 简介",
		"vndb":           map[string]any{"id": "v1"},
		"vndbCharacters": []any{map[string]any{"id": "c1"}},
		"filledFrom": map[string]any{
			"vndb":           database.SourceVNDB,
			"vndbCharacters": database.SourceVNDB,
		},
	})
	seed(database.SourceVNDB, "V17", map[string]any{
		"id":                   "V17",
		"name":                 "VNDB 作品",
		"summary":              "VNDB 简介",
		"vndb":                 map[string]any{"id": "v17"},
		"hikarinagiCharacters": []any{map[string]any{"role": "MAIN"}},
		"filledFrom": map[string]any{
			"hikarinagiCharacters": database.SourceHikarinagi,
		},
	})

	svc.CleanupSupplementedExtraBlocks(ctx)
	svc.CleanupSupplementedExtraBlocks(ctx)

	read := func(source, workID string) map[string]any {
		t.Helper()
		row, err := db.FindLibraryWork(ctx, source, workID)
		if err != nil || row == nil {
			t.Fatalf("读取 %s|%s 失败: %v", source, workID, err)
		}
		out := map[string]any{}
		if err := json.Unmarshal([]byte(row.RawJSON), &out); err != nil {
			t.Fatalf("解析 %s|%s 失败: %v", source, workID, err)
		}
		return out
	}

	hikarinagi := read(database.SourceHikarinagi, "54")
	for _, field := range []string{"vndb", "vndbReleases", "vndbCharacters"} {
		if _, has := hikarinagi[field]; has {
			t.Errorf("Hikarinagi 主源应清掉跨源补入的 %s", field)
		}
	}
	if _, has := hikarinagi["hikarinagiCharacters"]; !has {
		t.Error("Hikarinagi 主源自己的角色信息应保留")
	}
	filled, _ := hikarinagi["filledFrom"].(map[string]any)
	if len(filled) != 1 || filled["price"] != database.SourceSteam {
		t.Errorf("filledFrom 应只保留主源通用字段的补源记录: %#v", hikarinagi["filledFrom"])
	}
	if hikarinagi["summary"] != "主源简介" {
		t.Errorf("清理不应影响主源正文: %v", hikarinagi["summary"])
	}

	steam := read(database.SourceSteam, "4122860")
	if _, has := steam["vndb"]; !has {
		t.Error("Steam 主源没有附加区块，VNDB 附加区块应保留")
	}
	if _, has := steam["vndbCharacters"]; !has {
		t.Error("Steam 主源没有附加区块，VNDB 角色应保留")
	}

	vndb := read(database.SourceVNDB, "V17")
	if _, has := vndb["hikarinagiCharacters"]; has {
		t.Error("VNDB 主源应清掉跨源补入的 Hikarinagi 角色")
	}
	if _, has := vndb["vndb"]; !has {
		t.Error("VNDB 主源自己的附加区块应保留")
	}
}
