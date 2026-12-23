// internal/database/collection_repo.go
//
// 收藏库（手动收藏）与首页陈列架的持久化：library_collections / library_collection_works / library_shelves，
// 以及首页视图设置（app_settings 的 library.home.view）。成员键统一为 source:workId。
// 关联：internal/model/collection.go、internal/service/library_collection.go。

package database

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"SilverRoom/internal/model"
)

const (
	// collectionSortDefault 是排序默认值。
	collectionSortDefault = "createdAt"
	// collectionSortOrderDefault 是排序方向默认值。
	collectionSortOrderDefault = "desc"
	// collectionDisplayGrid / Shelf 是陈列形式取值。
	collectionDisplayGrid  = "grid"
	collectionDisplayShelf = "shelf"
	// homeViewSettingKey 是首页视图设置在 app_settings 里的键。
	homeViewSettingKey = "library.home.view"
)

// ensureCollectionTables 惰性创建收藏库相关表（幂等）。
func (s *SQLiteService) ensureCollectionTables(ctx context.Context) error {
	if s == nil || s.DB == nil {
		return fmt.Errorf("数据库未就绪")
	}
	queries := []string{
		`CREATE TABLE IF NOT EXISTS library_collections (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			sort_key TEXT NOT NULL DEFAULT 'createdAt',
			sort_order TEXT NOT NULL DEFAULT 'desc',
			display_form TEXT NOT NULL DEFAULT 'grid',
			collapsed INTEGER NOT NULL DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE IF NOT EXISTS library_collection_works (
			collection_id INTEGER NOT NULL,
			source TEXT NOT NULL,
			work_id TEXT NOT NULL,
			added_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			PRIMARY KEY (collection_id, source, work_id)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_collection_works_work
			ON library_collection_works (source, work_id)`,
		`CREATE TABLE IF NOT EXISTS library_shelves (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			collection_id INTEGER NOT NULL DEFAULT 0,
			sort_key TEXT NOT NULL DEFAULT 'createdAt',
			sort_order TEXT NOT NULL DEFAULT 'desc',
			collapsed INTEGER NOT NULL DEFAULT 0,
			position INTEGER NOT NULL DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
	}
	for _, query := range queries {
		if err := s.Execute(ctx, query); err != nil {
			return fmt.Errorf("初始化收藏库表失败: %w", err)
		}
	}
	return nil
}

// normalizeCollectionSort 校验排序字段与方向，非法时回默认。
func normalizeCollectionSort(sortKey, sortOrder string) (string, string) {
	key := strings.TrimSpace(sortKey)
	switch key {
	case "name", "webRating", "userRating", "playTime", "lastLaunch":
	default:
		key = collectionSortDefault
	}
	order := strings.ToLower(strings.TrimSpace(sortOrder))
	if order != "asc" {
		order = collectionSortOrderDefault
	}
	return key, order
}

// normalizeCollectionDisplay 校验陈列形式，非法时回 grid。
func normalizeCollectionDisplay(form string) string {
	if strings.ToLower(strings.TrimSpace(form)) == collectionDisplayShelf {
		return collectionDisplayShelf
	}
	return collectionDisplayGrid
}

// normalizeCollectionName 清洗收藏库名称。
func normalizeCollectionName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", fmt.Errorf("收藏库名称不能为空")
	}
	if len([]rune(name)) > 60 {
		return "", fmt.Errorf("收藏库名称最多 60 个字符")
	}
	return name, nil
}

// normalizeWorkKey 把 "source:workId" 解析成规范 (source, workId)；格式不对返回 false。
func normalizeWorkKey(key string) (string, string, bool) {
	idx := strings.Index(key, ":")
	if idx <= 0 || idx == len(key)-1 {
		return "", "", false
	}
	source := normalizeSource(key[:idx])
	workID := normalizeWorkID(key[idx+1:])
	if source == "" || workID == "" {
		return "", "", false
	}
	return source, workID, true
}

// ListCollections 列出全部收藏库（按创建顺序），每个库带上成员键。
func (s *SQLiteService) ListCollections(ctx context.Context) ([]model.LibraryCollection, error) {
	if s == nil || s.DB == nil {
		return nil, fmt.Errorf("数据库未就绪")
	}
	if err := s.ensureCollectionTables(ctx); err != nil {
		return nil, err
	}
	rows, err := s.Query(ctx,
		`SELECT id, name, sort_key, sort_order, display_form, collapsed, created_at
		 FROM library_collections ORDER BY id ASC`)
	if err != nil {
		return nil, fmt.Errorf("读取收藏库失败: %w", err)
	}
	out := make([]model.LibraryCollection, 0, len(rows))
	for _, row := range rows {
		item := model.LibraryCollection{
			ID:          int64Of(row["id"]),
			Name:        textOf(row["name"]),
			SortKey:     textOf(row["sort_key"]),
			SortOrder:   textOf(row["sort_order"]),
			DisplayForm: textOf(row["display_form"]),
			Collapsed:   int64Of(row["collapsed"]) != 0,
			CreatedAt:   textOf(row["created_at"]),
			WorkKeys:    []string{},
		}
		item.SortKey, item.SortOrder = normalizeCollectionSort(item.SortKey, item.SortOrder)
		item.DisplayForm = normalizeCollectionDisplay(item.DisplayForm)
		keys, err := s.listCollectionWorkKeys(ctx, item.ID)
		if err != nil {
			return nil, err
		}
		item.WorkKeys = keys
		out = append(out, item)
	}
	return out, nil
}

// listCollectionWorkKeys 读取一个收藏库的成员键（只返回仍存在于游戏库中的作品）。
func (s *SQLiteService) listCollectionWorkKeys(ctx context.Context, collectionID int64) ([]string, error) {
	rows, err := s.Query(ctx,
		`SELECT cw.source AS source, cw.work_id AS work_id
		 FROM library_collection_works cw
		 JOIN library_works w ON w.source = cw.source AND w.work_id = cw.work_id
		 WHERE cw.collection_id = ?
		 ORDER BY cw.added_at ASC, cw.rowid ASC`, collectionID)
	if err != nil {
		return nil, fmt.Errorf("读取收藏库成员失败: %w", err)
	}
	keys := make([]string, 0, len(rows))
	for _, row := range rows {
		keys = append(keys, textOf(row["source"])+":"+textOf(row["work_id"]))
	}
	return keys, nil
}

// GetCollection 按 id 读取一个收藏库；不存在返回 nil。
func (s *SQLiteService) GetCollection(ctx context.Context, id int64) (*model.LibraryCollection, error) {
	if s == nil || s.DB == nil {
		return nil, fmt.Errorf("数据库未就绪")
	}
	if err := s.ensureCollectionTables(ctx); err != nil {
		return nil, err
	}
	rows, err := s.Query(ctx,
		`SELECT id, name, sort_key, sort_order, display_form, collapsed, created_at
		 FROM library_collections WHERE id = ?`, id)
	if err != nil {
		return nil, fmt.Errorf("读取收藏库失败: %w", err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	row := rows[0]
	item := &model.LibraryCollection{
		ID:          int64Of(row["id"]),
		Name:        textOf(row["name"]),
		SortKey:     textOf(row["sort_key"]),
		SortOrder:   textOf(row["sort_order"]),
		DisplayForm: textOf(row["display_form"]),
		Collapsed:   int64Of(row["collapsed"]) != 0,
		CreatedAt:   textOf(row["created_at"]),
	}
	item.SortKey, item.SortOrder = normalizeCollectionSort(item.SortKey, item.SortOrder)
	item.DisplayForm = normalizeCollectionDisplay(item.DisplayForm)
	keys, err := s.listCollectionWorkKeys(ctx, id)
	if err != nil {
		return nil, err
	}
	item.WorkKeys = keys
	return item, nil
}

// collectionNameTaken 判断名称是否已被其它收藏库占用（忽略大小写）。
func (s *SQLiteService) collectionNameTaken(ctx context.Context, name string, excludeID int64) (bool, error) {
	rows, err := s.Query(ctx, `SELECT id, name FROM library_collections`)
	if err != nil {
		return false, fmt.Errorf("读取收藏库失败: %w", err)
	}
	lower := strings.ToLower(strings.TrimSpace(name))
	for _, row := range rows {
		if int64Of(row["id"]) == excludeID {
			continue
		}
		if strings.ToLower(strings.TrimSpace(textOf(row["name"]))) == lower {
			return true, nil
		}
	}
	return false, nil
}

// CreateCollection 新建一个手动收藏库。
func (s *SQLiteService) CreateCollection(ctx context.Context, name string) (model.LibraryCollection, error) {
	if s == nil || s.DB == nil {
		return model.LibraryCollection{}, fmt.Errorf("数据库未就绪")
	}
	if err := s.ensureCollectionTables(ctx); err != nil {
		return model.LibraryCollection{}, err
	}
	clean, err := normalizeCollectionName(name)
	if err != nil {
		return model.LibraryCollection{}, err
	}
	taken, err := s.collectionNameTaken(ctx, clean, 0)
	if err != nil {
		return model.LibraryCollection{}, err
	}
	if taken {
		return model.LibraryCollection{}, fmt.Errorf("收藏库「%s」已存在", clean)
	}
	if err := s.Execute(ctx,
		`INSERT INTO library_collections (name, sort_key, sort_order, display_form)
		 VALUES (?, ?, ?, ?)`,
		clean, collectionSortDefault, collectionSortOrderDefault, collectionDisplayGrid); err != nil {
		return model.LibraryCollection{}, fmt.Errorf("新建收藏库失败: %w", err)
	}
	row, err := s.QueryRow(ctx, `SELECT id FROM library_collections WHERE rowid = last_insert_rowid()`)
	if err != nil || row == nil {
		return model.LibraryCollection{}, fmt.Errorf("新建收藏库后读取失败: %w", err)
	}
	id := int64Of(row["id"])
	item, err := s.GetCollection(ctx, id)
	if err != nil || item == nil {
		return model.LibraryCollection{}, fmt.Errorf("新建收藏库后读取失败: %w", err)
	}
	return *item, nil
}

// RenameCollection 重命名收藏库。
func (s *SQLiteService) RenameCollection(ctx context.Context, id int64, name string) error {
	if s == nil || s.DB == nil {
		return fmt.Errorf("数据库未就绪")
	}
	if err := s.ensureCollectionTables(ctx); err != nil {
		return err
	}
	clean, err := normalizeCollectionName(name)
	if err != nil {
		return err
	}
	existing, err := s.GetCollection(ctx, id)
	if err != nil {
		return err
	}
	if existing == nil {
		return fmt.Errorf("收藏库不存在")
	}
	taken, err := s.collectionNameTaken(ctx, clean, id)
	if err != nil {
		return err
	}
	if taken {
		return fmt.Errorf("收藏库「%s」已存在", clean)
	}
	if err := s.Execute(ctx,
		`UPDATE library_collections SET name = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`, clean, id); err != nil {
		return fmt.Errorf("重命名收藏库失败: %w", err)
	}
	return nil
}

// DeleteCollection 删除收藏库及其成员关系，同时移除绑定了它的首页陈列架。
func (s *SQLiteService) DeleteCollection(ctx context.Context, id int64) error {
	if s == nil || s.DB == nil {
		return fmt.Errorf("数据库未就绪")
	}
	if err := s.ensureCollectionTables(ctx); err != nil {
		return err
	}
	existing, err := s.GetCollection(ctx, id)
	if err != nil {
		return err
	}
	if existing == nil {
		return fmt.Errorf("收藏库不存在")
	}
	if err := s.Execute(ctx, `DELETE FROM library_collection_works WHERE collection_id = ?`, id); err != nil {
		return fmt.Errorf("删除收藏库成员失败: %w", err)
	}
	if err := s.Execute(ctx, `DELETE FROM library_shelves WHERE collection_id = ?`, id); err != nil {
		return fmt.Errorf("删除收藏库陈列架失败: %w", err)
	}
	if err := s.Execute(ctx, `DELETE FROM library_collections WHERE id = ?`, id); err != nil {
		return fmt.Errorf("删除收藏库失败: %w", err)
	}
	return nil
}

// SetCollectionWorkKeys 用给定的成员键整份替换一个收藏库的成员（只保留仍存在于游戏库中的作品）。
func (s *SQLiteService) SetCollectionWorkKeys(ctx context.Context, id int64, keys []string) (model.LibraryCollection, error) {
	if s == nil || s.DB == nil {
		return model.LibraryCollection{}, fmt.Errorf("数据库未就绪")
	}
	if err := s.ensureCollectionTables(ctx); err != nil {
		return model.LibraryCollection{}, err
	}
	existing, err := s.GetCollection(ctx, id)
	if err != nil {
		return model.LibraryCollection{}, err
	}
	if existing == nil {
		return model.LibraryCollection{}, fmt.Errorf("收藏库不存在")
	}
	// 只保留库中真实存在的作品，并按 source + workId 去重。
	valid := make(map[string]struct{})
	rows, err := s.Query(ctx, `SELECT source, work_id FROM library_works`)
	if err != nil {
		return model.LibraryCollection{}, fmt.Errorf("读取游戏库失败: %w", err)
	}
	for _, row := range rows {
		valid[textOf(row["source"])+":"+textOf(row["work_id"])] = struct{}{}
	}
	next := make([]string, 0, len(keys))
	seen := make(map[string]struct{}, len(keys))
	for _, key := range keys {
		source, workID, ok := normalizeWorkKey(key)
		if !ok {
			continue
		}
		normalized := source + ":" + workID
		if _, exists := valid[normalized]; !exists {
			continue
		}
		if _, dup := seen[normalized]; dup {
			continue
		}
		seen[normalized] = struct{}{}
		next = append(next, normalized)
	}
	if err := s.Transaction(ctx, func(txCtx context.Context) error {
		if err := s.Execute(txCtx, `DELETE FROM library_collection_works WHERE collection_id = ?`, id); err != nil {
			return err
		}
		for _, key := range next {
			source, workID, _ := normalizeWorkKey(key)
			if err := s.Execute(txCtx,
				`INSERT OR IGNORE INTO library_collection_works (collection_id, source, work_id) VALUES (?, ?, ?)`,
				id, source, workID); err != nil {
				return err
			}
		}
		return s.Execute(txCtx, `UPDATE library_collections SET updated_at = CURRENT_TIMESTAMP WHERE id = ?`, id)
	}); err != nil {
		return model.LibraryCollection{}, fmt.Errorf("保存收藏库成员失败: %w", err)
	}
	updated, err := s.GetCollection(ctx, id)
	if err != nil || updated == nil {
		return model.LibraryCollection{}, fmt.Errorf("保存收藏库成员后读取失败: %w", err)
	}
	return *updated, nil
}

// UpdateCollectionView 保存一个收藏库的排序方式、陈列形式与折叠状态。
func (s *SQLiteService) UpdateCollectionView(ctx context.Context, id int64, sortKey, sortOrder, displayForm string, collapsed bool) error {
	if s == nil || s.DB == nil {
		return fmt.Errorf("数据库未就绪")
	}
	if err := s.ensureCollectionTables(ctx); err != nil {
		return err
	}
	existing, err := s.GetCollection(ctx, id)
	if err != nil {
		return err
	}
	if existing == nil {
		return fmt.Errorf("收藏库不存在")
	}
	key, order := normalizeCollectionSort(sortKey, sortOrder)
	form := normalizeCollectionDisplay(displayForm)
	collapsedInt := 0
	if collapsed {
		collapsedInt = 1
	}
	if err := s.Execute(ctx,
		`UPDATE library_collections SET sort_key = ?, sort_order = ?, display_form = ?, collapsed = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`,
		key, order, form, collapsedInt, id); err != nil {
		return fmt.Errorf("保存收藏库视图设置失败: %w", err)
	}
	return nil
}

// RemoveWorkFromCollections 在删除作品时清理它在所有收藏库里的成员关系。
func (s *SQLiteService) RemoveWorkFromCollections(ctx context.Context, source, workID string) error {
	if s == nil || s.DB == nil {
		return nil
	}
	if err := s.ensureCollectionTables(ctx); err != nil {
		return err
	}
	return s.Execute(ctx,
		`DELETE FROM library_collection_works WHERE source = ? AND work_id = ?`,
		normalizeSource(source), normalizeWorkID(workID))
}

// ===== 首页陈列架 =====

// ensureBuiltinHomeShelf 保证首页至少有一个「我的游戏」陈列架（collection_id = 0）。
func (s *SQLiteService) ensureBuiltinHomeShelf(ctx context.Context) error {
	rows, err := s.Query(ctx, `SELECT COUNT(*) AS n FROM library_shelves`)
	if err != nil {
		return fmt.Errorf("读取首页陈列架失败: %w", err)
	}
	if len(rows) > 0 && int64Of(rows[0]["n"]) > 0 {
		return nil
	}
	return s.Execute(ctx,
		`INSERT INTO library_shelves (collection_id, sort_key, sort_order, collapsed, position)
		 VALUES (0, ?, ?, 0, 0)`, collectionSortDefault, collectionSortOrderDefault)
}

// ListHomeShelves 列出首页陈列架（按 position 排序），并清理绑定到已删除收藏库的架子。
func (s *SQLiteService) ListHomeShelves(ctx context.Context) ([]model.LibraryHomeShelf, error) {
	if s == nil || s.DB == nil {
		return nil, fmt.Errorf("数据库未就绪")
	}
	if err := s.ensureCollectionTables(ctx); err != nil {
		return nil, err
	}
	if err := s.ensureBuiltinHomeShelf(ctx); err != nil {
		return nil, err
	}
	_ = s.Execute(ctx,
		`DELETE FROM library_shelves WHERE collection_id <> 0 AND collection_id NOT IN (SELECT id FROM library_collections)`)
	rows, err := s.Query(ctx,
		`SELECT id, collection_id, sort_key, sort_order, collapsed, position
		 FROM library_shelves ORDER BY position ASC, id ASC`)
	if err != nil {
		return nil, fmt.Errorf("读取首页陈列架失败: %w", err)
	}
	out := make([]model.LibraryHomeShelf, 0, len(rows))
	for _, row := range rows {
		key, order := normalizeCollectionSort(textOf(row["sort_key"]), textOf(row["sort_order"]))
		out = append(out, model.LibraryHomeShelf{
			ID:           int64Of(row["id"]),
			CollectionID: int64Of(row["collection_id"]),
			SortKey:      key,
			SortOrder:    order,
			Collapsed:    int64Of(row["collapsed"]) != 0,
			Position:     int(int64Of(row["position"])),
		})
	}
	return out, nil
}

// shelfBindingTaken 判断某个收藏库（0 表示「我的游戏」）是否已被其它陈列架绑定。
func (s *SQLiteService) shelfBindingTaken(ctx context.Context, collectionID, excludeShelfID int64) (bool, error) {
	rows, err := s.Query(ctx,
		`SELECT id FROM library_shelves WHERE collection_id = ? AND id <> ?`,
		collectionID, excludeShelfID)
	if err != nil {
		return false, fmt.Errorf("读取首页陈列架失败: %w", err)
	}
	return len(rows) > 0, nil
}

// homeShelfByID 按 id 读取一个陈列架。
func (s *SQLiteService) homeShelfByID(ctx context.Context, id int64) (model.LibraryHomeShelf, error) {
	row, err := s.QueryRow(ctx,
		`SELECT id, collection_id, sort_key, sort_order, collapsed, position FROM library_shelves WHERE id = ?`, id)
	if err != nil {
		return model.LibraryHomeShelf{}, err
	}
	if row == nil {
		return model.LibraryHomeShelf{}, fmt.Errorf("陈列架不存在")
	}
	key, order := normalizeCollectionSort(textOf(row["sort_key"]), textOf(row["sort_order"]))
	return model.LibraryHomeShelf{
		ID:           int64Of(row["id"]),
		CollectionID: int64Of(row["collection_id"]),
		SortKey:      key,
		SortOrder:    order,
		Collapsed:    int64Of(row["collapsed"]) != 0,
		Position:     int(int64Of(row["position"])),
	}, nil
}

// CreateHomeShelfForCollection 为已有收藏库（0 表示「我的游戏」）在首页末尾创建陈列架；
// 同一收藏库只能被一个陈列架绑定。
func (s *SQLiteService) CreateHomeShelfForCollection(ctx context.Context, collectionID int64) (model.LibraryHomeShelf, error) {
	if s == nil || s.DB == nil {
		return model.LibraryHomeShelf{}, fmt.Errorf("数据库未就绪")
	}
	if err := s.ensureCollectionTables(ctx); err != nil {
		return model.LibraryHomeShelf{}, err
	}
	sortKey, sortOrder := collectionSortDefault, collectionSortOrderDefault
	if collectionID != 0 {
		collection, err := s.GetCollection(ctx, collectionID)
		if err != nil {
			return model.LibraryHomeShelf{}, err
		}
		if collection == nil {
			return model.LibraryHomeShelf{}, fmt.Errorf("收藏库不存在")
		}
		sortKey, sortOrder = collection.SortKey, collection.SortOrder
	}
	if err := s.ensureBuiltinHomeShelf(ctx); err != nil {
		return model.LibraryHomeShelf{}, err
	}
	taken, err := s.shelfBindingTaken(ctx, collectionID, 0)
	if err != nil {
		return model.LibraryHomeShelf{}, err
	}
	if taken {
		return model.LibraryHomeShelf{}, fmt.Errorf("该收藏库已绑定陈列架")
	}
	rows, err := s.Query(ctx, `SELECT COALESCE(MAX(position), 0) AS max_pos FROM library_shelves`)
	if err != nil {
		return model.LibraryHomeShelf{}, fmt.Errorf("读取首页陈列架位置失败: %w", err)
	}
	position := int64(0)
	if len(rows) > 0 {
		position = int64Of(rows[0]["max_pos"]) + 1
	}
	if err := s.Execute(ctx,
		`INSERT INTO library_shelves (collection_id, sort_key, sort_order, collapsed, position)
		 VALUES (?, ?, ?, 0, ?)`,
		collectionID, sortKey, sortOrder, position); err != nil {
		return model.LibraryHomeShelf{}, fmt.Errorf("添加陈列架失败: %w", err)
	}
	row, err := s.QueryRow(ctx, `SELECT id FROM library_shelves WHERE rowid = last_insert_rowid()`)
	if err != nil || row == nil {
		return model.LibraryHomeShelf{}, fmt.Errorf("读取新陈列架失败: %w", err)
	}
	return s.homeShelfByID(ctx, int64Of(row["id"]))
}

// CreateHomeShelfWithCollection 新建一个收藏库并在首页末尾创建绑定它的陈列架。
func (s *SQLiteService) CreateHomeShelfWithCollection(ctx context.Context, name string) (model.LibraryHomeShelf, error) {
	if s == nil || s.DB == nil {
		return model.LibraryHomeShelf{}, fmt.Errorf("数据库未就绪")
	}
	if err := s.ensureCollectionTables(ctx); err != nil {
		return model.LibraryHomeShelf{}, err
	}
	collection, err := s.CreateCollection(ctx, name)
	if err != nil {
		return model.LibraryHomeShelf{}, err
	}
	shelf, err := s.CreateHomeShelfForCollection(ctx, collection.ID)
	if err != nil {
		return model.LibraryHomeShelf{}, err
	}
	return shelf, nil
}

// UpdateHomeShelf 保存一个首页陈列架的绑定收藏库、排序、折叠与位置。
func (s *SQLiteService) UpdateHomeShelf(ctx context.Context, shelf model.LibraryHomeShelf) error {
	if s == nil || s.DB == nil {
		return fmt.Errorf("数据库未就绪")
	}
	if err := s.ensureCollectionTables(ctx); err != nil {
		return err
	}
	rows, err := s.Query(ctx, `SELECT id FROM library_shelves WHERE id = ?`, shelf.ID)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return fmt.Errorf("陈列架不存在")
	}
	if shelf.CollectionID != 0 {
		existing, err := s.GetCollection(ctx, shelf.CollectionID)
		if err != nil {
			return err
		}
		if existing == nil {
			return fmt.Errorf("绑定的收藏库不存在")
		}
	}
	taken, err := s.shelfBindingTaken(ctx, shelf.CollectionID, shelf.ID)
	if err != nil {
		return err
	}
	if taken {
		return fmt.Errorf("该收藏库已绑定其他陈列架")
	}
	key, order := normalizeCollectionSort(shelf.SortKey, shelf.SortOrder)
	collapsed := 0
	if shelf.Collapsed {
		collapsed = 1
	}
	if err := s.Execute(ctx,
		`UPDATE library_shelves SET collection_id = ?, sort_key = ?, sort_order = ?, collapsed = ?, position = ? WHERE id = ?`,
		shelf.CollectionID, key, order, collapsed, shelf.Position, shelf.ID); err != nil {
		return fmt.Errorf("保存陈列架失败: %w", err)
	}
	return nil
}

// ReorderHomeShelves 按给定 id 顺序重排首页陈列架（position 依次为 0..n-1）。
func (s *SQLiteService) ReorderHomeShelves(ctx context.Context, ids []int64) error {
	if s == nil || s.DB == nil {
		return fmt.Errorf("数据库未就绪")
	}
	if err := s.ensureCollectionTables(ctx); err != nil {
		return err
	}
	return s.Transaction(ctx, func(txCtx context.Context) error {
		for index, id := range ids {
			if err := s.Execute(txCtx,
				`UPDATE library_shelves SET position = ? WHERE id = ?`, index, id); err != nil {
				return fmt.Errorf("保存陈列架顺序失败: %w", err)
			}
		}
		return nil
	})
}

// DeleteHomeShelf 删除一个首页陈列架（保留它绑定的收藏库）。
func (s *SQLiteService) DeleteHomeShelf(ctx context.Context, id int64) error {
	if s == nil || s.DB == nil {
		return fmt.Errorf("数据库未就绪")
	}
	if err := s.ensureCollectionTables(ctx); err != nil {
		return err
	}
	if err := s.Execute(ctx, `DELETE FROM library_shelves WHERE id = ?`, id); err != nil {
		return fmt.Errorf("删除陈列架失败: %w", err)
	}
	return nil
}

// ===== 首页视图设置 =====

// defaultHomeView 返回默认首页视图设置。
func defaultHomeView() model.LibraryHomeView {
	return model.LibraryHomeView{
		DisplayForm:  collectionDisplayGrid,
		SortKey:      collectionSortDefault,
		SortOrder:    collectionSortOrderDefault,
		AllSortKey:   collectionSortDefault,
		AllSortOrder: collectionSortOrderDefault,
	}
}

// GetHomeView 读取首页视图设置（不存在时返回默认值）。
func (s *SQLiteService) GetHomeView(ctx context.Context) (model.LibraryHomeView, error) {
	if s == nil || s.DB == nil {
		return defaultHomeView(), fmt.Errorf("数据库未就绪")
	}
	raw, err := s.GetSetting(ctx, homeViewSettingKey)
	if err != nil {
		return defaultHomeView(), err
	}
	if strings.TrimSpace(raw) == "" {
		return defaultHomeView(), nil
	}
	var view model.LibraryHomeView
	if err := json.Unmarshal([]byte(raw), &view); err != nil {
		return defaultHomeView(), nil
	}
	view.DisplayForm = normalizeCollectionDisplay(view.DisplayForm)
	view.SortKey, view.SortOrder = normalizeCollectionSort(view.SortKey, view.SortOrder)
	view.AllSortKey, view.AllSortOrder = normalizeCollectionSort(view.AllSortKey, view.AllSortOrder)
	return view, nil
}

// SetHomeView 保存首页视图设置。
func (s *SQLiteService) SetHomeView(ctx context.Context, view model.LibraryHomeView) error {
	if s == nil || s.DB == nil {
		return fmt.Errorf("数据库未就绪")
	}
	view.DisplayForm = normalizeCollectionDisplay(view.DisplayForm)
	view.SortKey, view.SortOrder = normalizeCollectionSort(view.SortKey, view.SortOrder)
	view.AllSortKey, view.AllSortOrder = normalizeCollectionSort(view.AllSortKey, view.AllSortOrder)
	blob, err := json.Marshal(view)
	if err != nil {
		return err
	}
	return s.SetSetting(ctx, homeViewSettingKey, string(blob))
}

// int64Of 把查询结果里的整数值转成 int64。
func int64Of(v any) int64 {
	switch value := v.(type) {
	case int:
		return int64(value)
	case int64:
		return value
	case float64:
		return int64(value)
	case string:
		n, _ := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
		return n
	default:
		return 0
	}
}
