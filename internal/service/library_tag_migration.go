// internal/service/library_tag_migration.go
//
// #60 历史数据迁移（2026-12-20）：
//
//	· VNDB 作品：raw_json.tags / raw_json.vndb.tags 的英文标签统一翻成中文并去重；
//	· Steam 作品：raw_json.tags 里过滤掉控制器支持 / Steam 云 / 成就等商店功能标签。
//
// 新入库的作品在抓取阶段就按同一口径处理，这里只处理升级前已经在库里的记录。
package service

import (
	"context"
	"fmt"
	"log"
	"strings"

	"SilverRoom/internal/database"
	getmeta "SilverRoom/internal/service/getMeta"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// ServiceStartup 在数据库服务之后启动（main.go 的注册顺序），此时连接已打开：
// 做一次历史标签迁移（#60）。失败只打日志，不阻断应用启动。
func (s *LibraryService) ServiceStartup(ctx context.Context, options application.ServiceOptions) error {
	if err := s.MigrateLegacyTags(ctx); err != nil {
		log.Printf("迁移历史标签失败（不影响使用）: %v", err)
	}
	return nil
}

// MigrateLegacyTags 迁移历史标签（幂等：没有需要改的就一条 SQL 都不发）。
func (s *LibraryService) MigrateLegacyTags(ctx context.Context) error {
	if s == nil || s.DB == nil {
		return nil
	}
	rows, err := s.DB.ListLibraryWorks(ctx, "")
	if err != nil {
		return err
	}
	changedCount := 0
	for i := range rows {
		row := &rows[i]
		work, ok := workFromRawJSON(row)
		if !ok {
			continue
		}
		changed := false
		switch row.Source {
		case database.SourceVNDB:
			if tags, ok := work["tags"].([]any); ok {
				next := make([]string, 0, len(tags))
				seen := map[string]bool{}
				for _, item := range tags {
					text, ok := item.(string)
					if !ok {
						continue
					}
					zh := getmeta.TranslateVNDBTagName(text)
					key := strings.ToLower(strings.TrimSpace(zh))
					if key == "" || seen[key] {
						continue
					}
					seen[key] = true
					next = append(next, zh)
				}
				if tagsChanged(tags, next) {
					work["tags"] = next
					changed = true
				}
			}
			if vn, ok := work["vndb"].(map[string]any); ok {
				if tags, ok := vn["tags"].([]any); ok {
					tagChanged := false
					for _, item := range tags {
						obj, ok := item.(map[string]any)
						if !ok {
							continue
						}
						name, ok := obj["name"].(string)
						if !ok {
							continue
						}
						zh := getmeta.TranslateVNDBTagName(name)
						if zh != name {
							obj["name"] = zh
							tagChanged = true
						}
					}
					if tagChanged {
						changed = true
					}
				}
			}
		case database.SourceSteam:
			if tags, ok := work["tags"].([]any); ok {
				next := make([]string, 0, len(tags))
				for _, item := range tags {
					text, ok := item.(string)
					if !ok {
						continue
					}
					trimmed := strings.TrimSpace(text)
					if trimmed == "" || getmeta.IsIrrelevantSteamTag(trimmed) {
						continue
					}
					next = append(next, trimmed)
				}
				if tagsChanged(tags, next) {
					work["tags"] = next
					changed = true
				}
			}
		}
		if !changed {
			continue
		}
		if err := s.DB.Execute(ctx,
			`UPDATE library_works SET raw_json = ? WHERE source = ? AND work_id = ?`,
			jsonOf(work), row.Source, row.WorkID); err != nil {
			return fmt.Errorf("迁移作品 %s/%s 标签失败: %w", row.Source, row.WorkID, err)
		}
		changedCount++
	}
	if changedCount > 0 {
		fmt.Printf("历史标签迁移完成：更新 %d 条作品\n", changedCount)
	}
	return nil
}

// tagsChanged 对比旧 []any 与新 []string（长度或任一元素不同即视为改变）。
func tagsChanged(old []any, next []string) bool {
	if len(old) != len(next) {
		return true
	}
	for i := range next {
		if value, ok := old[i].(string); !ok || value != next[i] {
			return true
		}
	}
	return false
}
