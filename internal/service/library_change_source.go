// internal/service/library_change_source.go
//
// 更换作品的数据源并重新抓取：元数据以新源为准。
// 保留用户数据：游玩记录、评分、短评、手动编辑字段、封面/hero、启动位置与状态。
// 同一条库记录改键，子表（封面记录/游玩统计/用户标签）一并迁移。
// 关联：internal/database/library_repo.go（ChangeLibraryWorkIdentity）。

package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"SilverRoom/internal/applog"
	getmeta "SilverRoom/internal/service/getMeta"
)

// ChangeSourceRequest 是「更换数据源并重新抓取」的入参。
type ChangeSourceRequest struct {
	OldSource string `json:"oldSource"`
	OldWorkID string `json:"oldWorkId"`
	NewSource string `json:"newSource"`
	NewWorkID string `json:"newWorkId"`
}

// ChangeSource 把已入库作品换到新的数据源 / 编号，并用新源重新抓取元数据。
func (s *LibraryService) ChangeSource(ctx context.Context, req ChangeSourceRequest) (map[string]any, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	if s.DB == nil {
		return nil, errors.New("数据库未就绪")
	}
	oldSource := normalizeWorkSource(req.OldSource)
	oldID := strings.ToUpper(strings.TrimSpace(req.OldWorkID))
	if oldID == "" {
		return nil, errors.New("原作品编号为空")
	}
	oldRow, err := s.DB.FindLibraryWork(ctx, oldSource, oldID)
	if err != nil {
		return nil, err
	}
	if oldRow == nil {
		return nil, fmt.Errorf("原作品 %s 不在游戏库中，请先入库", oldID)
	}

	newSource := normalizeWorkSource(req.NewSource)
	adapter, ok := getmeta.GetSource(newSource)
	if !ok {
		return nil, fmt.Errorf("未知数据源: %s", req.NewSource)
	}
	newID := adapter.NormalizeID(strings.TrimSpace(req.NewWorkID))
	if newID == "" {
		return nil, fmt.Errorf("%s 来源的作品编号无效: %s", adapter.Label, req.NewWorkID)
	}
	applog.Info("library", "更换数据源开始: %s/%s -> %s/%s", oldSource, oldID, newSource, newID)
	if newSource == oldSource && strings.EqualFold(newID, oldID) {
		return nil, errors.New("新旧数据源和编号相同；要重新抓取请用动作栏的刷新")
	}
	if target, terr := s.DB.FindLibraryWork(ctx, newSource, newID); terr != nil {
		return nil, terr
	} else if target != nil {
		return nil, fmt.Errorf("目标数据源里已有同一条作品（%s %s），请先删除其中一条再更换", adapter.Label, newID)
	}

	// 抓新源元数据（新源字段以此为准）
	newWork, err := adapter.Fetch(ctx, s.ensureMeta(), newID)
	if err != nil {
		return nil, fmt.Errorf("从新数据源抓取失败: %w", err)
	}
	if !workIsComplete(newWork) {
		return nil, fmt.Errorf("新数据源返回的元数据不完整，已取消更换")
	}
	// 新源同样允许自动补缺（只补空字段）
	s.fillMissingFromAutoSources(ctx, newSource, newID, newWork)

	oldWork, ok := workFromRawJSON(oldRow)
	if !ok {
		oldWork = map[string]any{}
	}
	// 保留用户数据：短评 / userEdited 标记等 userOnlyFields
	for _, key := range userOnlyFields {
		if value, has := oldWork[key]; has && !isEmptyFieldValue(value) {
			newWork[key] = value
		}
	}
	// 保留用户手动编辑过的字段（含用户主动清空的字段）
	editedKeys := stringSetOf(oldWork["userEdited"])
	for key := range editedKeys {
		if key == "id" {
			continue
		}
		if value, has := oldWork[key]; has && !isEmptyFieldValue(value) {
			newWork[key] = value
		} else {
			delete(newWork, key)
		}
		if filled, ok := newWork["filledFrom"].(map[string]any); ok {
			delete(filled, key)
		}
	}
	if value, has := oldWork["userEdited"]; has {
		newWork["userEdited"] = value
	}

	// 写库：库记录改键 + 元数据列换成新值；用户列（封面/hero/monitor_path/launch_mode/
	// play_status/游玩统计/user_rating/created_at/quit 时间）由 SQL 保持原值。
	next := rowFromWork(newSource, newWork)
	if err := s.DB.ChangeLibraryWorkIdentity(ctx, oldSource, oldID, newSource, newID, &next); err != nil {
		return nil, err
	}

	// 旧记录没有本地封面时，顺手把新源的封面补下来（失败不影响更换结果）
	if strings.TrimSpace(oldRow.CoverAbsPath) == "" {
		if cerr := s.ensureSourceCover(ctx, newSource, newID, newWork); cerr != nil {
			fmt.Printf("更换数据源后补封面失败（可稍后重试）: %v\n", cerr)
		}
	}

	if saved, ferr := s.DB.FindLibraryWork(ctx, newSource, newID); ferr == nil && saved != nil {
		applog.Info("library", "更换数据源完成: %s/%s -> %s/%s", oldSource, oldID, newSource, newID)
		return decorate(newWork, saved, false), nil
	}
	applog.Info("library", "更换数据源完成: %s/%s -> %s/%s", oldSource, oldID, newSource, newID)
	return decorate(newWork, nil, false), nil
}
