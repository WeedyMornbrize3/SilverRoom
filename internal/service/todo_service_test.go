// internal/service/todo_service_test.go
//
// TODO 自定义排序（sort_order）测试：
//  1. Create 新条目置顶：sort_order = 当前最小值 - 1，GetAll / GetByStatus 都按它排在前面；
//  2. Reorder 按给定 id 顺序持久化 0,1,2...，GetAll 与 GetByStatus 都按自定义顺序返回
//     （不再受 priority / created_at 影响）；
//  3. Reorder 空数组是安全的 no-op。
//
// 复用 library_remove_test.go 里的 newTestDB（真实临时 SQLite 文件）。
package service

import (
	"context"
	"testing"

	"SilverRoom/internal/model"
)

// newTodoTestService 建一张带 sort_order 的 todos 表（与 initAllTables 的正式 DDL 一致）。
func newTodoTestService(t *testing.T) (*TodoService, context.Context) {
	t.Helper()
	db := newTestDB(t)
	ctx := context.Background()
	if err := db.Execute(ctx, `CREATE TABLE IF NOT EXISTS todos (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		title TEXT NOT NULL,
		description TEXT,
		priority INTEGER DEFAULT 1,
		completed INTEGER DEFAULT 0,
		sort_order INTEGER DEFAULT 0,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
	)`); err != nil {
		t.Fatalf("创建 todos 表失败: %v", err)
	}
	return &TodoService{DB: db}, ctx
}

func createTodoForTest(t *testing.T, svc *TodoService, ctx context.Context, title string, priority int) *model.Todo {
	t.Helper()
	todo, err := svc.Create(ctx, model.CreateTodoDTO{Title: title, Priority: priority})
	if err != nil {
		t.Fatalf("创建 TODO %q 失败: %v", title, err)
	}
	return todo
}

func todoIDs(todos []model.Todo) []int64 {
	ids := make([]int64, len(todos))
	for i, todo := range todos {
		ids[i] = todo.ID
	}
	return ids
}

func sameIDs(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestTodoCreatePlacesNewItemOnTop(t *testing.T) {
	svc, ctx := newTodoTestService(t)

	first := createTodoForTest(t, svc, ctx, "第一条", 0)
	second := createTodoForTest(t, svc, ctx, "第二条", 1)
	third := createTodoForTest(t, svc, ctx, "第三条", 2)

	if first.SortOrder != -1 || second.SortOrder != -2 || third.SortOrder != -3 {
		t.Fatalf("新条目 sort_order 应依次为 -1,-2,-3，实际 %d,%d,%d",
			first.SortOrder, second.SortOrder, third.SortOrder)
	}

	all, err := svc.GetAll(ctx)
	if err != nil {
		t.Fatalf("GetAll 失败: %v", err)
	}
	want := []int64{third.ID, second.ID, first.ID}
	if got := todoIDs(all); !sameIDs(got, want) {
		t.Errorf("GetAll 顺序 = %v，期望 %v（新条目在最上面，不按优先级重排）", got, want)
	}

	pending, err := svc.GetByStatus(ctx, false)
	if err != nil {
		t.Fatalf("GetByStatus 失败: %v", err)
	}
	if got := todoIDs(pending); !sameIDs(got, want) {
		t.Errorf("GetByStatus 顺序 = %v，期望 %v", got, want)
	}
}

func TestTodoReorderPersistsAndGetAllFollowsOrder(t *testing.T) {
	svc, ctx := newTodoTestService(t)

	low := createTodoForTest(t, svc, ctx, "低优", 0)
	mid := createTodoForTest(t, svc, ctx, "中优", 1)
	high := createTodoForTest(t, svc, ctx, "高优", 2)

	// 把低优拖到最前，高优拖到最后：顺序必须完全由 sort_order 决定
	newOrder := []int64{low.ID, mid.ID, high.ID}
	if err := svc.Reorder(ctx, newOrder); err != nil {
		t.Fatalf("Reorder 失败: %v", err)
	}

	// 落盘的 sort_order 必须是 0,1,2...
	raw, err := svc.DB.Query(ctx, `SELECT id, sort_order FROM todos ORDER BY id ASC`)
	if err != nil {
		t.Fatalf("查询 sort_order 失败: %v", err)
	}
	gotSort := make(map[int64]int64, len(raw))
	for _, row := range raw {
		gotSort[row["id"].(int64)] = row["sort_order"].(int64)
	}
	for i, id := range newOrder {
		if gotSort[id] != int64(i) {
			t.Errorf("id=%d 的 sort_order = %d，期望 %d", id, gotSort[id], i)
		}
	}

	all, err := svc.GetAll(ctx)
	if err != nil {
		t.Fatalf("GetAll 失败: %v", err)
	}
	if got := todoIDs(all); !sameIDs(got, newOrder) {
		t.Errorf("Reorder 后 GetAll 顺序 = %v，期望 %v", got, newOrder)
	}

	// GetByStatus 同样以 sort_order 优先
	pending, err := svc.GetByStatus(ctx, false)
	if err != nil {
		t.Fatalf("GetByStatus 失败: %v", err)
	}
	if got := todoIDs(pending); !sameIDs(got, newOrder) {
		t.Errorf("Reorder 后 GetByStatus 顺序 = %v，期望 %v", got, newOrder)
	}

	// 再次 Reorder 成另一种顺序，验证可重复持久化
	another := []int64{high.ID, low.ID, mid.ID}
	if err := svc.Reorder(ctx, another); err != nil {
		t.Fatalf("第二次 Reorder 失败: %v", err)
	}
	all, _ = svc.GetAll(ctx)
	if got := todoIDs(all); !sameIDs(got, another) {
		t.Errorf("第二次 Reorder 后 GetAll 顺序 = %v，期望 %v", got, another)
	}

	// 空数组：安全 no-op，不影响现有顺序
	if err := svc.Reorder(ctx, nil); err != nil {
		t.Fatalf("空数组 Reorder 应返回 nil，实际: %v", err)
	}
	if err := svc.Reorder(ctx, []int64{}); err != nil {
		t.Fatalf("空切片 Reorder 应返回 nil，实际: %v", err)
	}
	all, _ = svc.GetAll(ctx)
	if got := todoIDs(all); !sameIDs(got, another) {
		t.Errorf("空数组 Reorder 后顺序 = %v，期望保持 %v", got, another)
	}
}

func TestTodoReorderUnknownIDIsIgnored(t *testing.T) {
	svc, ctx := newTodoTestService(t)

	a := createTodoForTest(t, svc, ctx, "A", 1)
	b := createTodoForTest(t, svc, ctx, "B", 1)
	c := createTodoForTest(t, svc, ctx, "C", 1) // 不在 ids 里：保持原 sort_order(-3) 不变，仍在最前

	// 含一个不存在的 id：不应报错；UPDATE 影响 0 行而已
	if err := svc.Reorder(ctx, []int64{b.ID, 999999, a.ID}); err != nil {
		t.Fatalf("Reorder 失败: %v", err)
	}
	all, err := svc.GetAll(ctx)
	if err != nil {
		t.Fatalf("GetAll 失败: %v", err)
	}
	want := []int64{c.ID, b.ID, a.ID}
	if got := todoIDs(all); !sameIDs(got, want) {
		t.Errorf("Reorder 后 GetAll 顺序 = %v，期望 %v", got, want)
	}
}
