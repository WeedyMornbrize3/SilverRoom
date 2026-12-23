// internal/database/save_repo.go
//
// 存档路径候选（work_save_paths）的持久化层。
//
// 与 library_works 同一套口径：惰性建表在这里由 ensureLibraryTables 统一做，
// 改 source/work_id 时由 ChangeLibraryWorkIdentity 迁移，删作品时由
// DeleteLibraryWork 一起删掉。
//
// 这里只做表 ↔ 结构体的搬运，探测/排序/默认项逻辑在 internal/service/save。

package database

import (
	"SilverRoom/internal/model"
	"context"
	"fmt"
	"strings"
)

// ListSavePaths 列出某个作品的全部存档路径候选（默认项在前，其次按写入顺序）。
func (s *SQLiteService) ListSavePaths(ctx context.Context, source, workID string) ([]model.SavePath, error) {
	if s == nil || s.DB == nil {
		return []model.SavePath{}, nil
	}
	workID = normalizeWorkID(workID)
	if workID == "" {
		return []model.SavePath{}, nil
	}
	if err := s.ensureLibraryTables(ctx); err != nil {
		return nil, err
	}

	rows, err := s.Query(ctx,
		`SELECT id, source, work_id, path, kind, label, is_default, created_at, updated_at
		 FROM work_save_paths WHERE source = ? AND work_id = ?
		 ORDER BY is_default DESC, id ASC`,
		normalizeSource(source), workID)
	if err != nil {
		return nil, fmt.Errorf("查询存档路径失败: %w", err)
	}

	paths := make([]model.SavePath, 0, len(rows))
	for _, row := range rows {
		paths = append(paths, model.SavePath{
			ID:        intOf(row["id"]),
			Source:    textOf(row["source"]),
			WorkID:    textOf(row["work_id"]),
			Path:      textOf(row["path"]),
			Kind:      textOf(row["kind"]),
			Label:     textOf(row["label"]),
			IsDefault: intOf(row["is_default"]) != 0,
			CreatedAt: timeOf(row["created_at"]),
			UpdatedAt: timeOf(row["updated_at"]),
		})
	}
	return paths, nil
}

// UpsertSavePath 写入一条存档路径（已存在时更新 kind/label；is_default 由调用方
// 通过 SetDefaultSavePath 单独控制，避免 upsert 把已有默认标记冲掉）。
func (s *SQLiteService) UpsertSavePath(ctx context.Context, source, workID, path, kind, label string) error {
	if s == nil || s.DB == nil {
		return nil
	}
	workID = normalizeWorkID(workID)
	path = strings.TrimSpace(path)
	if workID == "" || path == "" {
		return fmt.Errorf("存档路径或作品编号为空")
	}
	if err := s.ensureLibraryTables(ctx); err != nil {
		return err
	}
	if err := s.Execute(ctx, `INSERT INTO work_save_paths (source, work_id, path, kind, label)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(source, work_id, path) DO UPDATE SET
			kind = excluded.kind,
			label = excluded.label,
			updated_at = CURRENT_TIMESTAMP`,
		normalizeSource(source), workID, path, kind, label); err != nil {
		return fmt.Errorf("保存存档路径失败: %w", err)
	}
	return nil
}

// DeleteSavePathByID 按主键删一条存档路径记录。
func (s *SQLiteService) DeleteSavePathByID(ctx context.Context, id int64) error {
	if s == nil || s.DB == nil || id <= 0 {
		return nil
	}
	if err := s.ensureLibraryTables(ctx); err != nil {
		return err
	}
	if err := s.Execute(ctx, `DELETE FROM work_save_paths WHERE id = ?`, id); err != nil {
		return fmt.Errorf("删除存档路径失败: %w", err)
	}
	return nil
}

// SetDefaultSavePath 把某个作品的指定路径设为唯一默认项。
func (s *SQLiteService) SetDefaultSavePath(ctx context.Context, source, workID, path string) error {
	if s == nil || s.DB == nil {
		return nil
	}
	workID = normalizeWorkID(workID)
	path = strings.TrimSpace(path)
	source = normalizeSource(source)
	if workID == "" || path == "" {
		return fmt.Errorf("存档路径或作品编号为空")
	}
	if err := s.ensureLibraryTables(ctx); err != nil {
		return err
	}
	return s.Transaction(ctx, func(txCtx context.Context) error {
		if err := s.Execute(txCtx,
			`UPDATE work_save_paths SET is_default = 0, updated_at = CURRENT_TIMESTAMP
			 WHERE source = ? AND work_id = ?`, source, workID); err != nil {
			return fmt.Errorf("清除旧默认存档路径失败: %w", err)
		}
		if err := s.Execute(txCtx,
			`UPDATE work_save_paths SET is_default = 1, updated_at = CURRENT_TIMESTAMP
			 WHERE source = ? AND work_id = ? AND path = ?`, source, workID, path); err != nil {
			return fmt.Errorf("设置默认存档路径失败: %w", err)
		}
		return nil
	})
}
