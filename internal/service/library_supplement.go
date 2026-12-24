// internal/service/library_supplement.go
//
// 多源补缺：主源优先、只补空值，跳过手动编辑过的字段（userEdited）。
// 入库/刷新时按设置的补源顺序自动补（各源并发 + 单源限时）；编辑页手动补全走 ApplySupplement/PreviewSupplement。
// 补上的字段记 raw_json.filledFrom。

package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"SilverRoom/internal/applog"
	"SilverRoom/internal/database"
	getmeta "SilverRoom/internal/service/getMeta"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// sourceExtraFields 返回某个来源的专属附加区块字段（跨源补缺时一并带入主记录 raw_json）：
//   - VNDB：VNDB 本体 / 发行版本 / 角色；
//   - Hikarinagi：本体 / 角色 / 制作人员 / 关联作品 / 开发商 / 发行商。
func sourceExtraFields(source string) []string {
	switch strings.ToLower(strings.TrimSpace(source)) {
	case database.SourceVNDB:
		return []string{"vndb", "vndbReleases", "vndbCharacters"}
	case database.SourceHikarinagi:
		return []string{"hikarinagi", "hikarinagiCharacters", "hikarinagiStaff", "hikarinagiRelations", "hikarinagiDevelopers", "hikarinagiProducers"}
	default:
		return nil
	}
}

// primarySourceHasExtras 判断主源是否自带附加区块（VNDB / Hikarinagi）。
// 这类主源的角色 / 制作信息 / 关联作品只认自己的，不再从其它来源补附加区块。
func primarySourceHasExtras(source string) bool {
	return len(sourceExtraFields(source)) > 0
}

// extraBlockSources 是带附加区块的来源清单，供判定与清理遍历。
var extraBlockSources = []string{database.SourceVNDB, database.SourceHikarinagi}

// workExtraSource 返回主记录当前附加区块来自哪个来源；没有则返回空串。
func workExtraSource(work map[string]any) string {
	for _, source := range extraBlockSources {
		for _, field := range sourceExtraFields(source) {
			if value, has := work[field]; has && !isEmptyFieldValue(value) {
				return source
			}
		}
	}
	return ""
}

// allowSupplementExtras 判断是否允许把补源来源的附加区块写进主记录：
// 主源自带附加区块时不接受其它来源的附加区块；主源没有附加区块时只接受一个补源，
// 已经带有其它来源的附加区块就不再补。
func allowSupplementExtras(primarySource, supSource string, work map[string]any) bool {
	if primarySourceHasExtras(primarySource) {
		return false
	}
	if owner := workExtraSource(work); owner != "" && owner != supSource {
		return false
	}
	return true
}

// supplementFieldsFor 返回主源允许被补上的字段：
// 通用字段 + 主源没有自带附加区块时的各来源附加区块。
func supplementFieldsFor(primarySource string) []string {
	fields := make([]string, 0, len(fillableFields)+len(sourceExtraFields(database.SourceVNDB))+len(sourceExtraFields(database.SourceHikarinagi)))
	fields = append(fields, fillableFields...)
	if !primarySourceHasExtras(primarySource) {
		fields = append(fields, sourceExtraFields(database.SourceVNDB)...)
		fields = append(fields, sourceExtraFields(database.SourceHikarinagi)...)
	}
	return fields
}

// supplementFields 是「自动补缺会尝试填充的全部字段」：
// 通用可补字段 + 各来源的附加区块（VNDB / Hikarinagi）。
func supplementFields() []string {
	fields := make([]string, 0, len(fillableFields)+len(sourceExtraFields(database.SourceVNDB))+len(sourceExtraFields(database.SourceHikarinagi)))
	fields = append(fields, fillableFields...)
	fields = append(fields, sourceExtraFields(database.SourceVNDB)...)
	fields = append(fields, sourceExtraFields(database.SourceHikarinagi)...)
	return fields
}

// filledFromMapOf 复制一份 work["filledFrom"]（字段 → 补源标识）。
func filledFromMapOf(work map[string]any) map[string]any {
	out := map[string]any{}
	if work == nil {
		return out
	}
	if existing, ok := work["filledFrom"].(map[string]any); ok {
		for key, value := range existing {
			out[key] = value
		}
	}
	return out
}

// stringSetOf 把 raw_json 里的字符串数组（[]any / []string）收成集合。
func stringSetOf(value any) map[string]bool {
	out := map[string]bool{}
	switch list := value.(type) {
	case []any:
		for _, item := range list {
			if text, ok := item.(string); ok && strings.TrimSpace(text) != "" {
				out[strings.TrimSpace(text)] = true
			}
		}
	case []string:
		for _, item := range list {
			if strings.TrimSpace(item) != "" {
				out[strings.TrimSpace(item)] = true
			}
		}
	}
	return out
}

// markUserEditedFields 把这次编辑页提交过的字段记进 raw_json.userEdited。
// 清空的字段也记录，换数据源时不会被新源填回。
func markUserEditedFields(work map[string]any, fields map[string]any) {
	if work == nil || len(fields) == 0 {
		return
	}
	edited := stringSetOf(work["userEdited"])
	for key := range fields {
		key = strings.TrimSpace(key)
		if key == "" || key == "id" {
			continue
		}
		edited[key] = true
	}
	if len(edited) == 0 {
		return
	}
	list := make([]string, 0, len(edited))
	for key := range edited {
		list = append(list, key)
	}
	sort.Strings(list)
	work["userEdited"] = list
}

// countMissingSupplementFields 统计主源规则下还没补上的字段数量（用户手动改过的字段不算缺）。
func countMissingSupplementFields(primarySource string, work map[string]any) int {
	if work == nil {
		return 0
	}
	userEdited := stringSetOf(work["userEdited"])
	missing := 0
	for _, field := range supplementFieldsFor(primarySource) {
		if userEdited[field] {
			continue
		}
		if fieldIsEmpty(work[field]) {
			missing++
		}
	}
	return missing
}

// loadSupplementWork 取补缺来源的详情：优先库里的完整 raw_json，没有再联网抓。
func (s *LibraryService) loadSupplementWork(ctx context.Context, source, workID string, adapter *getmeta.SourceAdapter) (map[string]any, error) {
	if s.DB != nil {
		if row, err := s.DB.FindLibraryWork(ctx, source, workID); err == nil && row != nil {
			if stored, ok := workFromRawJSON(row); ok && workIsComplete(stored) {
				return stored, nil
			}
		}
	}
	return adapter.Fetch(ctx, s.ensureMeta(), workID)
}

// supplementPlanItem 是补源计划项：会写入主记录（WillFill=true），或因主记录已有值/用户改过而跳过（带 Reason）。
// 「应用」与「预览」共用同一份计划，保证预览列出的将补字段与实际写入一致。
type supplementPlanItem struct {
	Field    string
	Value    any
	Count    int64 // 仅 webRating 用
	WillFill bool
	Reason   string // userEdited = 用户改过；exists = 主记录已有值
}

// planSupplementWork 按「只补空值、不覆盖主源、跳过 userEdited」生成补源计划。
func planSupplementWork(primarySource, source string, work, supWork map[string]any) []supplementPlanItem {
	plan := make([]supplementPlanItem, 0, 8)
	if work == nil || supWork == nil || source == "" {
		return plan
	}
	userEdited := stringSetOf(work["userEdited"])
	for _, field := range fillableFields {
		value, has := supWork[field]
		if !has || fieldIsEmpty(value) {
			continue
		}
		if userEdited[field] {
			plan = append(plan, supplementPlanItem{Field: field, Value: value, Reason: "userEdited"})
			continue
		}
		if !fieldIsEmpty(work[field]) {
			plan = append(plan, supplementPlanItem{Field: field, Value: value, Reason: "exists"})
			continue
		}
		plan = append(plan, supplementPlanItem{Field: field, Value: value, WillFill: true})
	}

	// 网上评分：主源没有有效评分时，用其他来源的（0–5 制）
	primaryRating, _ := webRatingOf(work)
	rating, count := webRatingOf(supWork)
	if rating > 0 {
		if primaryRating <= 0 {
			plan = append(plan, supplementPlanItem{Field: "webRating", Value: rating, Count: count, WillFill: true})
		} else {
			plan = append(plan, supplementPlanItem{Field: "webRating", Value: rating, Count: count, Reason: "exists"})
		}
	}

	// 附加区块（VNDB / Hikarinagi 的角色、发行、制作人员等）：只认一个来源（只补空）。
	if allowSupplementExtras(primarySource, source, work) {
		if extras := sourceExtraFields(source); len(extras) > 0 {
			for _, field := range extras {
				value, has := supWork[field]
				if !has || value == nil {
					continue
				}
				if list, ok := value.([]any); ok && len(list) == 0 {
					continue
				}
				if userEdited[field] {
					plan = append(plan, supplementPlanItem{Field: field, Value: value, Reason: "userEdited"})
					continue
				}
				if existing, has := work[field]; has && !isEmptyFieldValue(existing) {
					plan = append(plan, supplementPlanItem{Field: field, Value: value, Reason: "exists"})
					continue
				}
				plan = append(plan, supplementPlanItem{Field: field, Value: value, WillFill: true})
			}
		}
	}
	return plan
}

// applySupplementWork 把 supWork 中主记录缺失的字段补进 work（只补空值、跳过用户改过的字段），并记录 filledFrom。
func applySupplementWork(primarySource, source string, work, supWork map[string]any, filled map[string]any) {
	if work == nil || supWork == nil || source == "" {
		return
	}
	for _, item := range planSupplementWork(primarySource, source, work, supWork) {
		if !item.WillFill {
			continue
		}
		if item.Field == "webRating" {
			work["webRating"] = item.Value
			work["webRatingCount"] = item.Count
		} else {
			work[item.Field] = item.Value
		}
		filled[item.Field] = source
	}
}

// 自动补源每来源的限时（搜索 + 详情共用）；超时跳过该来源，不拖住整次操作。
const autoSupplementSourceTimeout = 5 * time.Second

// 后台自动补源整次任务的上限（各源并发 + 限时，通常几秒内结束）。
const autoSupplementBackgroundTimeout = 30 * time.Second

// EventLibraryAutoSupplement 是后台自动补源完成时发给前端的事件名。
const EventLibraryAutoSupplement = "library-auto-supplement"

// AutoSupplementEvent 是 library-auto-supplement 事件的载荷。
type AutoSupplementEvent struct {
	Source string   `json:"source"`
	WorkID string   `json:"workId"`
	Fields []string `json:"fields,omitempty"`
}

// fillMissingFromAutoSources 按设置里启用的补源顺序，自动按名称搜索并补缺。
// 各源并发搜索，每源独立限时；合并阶段按设置顺序处理（先补上的来源优先）。
func (s *LibraryService) fillMissingFromAutoSources(ctx context.Context, primarySource, primaryID string, work map[string]any) {
	if work == nil || s.DB == nil || countMissingSupplementFields(primarySource, work) == 0 {
		return
	}
	settings, err := loadSourceSettings(ctx, s.DB)
	if err != nil || len(settings) == 0 {
		return
	}
	keyword := strings.TrimSpace(strOf(work["name"]))
	if keyword == "" {
		return
	}

	// 先按设置顺序收集要尝试的来源（主源自己跳过）。
	type supplementTask struct {
		src     string
		adapter *getmeta.SourceAdapter
	}
	tasks := make([]supplementTask, 0, len(settings))
	for _, setting := range settings {
		if !setting.Enabled || !setting.Supplement {
			continue
		}
		src := normalizeWorkSource(setting.ID)
		if src == primarySource {
			continue
		}
		adapter, ok := getmeta.GetSource(src)
		if !ok {
			continue
		}
		tasks = append(tasks, supplementTask{src: src, adapter: adapter})
	}
	if len(tasks) == 0 {
		return
	}

	// 各源并发：每源独立限时（搜索 + 详情共用同一个 5s 预算）。
	results := make([]map[string]any, len(tasks))
	var wg sync.WaitGroup
	for i := range tasks {
		wg.Add(1)
		go func(index int, task supplementTask) {
			defer wg.Done()
			sctx, cancel := context.WithTimeout(ctx, autoSupplementSourceTimeout)
			defer cancel()
			taskStart := time.Now()
			defer func() {
				storeLogTiming(fmt.Sprintf("自动补源-%s（并发）", task.src), taskStart)
			}()
			supID := ""
			if s.MatchSourceByName != nil {
				// 测试注入：跳过真实联网搜索，直接用调用方给的候选编号。
				if matched, ok := s.MatchSourceByName(sctx, task.src, keyword); ok {
					supID = task.adapter.NormalizeID(strings.TrimSpace(matched))
				}
			} else {
				match, merr := task.adapter.MatchByName(sctx, s.ensureMeta(), keyword)
				if merr != nil || match == nil {
					return
				}
				supID = task.adapter.NormalizeID(strings.TrimSpace(match.ID))
			}
			if supID == "" {
				return
			}
			if task.src == primarySource && strings.EqualFold(supID, primaryID) {
				return
			}
			supWork, ferr := s.loadSupplementWork(sctx, task.src, supID, task.adapter)
			if ferr != nil || supWork == nil {
				return
			}
			results[index] = supWork
		}(i, tasks[i])
	}
	wg.Wait()

	// 按设置顺序合并结果：先出现的来源先占位，后面只补它还空着的字段。
	filled := filledFromMapOf(work)
	for i, task := range tasks {
		if results[i] == nil {
			continue
		}
		if countMissingSupplementFields(primarySource, work) == 0 {
			break
		}
		applySupplementWork(primarySource, task.src, work, results[i], filled)
	}
	if len(filled) > 0 {
		work["filledFrom"] = filled
	}
	applog.Info("library", "自动补源: source=%s id=%s 字段=%d", primarySource, primaryID, len(filled))
}

// startAutoSupplementBackground 把自动补源放到后台执行（入库不等待）：
// 主源先写库返回；后台补缺后把仍为空的字段写回 raw_json（尊重用户编辑），
// 补到 coverUrl 时下载封面，完成后发 library-auto-supplement 事件。
func (s *LibraryService) startAutoSupplementBackground(source, workID string) {
	if s == nil || s.DB == nil {
		return
	}
	go func() {
		defer func() {
			if r := recover(); r != nil {
				fmt.Printf("后台自动补源 panic（%s|%s）: %v\n", source, workID, r)
			}
		}()
		ctx, cancel := context.WithTimeout(context.Background(), autoSupplementBackgroundTimeout)
		defer cancel()
		row, err := s.DB.FindLibraryWork(ctx, source, workID)
		if err != nil || row == nil {
			return
		}
		work, ok := workFromRawJSON(row)
		if !ok {
			return
		}
		beforeFilled := filledFromMapOf(work)
		beforeCoverURL := strings.TrimSpace(strOf(work["coverUrl"]))
		s.fillMissingFromAutoSources(ctx, source, workID, work)
		afterFilled := filledFromMapOf(work)

		fields := make([]string, 0, 4)
		for field := range afterFilled {
			if _, existed := beforeFilled[field]; !existed {
				fields = append(fields, field)
			}
		}
		if len(fields) == 0 {
			return
		}
		sort.Strings(fields)
		s.persistRefreshFilledFields(ctx, source, workID, work)

		coverURL := strings.TrimSpace(strOf(work["coverUrl"]))
		if strings.TrimSpace(row.CoverAbsPath) == "" && coverURL != "" && coverURL != beforeCoverURL {
			if cerr := s.ensureSourceCover(ctx, source, workID, work); cerr != nil {
				fmt.Printf("后台补源补到封面但下载失败（可稍后重试）: %v\n", cerr)
			}
		}
		emitAutoSupplementEvent(AutoSupplementEvent{Source: source, WorkID: workID, Fields: fields})
	}()
}

// emitAutoSupplementEvent 发后台补源完成事件。application.Get() 在单测环境为 nil，必须判空。
func emitAutoSupplementEvent(payload AutoSupplementEvent) {
	app := application.Get()
	if app == nil || app.Event == nil {
		return
	}
	app.Event.Emit(EventLibraryAutoSupplement, payload)
}

// persistRefreshFilledFields 把「手动刷新时补上的缺失字段」写回已入库记录：
// 只写库里本来就空的字段（不覆盖用户编辑），封面 / 游玩数据等列不受影响。
func (s *LibraryService) persistRefreshFilledFields(ctx context.Context, source, workID string, work map[string]any) {
	if s.DB == nil || work == nil || strings.TrimSpace(workID) == "" {
		return
	}
	row, err := s.DB.FindLibraryWork(ctx, source, workID)
	if err != nil || row == nil {
		return
	}
	stored, ok := workFromRawJSON(row)
	if !ok {
		return
	}
	userEdited := stringSetOf(stored["userEdited"])
	workFilled := filledFromMapOf(work)
	filled := filledFromMapOf(stored)
	changed := false
	for _, field := range supplementFields() {
		if userEdited[field] || !fieldIsEmpty(stored[field]) {
			continue
		}
		value, has := work[field]
		if !has || fieldIsEmpty(value) {
			continue
		}
		stored[field] = value
		if rawSrc, ok := workFilled[field]; ok {
			if src, ok := rawSrc.(string); ok && strings.TrimSpace(src) != "" {
				filled[field] = src
			}
		}
		changed = true
	}
	if !changed {
		return
	}
	if len(filled) > 0 {
		stored["filledFrom"] = filled
	}
	next := rowFromWork(source, stored)
	if err := s.DB.UpsertLibraryWork(ctx, &next); err != nil {
		fmt.Printf("刷新补缺写回失败（不影响展示）: %v\n", err)
	}
}

// CleanupSupplementedExtraBlocks 启动时清理旧版本跨源补入的附加区块：
// 主源自带附加区块（VNDB / Hikarinagi）时，删除 filledFrom 标为其它来源的附加区块字段与对应记录；
// 主源没有附加区块（Steam / DLsite）时保留补源补入的附加区块。重复执行无副作用。
func (s *LibraryService) CleanupSupplementedExtraBlocks(ctx context.Context) {
	if s == nil || s.DB == nil {
		return
	}
	rows, err := s.DB.ListLibraryWorks(ctx, "")
	if err != nil {
		applog.Warn("library", "清理跨源附加区块失败: %v", err)
		return
	}
	cleaned := 0
	for i := range rows {
		row := &rows[i]
		primary := normalizeWorkSource(row.Source)
		if !primarySourceHasExtras(primary) {
			continue
		}
		work, ok := workFromRawJSON(row)
		if !ok {
			continue
		}
		filled := filledFromMapOf(work)
		changed := false
		for _, extraSource := range extraBlockSources {
			if extraSource == primary {
				continue
			}
			for _, field := range sourceExtraFields(extraSource) {
				from, marked := filled[field]
				if !marked {
					continue
				}
				if strings.EqualFold(strings.TrimSpace(strOf(from)), primary) {
					continue
				}
				if _, has := work[field]; !has {
					continue
				}
				delete(work, field)
				delete(filled, field)
				changed = true
			}
		}
		if !changed {
			continue
		}
		if len(filled) > 0 {
			work["filledFrom"] = filled
		} else {
			delete(work, "filledFrom")
		}
		next := rowFromWork(primary, work)
		next.Source = row.Source
		next.WorkID = row.WorkID
		if err := s.DB.UpsertLibraryWork(ctx, &next); err != nil {
			applog.Warn("library", "清理跨源附加区块写回失败: source=%s id=%s err=%v", row.Source, row.WorkID, err)
			continue
		}
		cleaned++
	}
	if cleaned > 0 {
		applog.Info("library", "已清理跨源附加区块: %d 个作品", cleaned)
	}
}

// ApplySupplementRequest 是「编辑页手动选择一个补源候选，应用到当前作品」的入参。
type ApplySupplementRequest struct {
	WorkID           string `json:"workId"`
	Source           string `json:"source"` // 主记录来源，空 = dlsite
	SupplementSource string `json:"supplementSource"`
	SupplementWorkID string `json:"supplementWorkId"`
}

// SupplementPreviewField 是「补源预览」里的一项字段：Value 是候选来源的值，
// Reason 为空表示会补上（在 WillFill 里）；否则说明跳过原因（userEdited / exists）。
type SupplementPreviewField struct {
	Field  string `json:"field"`
	Value  any    `json:"value,omitempty"`
	Count  int64  `json:"count,omitempty"`
	Reason string `json:"reason,omitempty"`
}

// SupplementPreview 是编辑页查看补源候选详情时返回的预览数据：
// Work 为候选完整详情；WillFill 为应用后会写入主记录的字段；Skipped 为不会覆盖的字段（带原因）。
// 只读：不写库、不应用任何字段。
type SupplementPreview struct {
	WorkID           string                   `json:"workId"`
	MainSource       string                   `json:"mainSource"`
	SupplementSource string                   `json:"supplementSource"`
	SupplementWorkID string                   `json:"supplementWorkId"`
	Work             map[string]any           `json:"work"`
	WillFill         []SupplementPreviewField `json:"willFill"`
	Skipped          []SupplementPreviewField `json:"skipped"`
}

// PreviewSupplement 读取补源候选详情并计算「将补上 / 将跳过」的字段清单。
// 校验口径与 ApplySupplement 一致（同源同编号不允许当补源）。
func (s *LibraryService) PreviewSupplement(ctx context.Context, req ApplySupplementRequest) (SupplementPreview, error) {
	preview := SupplementPreview{}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if s.DB == nil {
		return preview, fmt.Errorf("数据库未就绪")
	}
	source := normalizeWorkSource(req.Source)
	workID := strings.ToUpper(strings.TrimSpace(req.WorkID))
	if workID == "" {
		return preview, fmt.Errorf("作品编号为空")
	}
	row, err := s.DB.FindLibraryWork(ctx, source, workID)
	if err != nil {
		return preview, err
	}
	if row == nil {
		return preview, fmt.Errorf("作品 %s 不在游戏库中，请先入库", workID)
	}
	work, ok := workFromRawJSON(row)
	if !ok {
		return preview, fmt.Errorf("作品 %s 的元数据为空，无法预览补全", workID)
	}
	supSrc := normalizeWorkSource(req.SupplementSource)
	supAdapter, ok := getmeta.GetSource(supSrc)
	if !ok {
		return preview, fmt.Errorf("未知的数据源: %s", req.SupplementSource)
	}
	supID := supAdapter.NormalizeID(strings.TrimSpace(req.SupplementWorkID))
	if supID == "" {
		return preview, fmt.Errorf("%s 来源的作品编号无效: %s", supAdapter.Label, req.SupplementWorkID)
	}
	if supSrc == source && strings.EqualFold(supID, workID) {
		return preview, fmt.Errorf("补源不能选择作品自己")
	}
	supWork, err := s.loadSupplementWork(ctx, supSrc, supID, supAdapter)
	if err != nil {
		return preview, fmt.Errorf("读取补源详情失败: %w", err)
	}

	preview.WorkID = workID
	preview.MainSource = source
	preview.SupplementSource = supSrc
	preview.SupplementWorkID = supID
	preview.Work = supWork
	preview.WillFill = make([]SupplementPreviewField, 0)
	preview.Skipped = make([]SupplementPreviewField, 0)
	for _, item := range planSupplementWork(source, supSrc, work, supWork) {
		field := SupplementPreviewField{
			Field:  item.Field,
			Value:  item.Value,
			Count:  item.Count,
			Reason: item.Reason,
		}
		if item.WillFill {
			preview.WillFill = append(preview.WillFill, field)
		} else {
			preview.Skipped = append(preview.Skipped, field)
		}
	}
	return preview, nil
}

// ApplySupplement 把用户选定的候选来源补进已入库作品（只补空字段）。
func (s *LibraryService) ApplySupplement(ctx context.Context, req ApplySupplementRequest) (map[string]any, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if s.DB == nil {
		return nil, fmt.Errorf("数据库未就绪")
	}
	source := normalizeWorkSource(req.Source)
	workID := strings.ToUpper(strings.TrimSpace(req.WorkID))
	if workID == "" {
		return nil, fmt.Errorf("作品编号为空")
	}
	row, err := s.DB.FindLibraryWork(ctx, source, workID)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, fmt.Errorf("作品 %s 不在游戏库中，请先入库", workID)
	}
	work, ok := workFromRawJSON(row)
	if !ok {
		return nil, fmt.Errorf("作品 %s 的元数据为空，无法补全", workID)
	}
	supSrc := normalizeWorkSource(req.SupplementSource)
	supAdapter, ok := getmeta.GetSource(supSrc)
	if !ok {
		return nil, fmt.Errorf("未知的数据源: %s", req.SupplementSource)
	}
	supID := supAdapter.NormalizeID(strings.TrimSpace(req.SupplementWorkID))
	if supID == "" {
		return nil, fmt.Errorf("%s 来源的作品编号无效: %s", supAdapter.Label, req.SupplementWorkID)
	}
	if supSrc == source && strings.EqualFold(supID, workID) {
		return nil, fmt.Errorf("补源不能选择作品自己")
	}
	supWork, err := s.loadSupplementWork(ctx, supSrc, supID, supAdapter)
	if err != nil {
		return nil, fmt.Errorf("读取补源详情失败: %w", err)
	}
	filled := filledFromMapOf(work)
	applySupplementWork(source, supSrc, work, supWork, filled)
	if len(filled) > 0 {
		work["filledFrom"] = filled
	}
	applog.Info("library", "补源: source=%s id=%s supplement=%s/%s 字段=%d", source, workID, supSrc, supID, len(filled))
	next := rowFromWork(source, work)
	if err := s.DB.UpsertLibraryWork(ctx, &next); err != nil {
		return nil, fmt.Errorf("保存补全结果失败: %w", err)
	}
	// 补源可能把 coverUrl 补进主记录而本地还没有封面：按 ensureSourceCover 下载并回读封面指针；
	// 失败不阻断补全结果，库页下次仍会自动补。
	if strings.TrimSpace(row.CoverAbsPath) == "" && strings.TrimSpace(strOf(work["coverUrl"])) != "" {
		if cerr := s.ensureSourceCover(ctx, source, workID, work); cerr != nil {
			fmt.Printf("补源补到封面但下载失败（可稍后重试）: %v\n", cerr)
		}
	}
	if saved, ferr := s.DB.FindLibraryWork(ctx, source, workID); ferr == nil && saved != nil {
		return decorate(work, saved, true), nil
	}
	return decorate(work, row, true), nil
}
