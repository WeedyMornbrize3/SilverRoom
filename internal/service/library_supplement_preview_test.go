// internal/service/library_supplement_preview_test.go
//
// 补源候选详情预览与入库时自动补源的测试：预览字段与实际写入一致，已有值 / 手动改过的字段被跳过。

package service

import (
	"SilverRoom/internal/database"
	"SilverRoom/internal/model"
	"context"
	"encoding/json"
	"sync"
	"testing"
)

// 补源候选详情预览：
// 预览列出的「将补上」必须与实际 ApplySupplement 写入的字段一致；
// 已有值 / 手动改过的字段进入 Skipped 并给出原因。
func TestPreviewSupplement(t *testing.T) {
	db := newTestDB(t)
	svc := &LibraryService{DB: db}
	ctx := context.Background()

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
	seedSupplementWork(t, db, database.SourceVNDB, "V17", `{
		"id":"V17",
		"name":"VNDB 名称",
		"maker":"VNDB 开发商",
		"releaseDate":"2020-01-01",
		"summary":"VNDB 简介",
		"tags":["悬疑"],
		"webRating":4.2,
		"webRatingCount":300,
		"vndb":{"id":"v17","title":"VNDB 名称"}
	}`)

	req := ApplySupplementRequest{
		WorkID:           "RJ00000001",
		Source:           database.SourceDLsite,
		SupplementSource: database.SourceVNDB,
		SupplementWorkID: "v17",
	}
	preview, err := svc.PreviewSupplement(ctx, req)
	if err != nil {
		t.Fatalf("PreviewSupplement 失败: %v", err)
	}
	if preview.Work == nil || preview.Work["name"] != "VNDB 名称" {
		t.Fatalf("预览应带回候选详情: %+v", preview.Work)
	}

	willFill := map[string]bool{}
	for _, f := range preview.WillFill {
		willFill[f.Field] = true
	}
	for _, field := range []string{"releaseDate", "tags", "webRating", "vndb"} {
		if !willFill[field] {
			t.Errorf("WillFill 应包含 %s，实际 %+v", field, preview.WillFill)
		}
	}
	skipped := map[string]string{}
	for _, f := range preview.Skipped {
		skipped[f.Field] = f.Reason
	}
	if skipped["name"] != "exists" || skipped["maker"] != "exists" {
		t.Errorf("已有值字段应标 exists: %+v", skipped)
	}
	if skipped["summary"] != "userEdited" {
		t.Errorf("用户改过的 summary 应标 userEdited: %+v", skipped)
	}
	// 预览只读：不能写库
	row, _ := db.FindLibraryWork(ctx, database.SourceDLsite, "RJ00000001")
	var stored map[string]any
	_ = json.Unmarshal([]byte(row.RawJSON), &stored)
	if _, has := stored["releaseDate"]; has {
		t.Fatal("预览不应修改主记录")
	}

	// 实际应用后：WillFill 里的字段都应落库，跳过的不应被改
	got, err := svc.ApplySupplement(ctx, req)
	if err != nil {
		t.Fatalf("ApplySupplement 失败: %v", err)
	}
	for field := range willFill {
		if field == "vndb" {
			continue
		}
		if field == "webRating" {
			if rating, _ := webRatingOf(got); rating <= 0 {
				t.Errorf("webRating 应已补上: %v", got["webRating"])
			}
			continue
		}
		if fieldIsEmpty(got[field]) {
			t.Errorf("ApplySupplement 后 %s 仍为空", field)
		}
	}
	if _, has := got["summary"]; has {
		t.Errorf("用户改过的 summary 不应被补回: %v", got["summary"])
	}
}

// 入库时自动跨源补源（Store 调用的 fillMissingFromAutoSources）：
// 用测试注入的按名匹配替身 + 库里已有的候选详情，不联网。
func TestFillMissingFromAutoSources_AtStore(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	seedSupplementWork(t, db, database.SourceSteam, "123456", `{
		"id":"123456",
		"name":"Steam 名称",
		"maker":"Steam 开发商",
		"releaseDate":"2025-05-01",
		"summary":"Steam 简介",
		"tags":["动作"],
		"webRating":4.5,
		"webRatingCount":800
	}`)

	matchedSources := make([]string, 0, 2)
	var matchMu sync.Mutex
	svc := &LibraryService{
		DB: db,
		MatchSourceByName: func(ctx context.Context, source, keyword string) (string, bool) {
			matchMu.Lock()
			matchedSources = append(matchedSources, source)
			matchMu.Unlock()
			if source == database.SourceSteam && keyword == "MissingFieldsGame" {
				return "123456", true
			}
			return "", false
		},
	}

	work := map[string]any{
		"id":   "RJ00000002",
		"name": "MissingFieldsGame",
	}
	svc.fillMissingFromAutoSources(ctx, database.SourceDLsite, "RJ00000002", work)

	// 各来源并发搜索，顺序不固定；只要 Steam 确实被尝试过即可。
	// 「补源顺序优先」由合并阶段保证（按设置顺序应用结果）。
	foundSteam := false
	for _, src := range matchedSources {
		if src == database.SourceSteam {
			foundSteam = true
			break
		}
	}
	if !foundSteam {
		t.Errorf("自动补源应尝试 Steam，实际 %v", matchedSources)
	}
	if work["releaseDate"] != "2025-05-01" || work["summary"] != "Steam 简介" {
		t.Errorf("入库自动补源应补上缺失字段: %#v", work)
	}
	filled, ok := work["filledFrom"].(map[string]any)
	if !ok || filled["releaseDate"] != database.SourceSteam || filled["summary"] != database.SourceSteam {
		t.Errorf("filledFrom 应记录补源来源: %#v", work["filledFrom"])
	}
}
