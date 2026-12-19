// internal/service/cover_backfill.go
//
// 封面缺失自动补 + 右键手动重试（2026-12-18 用户要求）。
//
// 背景：V10680 入库时文本先写库、封面下载因图床慢超时失败，Store 直接返回错误；
// 之后扫描再看它「元数据完整」就当成已入库，永远不会再补封面 —— 卡片一直显示
// image-off。这里把补封面做成可重复调用的幂等动作：
//   - 库页加载/刷新时自动补一次（只补缺封面的，不动用户手动换过的图）；
//   - 右键「重新获取封面」强制联网取一次元数据再补；
//   - 失败什么都不写，下次进入再试（用户原话「如果因为网络原因没有获取则下次进入从新抓取」）。
//
// 补缺顺序（用户原话「优先使用多数据源尝试补全缺失信息」）：
//   ① 本来源按编号重抓（缓存优先，refresh=true 时联网）；
//   ② 其他已注册来源用作品名匹配 → 抓详情，只补空字段；
//   ③ 拿到的 coverUrl 走各来源原本的封面落盘逻辑（Steam 本机 / 其他来源下载）。
// 实在没有封面 URL 时也不报错：封面显示层会用本地 hero（数据源截图）裁切兜底。
package service

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"SilverRoom/internal/model"
	"SilverRoom/internal/service/getMeta"
)

// CoverBackfillResult 一次补封面的汇总（给前端 toast / 调试用）
type CoverBackfillResult struct {
	Checked int      `json:"checked"` // 检查了几条（缺封面的作品）
	Filled  int      `json:"filled"`  // 成功补到封面的条数
	Skipped int      `json:"skipped"` // 本来就有封面 / 没找到可用封面
	Failed  int      `json:"failed"`  // 出错（网络 / 磁盘）
	Details []string `json:"details,omitempty"`
}

// EnsureWorkImages 给缺封面的作品补封面。
// workID 为空 = 全库扫一遍；force=true = 强制联网重抓元数据（右键「重新获取封面」）。
//
// 幂等：已有本地封面且文件还在的作品直接跳过 —— 用户手动换过的图绝不会被冲掉。
func (s *LibraryService) EnsureWorkImages(ctx context.Context, workID, source string, force bool) (map[string]any, error) {
	if s.DB == nil {
		return nil, fmt.Errorf("数据库未就绪")
	}
	result := &CoverBackfillResult{Details: make([]string, 0)}

	if strings.TrimSpace(workID) != "" {
		src := normalizeWorkSource(source)
		ok, err := s.backfillOne(ctx, src, strings.TrimSpace(workID), force)
		if err != nil {
			result.Failed++
			result.Details = append(result.Details, fmt.Sprintf("%s:%s %v", src, workID, err))
			return result.toMap(), nil // 单条失败不抛给前端（避免右键弹错误框打断）
		}
		result.Checked++
		if ok {
			result.Filled++
		} else {
			result.Skipped++
		}
		return result.toMap(), nil
	}

	works, err := s.DB.ListLibraryWorks(ctx, "")
	if err != nil {
		return nil, fmt.Errorf("读取游戏库失败: %w", err)
	}
	for _, row := range works {
		if err := ctx.Err(); err != nil {
			break
		}
		if coverFileExists(row.CoverAbsPath) {
			continue
		}
		result.Checked++
		itemCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
		ok, ferr := s.backfillOne(itemCtx, row.Source, row.WorkID, force)
		cancel()
		if ferr != nil {
			result.Failed++
			result.Details = append(result.Details, fmt.Sprintf("%s:%s %v", row.Source, row.WorkID, ferr))
			continue
		}
		if ok {
			result.Filled++
		} else {
			result.Skipped++
		}
	}
	return result.toMap(), nil
}

func (r *CoverBackfillResult) toMap() map[string]any {
	return map[string]any{
		"checked": r.Checked,
		"filled":  r.Filled,
		"skipped": r.Skipped,
		"failed":  r.Failed,
		"details": strings.Join(r.Details, "；"),
	}
}

// backfillOne 补一条。返回 true = 这次真的下到了封面。
func (s *LibraryService) backfillOne(ctx context.Context, source, workID string, force bool) (bool, error) {
	row, err := s.DB.FindLibraryWork(ctx, source, workID)
	if err != nil || row == nil {
		return false, err
	}
	if coverFileExists(row.CoverAbsPath) {
		return false, nil // 已有封面（含用户手动换过的外部指针）：绝不覆盖
	}

	work, ok := workFromRawJSON(row)
	if !ok {
		work = map[string]any{
			"id": row.WorkID, "name": row.Name, "coverUrl": row.CoverURL,
		}
	}

	// ① 本来源按编号重抓（force 时联网，否则缓存优先的 Fetch 只读不写库）
	if force || strings.TrimSpace(strOf(work["coverUrl"])) == "" {
		if fetched, ferr := s.ensureMeta().FetchSource(ctx, source, workID); ferr == nil && fetched != nil {
			mergeMissingFields(work, fetched)
		}
	}

	// ② 其他来源用作品名匹配，只补空字段（不覆盖主源已有内容）
	name := strings.TrimSpace(strOf(work["name"]))
	if name != "" && strings.TrimSpace(strOf(work["coverUrl"])) == "" {
		for _, other := range getmeta.SourceIDs() {
			if other == source {
				continue
			}
			matched, merr := s.ensureMeta().MatchSource(ctx, other, name)
			if merr != nil || matched == nil || strings.TrimSpace(matched.ID) == "" {
				continue
			}
			fetched, ferr := s.ensureMeta().FetchSource(ctx, other, matched.ID)
			if ferr != nil || fetched == nil {
				continue
			}
			mergeMissingFields(work, fetched)
			if strings.TrimSpace(strOf(work["coverUrl"])) != "" {
				break
			}
		}
	}

	// ③ 把补到的字段写回 raw_json（Upsert 的 SET 不含 cover_*，不会冲掉封面指针）
	if patch := missingFieldPatch(row, work); len(patch) > 0 {
		_, _ = s.UpdateMeta(ctx, UpdateMetaRequest{WorkID: row.WorkID, Source: source, Fields: patch})
	}

	// ④ 按来源落封面：Steam 从本机 appcache 导入，其他来源下载 coverUrl
	if strings.TrimSpace(strOf(work["coverUrl"])) == "" {
		return false, nil // 没有 URL 不算失败：下次进入还会再试
	}
	if err := s.ensureSourceCover(ctx, source, workID, work); err != nil {
		return false, err
	}
	return coverFileExists(row.CoverAbsPath) || s.hasCoverOnDisk(ctx, source, workID), nil
}

// hasCoverOnDisk 重新读一次库里的封面指针（ensureSourceCover 已经记账）。
func (s *LibraryService) hasCoverOnDisk(ctx context.Context, source, workID string) bool {
	row, err := s.DB.FindLibraryWork(ctx, source, workID)
	return err == nil && row != nil && coverFileExists(row.CoverAbsPath)
}

func coverFileExists(path string) bool {
	path = strings.TrimSpace(path)
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && !info.IsDir() && info.Size() > 0
}

// mergeMissingFields 只把主记录里空着的字段补上（主源优先，用户原话）。
// 与 fillMissingFromSupplements 的口径一致，但这里不写 filledFrom —— 补封面是后台自动动作，
// 编辑页没必要看到这些来源标记。
func mergeMissingFields(dst, src map[string]any) {
	if dst == nil || src == nil {
		return
	}
	for _, field := range fillableFields {
		if !fieldIsEmpty(dst[field]) {
			continue
		}
		if value, has := src[field]; has && !fieldIsEmpty(value) {
			dst[field] = value
		}
	}
}

// missingFieldPatch 对比库里那一行，找出这次新补到的字段（只补不覆盖）。
// 只列库里有对应列、能明确判断「原来为空」的字段 —— raw_json 里的其它新增内容
// 已经在 mergeMissingFields 里就地补进 work，随后由 UpdateMeta 整体写回。
func missingFieldPatch(row *model.LibraryWork, work map[string]any) map[string]any {
	patch := map[string]any{}
	add := func(key, current string) {
		value := strings.TrimSpace(strOf(work[key]))
		if value != "" && strings.TrimSpace(current) == "" {
			patch[key] = value
		}
	}
	add("name", row.Name)
	add("maker", row.Maker)
	add("releaseDate", row.ReleaseDate)
	add("coverUrl", row.CoverURL)
	add("workType", row.WorkType)
	add("series", row.Series)
	return patch
}
