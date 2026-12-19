// internal/database/todo_migration_test.go
//
// todos.sort_order 初始化 / 迁移测试：
//  1. 全新库：initAllTables 建出的 todos 表自带 sort_order 列，重复调用幂等；
//  2. 老库升级：已有表没有 sort_order 列时，自动补列并按升级前的展示顺序
//     （completed ASC, priority DESC, created_at DESC）回填 0,1,2...
//  3. 已存在自定义顺序（存在非 0 的 sort_order）时，重复初始化不会把顺序冲掉；
//  4. 老库的 priority 列在迁移后被移除（2026-12-19 用户「todo 去除优先级」）。
package database

import (
	"context"
	"testing"
)

// todoColumnNames 读取 todos 表当前所有列名。
func todoColumnNames(t *testing.T, s *SQLiteService) map[string]bool {
	t.Helper()
	rows, err := s.Query(context.Background(), `PRAGMA table_info(todos)`)
	if err != nil {
		t.Fatalf("读取 todos 表结构失败: %v", err)
	}
	names := make(map[string]bool, len(rows))
	for _, row := range rows {
		names[textOf(row["name"])] = true
	}
	return names
}

// todoSortOrders 直接读库里的 id -> sort_order（不走 TodoService，避免被测逻辑自证）。
func todoSortOrders(t *testing.T, s *SQLiteService) map[int64]int64 {
	t.Helper()
	rows, err := s.Query(context.Background(), `SELECT id, sort_order FROM todos`)
	if err != nil {
		t.Fatalf("查询 todos.sort_order 失败: %v", err)
	}
	result := make(map[int64]int64, len(rows))
	for _, row := range rows {
		result[intOf(row["id"])] = intOf(row["sort_order"])
	}
	return result
}

func TestInitAllTablesCreatesTodoSortOrderColumn(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()

	if err := initAllTables(ctx, s); err != nil {
		t.Fatalf("初始化表失败: %v", err)
	}
	if !tableExists(t, s, "todos") {
		t.Fatal("初始化后应存在 todos 表")
	}
	if !todoColumnNames(t, s)["sort_order"] {
		t.Fatal("todos 表应包含 sort_order 列")
	}
	if todoColumnNames(t, s)["priority"] {
		t.Fatal("新库的 todos 表不应再有 priority 列（已按用户要求移除）")
	}

	// 幂等：重复初始化不报错
	if err := initAllTables(ctx, s); err != nil {
		t.Fatalf("重复初始化表失败: %v", err)
	}
}

func TestInitAllTablesMigratesLegacyTodosAndBackfillsOrder(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()

	// 模拟升级前的老库：todos 表没有 sort_order 列
	if err := s.Execute(ctx, `CREATE TABLE todos (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		title TEXT NOT NULL,
		description TEXT,
		priority INTEGER DEFAULT 1,
		completed INTEGER DEFAULT 0,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
	)`); err != nil {
		t.Fatalf("创建老表失败: %v", err)
	}
	legacy := []struct {
		id        int64
		title     string
		priority  int
		completed int
		createdAt string
	}{
		{1, "已完成·高优", 2, 1, "2026-01-01 10:00:00"},
		{2, "未完成·低优", 0, 0, "2026-01-01 09:00:00"},
		{3, "未完成·高优·早", 2, 0, "2026-01-01 08:00:00"},
		{4, "未完成·高优·晚", 2, 0, "2026-01-01 12:00:00"},
	}
	for _, row := range legacy {
		if err := s.Execute(ctx,
			`INSERT INTO todos (id, title, priority, completed, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
			row.id, row.title, row.priority, row.completed, row.createdAt, row.createdAt); err != nil {
			t.Fatalf("写入老数据失败: %v", err)
		}
	}

	if err := initAllTables(ctx, s); err != nil {
		t.Fatalf("迁移初始化失败: %v", err)
	}
	if !todoColumnNames(t, s)["sort_order"] {
		t.Fatal("迁移后 todos 表应包含 sort_order 列")
	}
	if todoColumnNames(t, s)["priority"] {
		t.Fatal("迁移后老库的 todos.priority 列应被移除")
	}

	// 旧展示顺序：completed ASC, priority DESC, created_at DESC
	// 未完成（2,3,4）在前；其中高优（3,4）按创建时间晚→早：4、3；再低优 2；最后已完成 1
	orders := todoSortOrders(t, s)
	want := map[int64]int64{4: 0, 3: 1, 2: 2, 1: 3}
	for id, wantOrder := range want {
		if orders[id] != wantOrder {
			t.Errorf("id=%d 的 sort_order = %d，期望 %d（完整：%v）", id, orders[id], wantOrder, orders)
		}
	}

	// 再次初始化：已有非 0 的 sort_order，不能被重新回填覆盖
	if err := s.Execute(ctx, `UPDATE todos SET sort_order = -1 WHERE id = 4`); err != nil {
		t.Fatalf("改写 sort_order 失败: %v", err)
	}
	if err := initAllTables(ctx, s); err != nil {
		t.Fatalf("重复迁移初始化失败: %v", err)
	}
	if got := todoSortOrders(t, s)[4]; got != -1 {
		t.Errorf("已有自定义顺序时不应再次回填：id=4 的 sort_order = %d，期望保持 -1", got)
	}
}
