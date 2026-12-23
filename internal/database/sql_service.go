// internal/database/sql_service.go
//
// SQLite 服务与通用执行方法：todos 表初始化与迁移、加锁的 Execute / Query / Transaction。
// 游戏库表结构见 internal/database/library_repo.go 的 ensureLibraryTables，设置表见 settings_repo.go。

package database

import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/sqlite"
)

// SQLiteService 是通用数据库服务（使用 Wails 内置 SQLite，无需 CGO）。
type SQLiteService struct {
	DB *sqlite.SQLiteService

	// mu 串行化所有 SQL 语句。
	// SQLite 同一文件上多连接并发写会返回 database is locked (SQLITE_BUSY)；
	// 游戏库表惰性创建（第一次读写才 CREATE TABLE IF NOT EXISTS），并发首次使用会产生 DDL 竞争。
	// 桌面端访问都来自同一个进程、同一个人，串行化的代价可以忽略；
	// Query 一次把行取完再返回，持锁期间不会把锁泄漏给调用方。
	mu sync.Mutex
}

// application.Service 接口实现。

// ServiceStartup 打开数据库连接并初始化表。
func (s *SQLiteService) ServiceStartup(ctx context.Context, options application.ServiceOptions) error {
	log.Println("初始化数据库服务...")
	// 直接使用 s.DB.Execute 测试连接
	if err := s.DB.Open(); err != nil {
		// 如果连接失败，尝试重新创建
		log.Printf("数据库连接失败，尝试重新创建: %v", err)
		// 注意：在 Wails v3 中，ServiceStartup 时连接可能还未建立
		// 解决方法：在窗口创建后再初始化
	}
	if err := initAllTables(application.Get().Context(), s); err != nil {
		log.Fatal("初始化表失败", err)
	}
	log.Println("数据库服务已注册")
	return nil
}

// ServiceShutdown 记录关闭日志。
func (s *SQLiteService) ServiceShutdown(ctx context.Context, options application.ServiceOptions) error {
	log.Println("🔧 关闭数据库服务...")
	return nil
}

// 表初始化。

// initAllTables 建出 todos 表，并执行 todos 列的幂等迁移。
func initAllTables(ctx context.Context, s *SQLiteService) error {
	queries := []string{
		`CREATE TABLE IF NOT EXISTS todos (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			title TEXT NOT NULL,
			description TEXT,
			completed INTEGER DEFAULT 0,  -- 0=false, 1=true
			sort_order INTEGER DEFAULT 0, -- 自定义排序：越小越靠前
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,

		// 游戏库的表不在这里建：作品是入库后才有的数据，没人用的时候建空表只是白占
		// 数据库页（SQLite 每张表至少一个 page）。游戏库表采用惰性创建，
		// 第一次真正读写时才建，见 internal/database/library_repo.go 的 ensureLibraryTables。
	}

	for _, query := range queries {
		if err := s.DB.Execute(query); err != nil {
			return err
		}
	}
	// 老库的 todos 表没有 sort_order 列：补列并按旧展示顺序回填（幂等）；
	// 随后把已下线的 priority 列从老库里移除。
	if err := ensureTodoSortOrderColumn(ctx, s); err != nil {
		return err
	}
	return ensureTodoPriorityColumnRemoved(ctx, s)
}

// ensureTodoSortOrderColumn 确保 todos 表有 sort_order 列（幂等迁移）。
// 用 PRAGMA 先查再加列，不直接 ALTER 后吃掉错误：并发时另一个调用可能刚加完列，
// ALTER 会报 duplicate column，按已存在处理即可。
// 老库刚补列时所有行 sort_order 都是默认值 0，直接排序会变成按 id 颠倒的随机顺序；
// 因此当表里没有任何非 0 的 sort_order 时，按旧展示顺序
// （completed ASC, priority DESC, created_at DESC）回填 0,1,2...，保证列表顺序不变。
// 注意：一旦存在非 0 的 sort_order（拖过顺序或新建过待办，sort_order 为负数），不再回填，避免冲掉自定义顺序。
func ensureTodoSortOrderColumn(ctx context.Context, s *SQLiteService) error {
	if s == nil || s.DB == nil {
		return fmt.Errorf("数据库未就绪")
	}

	rows, err := s.Query(ctx, `PRAGMA table_info(todos)`)
	if err != nil {
		return fmt.Errorf("读取 todos 表结构失败: %w", err)
	}
	hasSortOrder := false
	hasPriority := false
	for _, row := range rows {
		switch textOf(row["name"]) {
		case "sort_order":
			hasSortOrder = true
		case "priority":
			hasPriority = true
		}
	}
	if !hasSortOrder {
		if err := s.Execute(ctx, `ALTER TABLE todos ADD COLUMN sort_order INTEGER DEFAULT 0`); err != nil {
			// 竞争窗口：另一个调用已经加上了这一列
			if !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
				return fmt.Errorf("为 todos 表添加 sort_order 列失败: %w", err)
			}
		}
	}

	// 空表无需回填；已存在任意非 0 的 sort_order 说明已有自定义顺序（或新数据），不再按旧规则回填。
	stat, err := s.QueryRow(ctx,
		`SELECT COUNT(*) AS total, COALESCE(SUM(CASE WHEN COALESCE(sort_order, 0) <> 0 THEN 1 ELSE 0 END), 0) AS non_zero FROM todos`)
	if err != nil {
		return fmt.Errorf("检查 todos.sort_order 状态失败: %w", err)
	}
	if intOf(stat["total"]) == 0 || intOf(stat["non_zero"]) > 0 {
		return nil
	}

	// 老库回填：按旧展示顺序取 id，再在事务里写 0,1,2...
	// priority 列若已经不在（新库或被先移除的库），退回按完成状态 + 创建时间排。
	orderBy := `completed ASC, created_at DESC`
	if hasPriority {
		orderBy = `completed ASC, priority DESC, created_at DESC`
	}
	ordered, err := s.Query(ctx, `SELECT id FROM todos ORDER BY `+orderBy)
	if err != nil {
		return fmt.Errorf("读取 todos 旧顺序失败: %w", err)
	}
	return s.Transaction(ctx, func(txCtx context.Context) error {
		for i, row := range ordered {
			if err := s.Execute(txCtx, `UPDATE todos SET sort_order = ? WHERE id = ?`, i, intOf(row["id"])); err != nil {
				return fmt.Errorf("回填 todos.sort_order 失败: %w", err)
			}
		}
		return nil
	})
}

// ensureTodoPriorityColumnRemoved 把已下线的 todos.priority 列从老库移除（幂等）。
// 新库的 CREATE TABLE 不建这一列；老库在这里 ALTER TABLE ... DROP COLUMN。
// SQLite 的 DROP COLUMN 要求列上没有索引/视图/触发器引用（todos 没有），
// 并发初始化导致的 "no such column" 按已移除处理。
func ensureTodoPriorityColumnRemoved(ctx context.Context, s *SQLiteService) error {
	if s == nil || s.DB == nil {
		return fmt.Errorf("数据库未就绪")
	}
	rows, err := s.Query(ctx, `PRAGMA table_info(todos)`)
	if err != nil {
		return fmt.Errorf("读取 todos 表结构失败: %w", err)
	}
	hasPriority := false
	for _, row := range rows {
		if textOf(row["name"]) == "priority" {
			hasPriority = true
			break
		}
	}
	if !hasPriority {
		return nil
	}
	if err := s.Execute(ctx, `ALTER TABLE todos DROP COLUMN priority`); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "no such column") {
			return nil
		}
		return fmt.Errorf("移除 todos.priority 列失败: %w", err)
	}
	return nil
}

// 通用执行方法。

// Execute 在串行锁内执行一条写语句。
func (s *SQLiteService) Execute(ctx context.Context, query string, args ...interface{}) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.DB.Execute(query, args...)
}

// Query 在串行锁内执行查询并返回全部行。
func (s *SQLiteService) Query(ctx context.Context, query string, args ...interface{}) ([]map[string]interface{}, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.DB.QueryContext(ctx, query, args...)
}

// QueryRow 执行查询并返回第一行；没有行时返回错误。
func (s *SQLiteService) QueryRow(ctx context.Context, query string, args ...interface{}) (map[string]interface{}, error) {
	rows, err := s.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("没有找到记录")
	}
	return rows[0], nil
}

// GetLastInsertID 读取当前连接最近一次插入的 rowid。
func (s *SQLiteService) GetLastInsertID(ctx context.Context) (int64, error) {
	rows, err := s.Query(ctx, "SELECT last_insert_rowid() AS id")
	if err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		return 0, fmt.Errorf("无法获取插入的 ID")
	}

	switch v := rows[0]["id"].(type) {
	case int64:
		return v, nil
	case int:
		return int64(v), nil
	case float64:
		return int64(v), nil
	default:
		return 0, fmt.Errorf("未知 ID 类型: %T", v)
	}
}

// Transaction 执行事务：fn 返回错误时回滚，否则提交。
func (s *SQLiteService) Transaction(ctx context.Context, fn func(ctx context.Context) error) error {
	if err := s.Execute(ctx, "BEGIN TRANSACTION"); err != nil {
		return err
	}
	if err := fn(ctx); err != nil {
		_ = s.Execute(ctx, "ROLLBACK")
		return err
	}
	return s.Execute(ctx, "COMMIT")
}
