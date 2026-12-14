// internal/database/library_tags_test.go
//
// 「游戏库列表顺带带标签」（2026-12-14 新增，供 /library 的标签筛选）的测试。
//
// 为什么必须锁这条口径：标签有两个来源（抓取来的 raw_json.tags 与用户整理的
// work_tags），前端筛选完全依赖 ListLibraryWorks 返回的 Tags。口径一旦写歪，
// 用户会遇到「明明删掉了某个标签，还能用它筛出这部作品」这种怪事 ——
// 而这种错误不会报错、只会静默地筛出多余结果，只能靠测试兜住。
//
// 锁定的规则（与 /stats 标签分布同一套）：
//   - 整理过（work_tag_edits 有行）→ 只认 work_tags，**绝不回落抓取标签**；
//   - 没整理过 → raw_json.tags ∪ work_tags（旧版本逐条加过的用户标签）。
package database

import (
	"context"
	"testing"

	"SilverRoom/internal/model"
)

// 没整理过标签：抓取标签与旧的手工标签要一起给出来（并集、去重）。
func TestListLibraryWorks_TagsUnionWhenNotEdited(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()

	work := sampleWork()
	work.RawJSON = `{"id":"RJ01721474","tags":["エルフ","中出し","巨乳"]}`
	if err := s.UpsertLibraryWork(ctx, &work); err != nil {
		t.Fatalf("入库失败: %v", err)
	}
	// 旧版本「逐条加标签」留下的用户标签：有行但没有 edits 标记。
	// work_tags 是惰性建表，直接 INSERT 会 "no such table"，所以先显式建一次。
	if err := s.ensureWorkTagsTable(ctx); err != nil {
		t.Fatalf("建标签表失败: %v", err)
	}
	if err := s.Execute(ctx,
		`INSERT INTO work_tags (source, work_id, tag) VALUES (?, ?, ?)`,
		SourceDLsite, "RJ01721474", "我的标签"); err != nil {
		t.Fatalf("写手工标签失败: %v", err)
	}

	works, err := s.ListLibraryWorks(ctx, "")
	if err != nil {
		t.Fatalf("列库失败: %v", err)
	}
	if len(works) != 1 {
		t.Fatalf("应有 1 条，实际 %d", len(works))
	}
	got := works[0].Tags
	want := []string{"エルフ", "中出し", "巨乳", "我的标签"}
	if len(got) != len(want) {
		t.Fatalf("标签应并集，期望 %v，实际 %v", want, got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("标签应并集且保序（抓取在前、手工在后），期望 %v，实际 %v", want, got)
		}
	}
}

// 整理过标签：只认 work_tags；抓取标签必须消失（用户删掉的不能又冒出来）。
func TestListLibraryWorks_TagsOnlySavedWhenEdited(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()

	work := sampleWork()
	work.RawJSON = `{"id":"RJ01721474","tags":["エルフ","中出し","巨乳"]}`
	if err := s.UpsertLibraryWork(ctx, &work); err != nil {
		t.Fatalf("入库失败: %v", err)
	}
	if err := s.SaveWorkTags(ctx, SourceDLsite, "RJ01721474", []string{"自制标签"}); err != nil {
		t.Fatalf("保存标签失败: %v", err)
	}

	works, err := s.ListLibraryWorks(ctx, "")
	if err != nil {
		t.Fatalf("列库失败: %v", err)
	}
	if len(works[0].Tags) != 1 || works[0].Tags[0] != "自制标签" {
		t.Fatalf("整理过的作品只该认 work_tags，实际 %v", works[0].Tags)
	}
}

// 整理成空列表 = 这个作品确实没有标签（不是"没整理过"）。
// 这是最容易写错的一条：光看 work_tags 有没有行分不清两种情况，必须看 edits 标记。
func TestListLibraryWorks_TagsEmptyWhenEditedToEmpty(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()

	work := sampleWork()
	work.RawJSON = `{"id":"RJ01721474","tags":["エルフ"]}`
	if err := s.UpsertLibraryWork(ctx, &work); err != nil {
		t.Fatalf("入库失败: %v", err)
	}
	if err := s.SaveWorkTags(ctx, SourceDLsite, "RJ01721474", []string{}); err != nil {
		t.Fatalf("保存空标签失败: %v", err)
	}

	works, err := s.ListLibraryWorks(ctx, "")
	if err != nil {
		t.Fatalf("列库失败: %v", err)
	}
	if len(works[0].Tags) != 0 {
		t.Fatalf("整理成空的标签不该回落到抓取标签，实际 %v", works[0].Tags)
	}
}

// 来源隔离：同一个编号在两个来源下各算各的标签。
func TestListLibraryWorks_TagsIsolatedBySource(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()

	dlsite := sampleWork()
	dlsite.RawJSON = `{"id":"RJ01721474","tags":["dlsite 标签"]}`
	if err := s.UpsertLibraryWork(ctx, &dlsite); err != nil {
		t.Fatalf("入库 dlsite 失败: %v", err)
	}
	steam := model.LibraryWork{
		Source:  SourceSteam,
		WorkID:  "RJ01721474", // 故意同编号
		Name:    "Steam 同名作品",
		RawJSON: `{"id":"RJ01721474","tags":["steam 标签"]}`,
	}
	if err := s.UpsertLibraryWork(ctx, &steam); err != nil {
		t.Fatalf("入库 steam 失败: %v", err)
	}

	works, err := s.ListLibraryWorks(ctx, "")
	if err != nil {
		t.Fatalf("列库失败: %v", err)
	}
	if len(works) != 2 {
		t.Fatalf("应有 2 条，实际 %d", len(works))
	}
	for _, item := range works {
		switch item.Source {
		case SourceDLsite:
			if len(item.Tags) != 1 || item.Tags[0] != "dlsite 标签" {
				t.Fatalf("dlsite 的标签串到别的来源了: %v", item.Tags)
			}
		case SourceSteam:
			if len(item.Tags) != 1 || item.Tags[0] != "steam 标签" {
				t.Fatalf("steam 的标签串到别的来源了: %v", item.Tags)
			}
		}
	}
}

// 空库也要能安全调用（fillWorkTags 在 0 条时必须直接返回，不去建表/查表）。
func TestListLibraryWorks_EmptyLibraryTagsNoop(t *testing.T) {
	s := newTestService(t)
	works, err := s.ListLibraryWorks(context.Background(), "")
	if err != nil {
		t.Fatalf("空库列库不该报错: %v", err)
	}
	if len(works) != 0 {
		t.Fatalf("空库应返回空切片，实际 %d 条", len(works))
	}
}
