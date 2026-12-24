// internal/service/library_service.go
//
// 游戏库编排层：缓存优先的读（Fetch）与唯一写库入口（Store）。
// 抓取/解析见 internal/service/getMeta，持久化见 internal/database/library_repo.go。
// Fetch 只读不写库；Store 负责抓文本、下封面并写库。

package service

import (
	"SilverRoom/internal/applog"
	"SilverRoom/internal/database"
	"SilverRoom/internal/model"
	getmeta "SilverRoom/internal/service/getMeta"
	savesvc "SilverRoom/internal/service/save"
	"SilverRoom/internal/service/scan"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// LibraryService 是暴露给前端的游戏库服务。
type LibraryService struct {
	DB   *database.SQLiteService
	Meta *getmeta.MetaApiService
	// MatchSourceByName 可选：按名称匹配补源的测试替身；nil 走各来源 adapter 联网搜索（生产路径恒为 nil）。
	MatchSourceByName func(ctx context.Context, source, keyword string) (string, bool)
}

// FetchWorkRequest 是前端取一个作品的入参。
// WorkID 与 Keyword 二选一（都传时 WorkID 优先）；Refresh=true 跳过缓存。
type FetchWorkRequest struct {
	Keyword string `json:"keyword"`
	WorkID  string `json:"workId"`
	Source  string `json:"source"` // 元数据来源，空 = dlsite
	Refresh bool   `json:"refresh"`
}

// ensureMeta 兜底返回 MetaApiService（未注入时仍可抓取，只是不缓存）。
func (s *LibraryService) ensureMeta() *getmeta.MetaApiService {
	if s.Meta == nil {
		s.Meta = getmeta.NewMetaApiService()
	}
	return s.Meta
}

// ===== 对外方法 =====

// Fetch 取一个作品：缓存优先，只读不写库。
// 能确定编号时先查 library_works（source + work_id），命中且 raw_json 完整直接返回；
// 未命中或 Refresh=true 才联网抓取。返回值额外带 cached / cover* 键，其余字段与 MetaApiService.FetchWork 一致。
func (s *LibraryService) Fetch(ctx context.Context, req FetchWorkRequest) (map[string]any, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	keyword := strings.TrimSpace(req.Keyword)
	workID := strings.TrimSpace(req.WorkID)
	source := normalizeWorkSource(req.Source)
	adapter, ok := getmeta.GetSource(source)
	if !ok {
		return nil, fmt.Errorf("未知数据源: %s", source)
	}

	// 编号归一化（dlsite: RJ… / steam: 纯数字 / vndb: V17）；DLsite 支持从关键词识别编号
	if workID != "" {
		workID = adapter.NormalizeID(workID)
	}
	if source == database.SourceDLsite && workID == "" {
		if id, ok := getmeta.NormalizeDLsiteID(keyword); ok {
			workID = id
		}
	}
	// 非 DLsite 来源必须能确定编号；DLsite 没编号时保留"按名字搜最匹配"的老路径
	if workID == "" && source != database.SourceDLsite {
		return nil, fmt.Errorf("%s 来源需要有效的作品编号（收到 %q）", adapter.Label, req.WorkID)
	}

	// ① 缓存（所有来源共用同一套逻辑）
	if workID != "" && !req.Refresh {
		row, err := s.DB.FindLibraryWork(ctx, source, workID)
		// 查缓存失败退化为无缓存，继续联网抓取。
		if err == nil && row != nil {
			// 只复用完整的 raw_json；旧版空壳当作无缓存，联网重抓（只读不写库）。
			if work, ok := workFromRawJSON(row); ok && workIsComplete(work) {
				// Steam 老记录缺网上评分时按日闸门补抓一次。
				if source == database.SourceSteam && row.WebRating <= 0 {
					backfillSteamWebRating(ctx, s.DB, s.ensureMeta(), workID)
					if saved, ferr := s.DB.FindLibraryWork(ctx, source, workID); ferr == nil && saved != nil {
						row = saved
					}
				}
				// 把 raw_json 里已有的商店评分同步到公共列。
				row = s.syncWebRating(ctx, source, workID, work, row)
				return decorate(work, row, true), nil
			}
			// raw_json 损坏或残缺：当作无缓存，重新抓取。
		}
	}

	// 联网抓取：只返回，不写库（写库只由 Store 执行）。
	var work map[string]any
	if workID == "" {
		// 仅 DLsite：按名称搜索最匹配。
		data, err := s.ensureMeta().FetchWork(ctx, getmeta.WorkRequest{Keyword: keyword, WorkID: workID})
		if err != nil {
			return nil, err
		}
		converted, ok := data.(map[string]any)
		if !ok {
			return nil, errors.New("后端返回了无法识别的作品数据")
		}
		work = converted
	} else {
		fetched, err := adapter.Fetch(ctx, s.ensureMeta(), workID)
		if err != nil {
			return nil, err
		}
		work = fetched
	}

	// Steam：appdetails 没有好评率，刷新时顺手补一次（按日闸门；force=refresh 绕过）
	if source == database.SourceSteam {
		fillSteamWebRating(ctx, s.DB, s.ensureMeta(), workID, work, req.Refresh)
	}

	// 刷新路径也要挂回库记录：封面指针与 monitor_path 决定「入库/启动」按钮和封面显示。
	var row *model.LibraryWork
	if workID != "" {
		row, _ = s.DB.FindLibraryWork(ctx, source, workID)
	}
	keepUserFields(work, row)
	// 手动刷新时自动跨源补缺；已入库的作品把补上的缺失字段写回库。
	if req.Refresh {
		s.fillMissingFromAutoSources(ctx, source, workID, work)
		s.persistRefreshFilledFields(ctx, source, workID, work)
		// 补到 coverUrl 而本地没有封面时，下载封面并回读新的封面指针。
		if row != nil && strings.TrimSpace(row.CoverAbsPath) == "" && strings.TrimSpace(strOf(work["coverUrl"])) != "" {
			if cerr := s.ensureSourceCover(ctx, source, workID, work); cerr == nil {
				if saved, ferr := s.DB.FindLibraryWork(ctx, source, workID); ferr == nil && saved != nil {
					row = saved
				}
			}
		}
	}
	// 刚抓到的网上评分与库中不一致时同步一次。
	row = s.syncWebRating(ctx, source, workID, work, row)
	return decorate(work, row, false), nil
}

// syncWebRating 让库里的网上缓存评分跟上本次抓取结果。
// 库里为 0 或与本次不一致时写入；完全一致或本次没抓到时不发 SQL。
// 只更新 web_rating / web_rating_count 两列；写库失败返回原始行。
func (s *LibraryService) syncWebRating(ctx context.Context, source, workID string, work map[string]any, row *model.LibraryWork) *model.LibraryWork {
	if row == nil {
		return row
	}
	rating, count := webRatingOf(work)
	if rating <= 0 {
		return row
	}
	if math.Abs(row.WebRating-rating) < 1e-6 && row.WebRatingCount == count {
		return row
	}
	if err := s.DB.SetWebRating(ctx, source, workID, rating, count); err != nil {
		return row
	}
	updated := *row
	updated.WebRating = rating
	updated.WebRatingCount = count
	return &updated
}

// keepUserFields 把仅存于库里、抓取拿不到的字段（userOnlyFields）搬回抓取结果。
// 刷新是联网重新解析，网络结果不含短评等用户内容，缺失时从库记录补回。
func keepUserFields(work map[string]any, row *model.LibraryWork) {
	if work == nil || row == nil {
		return
	}
	stored, ok := workFromRawJSON(row)
	if !ok {
		return
	}
	for _, key := range userOnlyFields {
		if value, has := stored[key]; has && !isEmptyFieldValue(value) {
			work[key] = value
		}
	}
}

// userOnlyFields 是只存库、来源站抓不到的字段清单（raw_json 键）。
// 当前含 review（用户短评）与 userEdited（手动编辑标记）。
// 加字段时同步改 frontend/src/components/works/WorkEditorForm.vue 与 WorkMeta。
var userOnlyFields = []string{"review", "userEdited"}

// StoreRequest 是入库的入参：来源、编号与监视程序线索。
// MonitorPath：已知的监视 exe 路径，直接记录；
// GameFolder + GameFolderName：按文件夹找到时入库挑主程序（scan.PickGameExecutable）；
// 都为空：手动搜索且未选程序，位置留空，首次启动时再让用户选择。
type StoreRequest struct {
	WorkID         string `json:"workId"`
	Source         string `json:"source"`         // 空 = dlsite
	MonitorPath    string `json:"monitorPath"`    // 监视 exe 绝对路径（已知时）
	GameFolder     string `json:"gameFolder"`     // 游戏文件夹绝对路径（按文件夹名匹配时）
	GameFolderName string `json:"gameFolderName"` // 文件夹名，用来在多个 exe 里挑主程序
	// Supplements 是扫描时同文件夹匹配到的其他来源：入库时补主记录缺失字段（主源优先、只补空值），失败静默跳过。
	Supplements []StoreSupplement `json:"supplements,omitempty"`
}

// StoreSupplement 是一条"其他来源的匹配结果"，入库时用于补缺字段。
type StoreSupplement struct {
	Source string `json:"source"`
	WorkID string `json:"workId"`
}

// UpdateMetaRequest 是编辑元数据的入参（作品详情页编辑页保存）。
// Fields 的键对应 raw_json 的键；值传空串/空数组表示清掉这一项（raw_json 与公共列一起清）。
// 用 map 传补丁，新增字段无需改绑定。
type UpdateMetaRequest struct {
	WorkID string         `json:"workId"`
	Source string         `json:"source"` // 空 = dlsite
	Fields map[string]any `json:"fields"`
}

// Store 把作品收进游戏库（唯一写库入口）。
// 文本：抓取元数据（库里已有完整 raw_json 时复用）写入 library_works；
// 图片：下载封面到 covers/ 并记录位置。
// 入库前校验编号与名称，缺失或 raw_json 残缺时重新抓取。
// 幂等：已入库且封面存在时直接返回库中记录。
func (s *LibraryService) Store(ctx context.Context, req StoreRequest) (map[string]any, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second) // 要抓文本 + 下图，给足时间
	defer cancel()
	storeStart := time.Now()

	if s.DB == nil {
		return nil, errors.New("数据库未就绪")
	}
	rawID := strings.TrimSpace(req.WorkID)
	if rawID == "" {
		return nil, errors.New("作品编号为空，无法入库")
	}
	source := normalizeWorkSource(req.Source)
	adapter, ok := getmeta.GetSource(source)
	if !ok {
		return nil, fmt.Errorf("未知数据源: %s", source)
	}
	// 编号归一化由来源 adapter 负责（dlsite: 大写 RJ… / steam: 纯数字 / vndb: 大写 V17）
	workID := adapter.NormalizeID(rawID)
	if workID == "" {
		return nil, fmt.Errorf("%s 来源的作品编号无效: %s", adapter.Label, rawID)
	}
	applog.Info("library", "入库开始: source=%s id=%s", source, workID)
	// 入库时就确定要记录的监视程序位置（直接给 exe / 从文件夹里挑 / 留空）
	monitorPath := s.resolveStoreMonitorPath(ctx, req)

	// 库里已有完整文本：不再抓取，只补位置/可选项/封面；残缺 raw_json 走联网重抓。
	if row, err := s.DB.FindLibraryWork(ctx, source, workID); err == nil && row != nil {
		if work, ok := workFromRawJSON(row); ok && workIsComplete(work) {
			// 重新入库时带上扫描到的 exe 路径：顺手把监视程序更新掉
			if perr := s.saveMonitorPath(ctx, source, workID, monitorPath); perr != nil {
				return nil, perr
			}
			if ferr := s.saveGameFolder(ctx, source, workID, req.GameFolder); ferr != nil {
				return nil, ferr
			}
			// Steam 老记录网上评分为 0：按日闸门补抓一次。
			if source == database.SourceSteam && row.WebRating <= 0 {
				backfillSteamWebRating(ctx, s.DB, s.ensureMeta(), workID)
			}
			if strings.TrimSpace(row.CoverAbsPath) == "" {
				// 封面失败不让已入库变成入库失败，留待 EnsureWorkImages 重试。
				if cerr := s.ensureSourceCover(ctx, source, workID, work); cerr != nil {
					fmt.Printf("封面处理失败（元数据已入库，稍后可重试）: %v\n", cerr)
				}
			}
			// 入库后自动探测存档位置；仅当本次带游戏程序/安装目录线索时扫描，saveMissing 供前端提醒用户。
			if storeAddedGameLocation(req) {
				s.applySaveAutoDetect(ctx, source, workID, work)
			}
			saved, ferr := s.DB.FindLibraryWork(ctx, source, workID)
			if ferr == nil && saved != nil {
				return decorate(work, saved, true), nil
			}
			return decorate(work, row, true), nil
		}
	}

	// ② 全新作品：联网抓文本
	fetchStart := time.Now()
	work, err := adapter.Fetch(ctx, s.ensureMeta(), workID)
	if err != nil {
		return nil, err
	}
	storeLogTiming(fmt.Sprintf("元数据抓取 %s|%s", source, workID), fetchStart)
	// 缺少编号/名称为空壳，拒绝入库。
	if !workIsComplete(work) {
		return nil, fmt.Errorf("作品 %s 的元数据不完整（缺少编号或名称），已取消入库", workID)
	}

	// 多源补缺（扫描时同文件夹匹配的其他来源）：主源优先、只补空值。
	s.fillMissingFromSupplements(ctx, source, workID, work, req.Supplements)
	// 自动补源改到后台并发执行：入库立即返回，补上的字段稍后写回并发事件通知前端。

	// 来源专属补全：Steam 好评为空时调用 GetItems 换算 5 星制写入 webRating。
	ratingDay := ""
	if source == database.SourceSteam {
		if rating := fillSteamWebRating(ctx, s.DB, s.ensureMeta(), workID, work, false); rating != nil {
			ratingDay = rating.Day
		}
	}

	row := rowFromWork(source, work)
	row.WorkID = workID
	if ratingDay != "" {
		row.WebRatingCheckedDay = ratingDay
	}
	// 入库失败必须报给用户：这一步就是在"载入数据库"，不能像浏览那样只打日志
	if err := s.DB.UpsertLibraryWork(ctx, &row); err != nil {
		return nil, fmt.Errorf("写入游戏库失败: %w", err)
	}

	// 扫描添加时顺手记录游戏启动位置（放在封面下载之前：封面失败不该连位置一起丢）
	if err := s.saveMonitorPath(ctx, source, workID, monitorPath); err != nil {
		return nil, err
	}
	if err := s.saveGameFolder(ctx, source, workID, req.GameFolder); err != nil {
		return nil, err
	}

	// ③ 封面：Steam 从本机 librarycache 导入；其他来源下载 coverUrl 到 covers/。
	//    （文本已入库，这里失败时前端会提示重试）
	coverStart := time.Now()
	if cerr := s.ensureSourceCover(ctx, source, workID, work); cerr != nil {
		// 文本与位置已入库：封面失败只记日志并返回成功；封面由自动补缺或右键重试补。
		fmt.Printf("封面处理失败（元数据已入库，稍后可重试）: %v\n", cerr)
		applog.Warn("library", "封面处理失败（元数据已入库）: source=%s id=%s err=%v", source, workID, cerr)
	}
	storeLogTiming("封面下载", coverStart)

	// 入库后自动探测存档位置；仅当本次带游戏程序/安装目录线索时扫描。saveMissing=true 时前端提醒用户手动选择。
	if storeAddedGameLocation(req) {
		saveStart := time.Now()
		s.applySaveAutoDetect(ctx, source, workID, work)
		storeLogTiming("存档自动扫描", saveStart)
	}
	storeLogTiming("本次入库合计", storeStart)
	// 后台补源：所有同步步骤完成后异步启动，不占用本次入库的等待时间
	s.startAutoSupplementBackground(source, workID)

	if saved, ferr := s.DB.FindLibraryWork(ctx, source, workID); ferr == nil && saved != nil {
		applog.Info("library", "入库完成: source=%s id=%s name=%s 耗时=%s", source, workID, saved.Name, time.Since(storeStart).Round(time.Millisecond))
		return decorate(work, saved, false), nil
	}
	applog.Info("library", "入库完成: source=%s id=%s 耗时=%s", source, workID, time.Since(storeStart).Round(time.Millisecond))
	return decorate(work, nil, false), nil
}

// storeLogTiming 在 SILVERROOM_STORE_TIMING=1 时打印入库各阶段耗时；默认静默。
func storeLogTiming(label string, start time.Time) {
	if strings.TrimSpace(os.Getenv("SILVERROOM_STORE_TIMING")) == "" {
		return
	}
	fmt.Printf("[store-timing] %s: %s\n", label, time.Since(start).Round(time.Millisecond))
}

// storeAddedGameLocation 判断本次入库是否带游戏位置线索（exe 路径或安装目录）。
func storeAddedGameLocation(req StoreRequest) bool {
	return strings.TrimSpace(req.MonitorPath) != "" || strings.TrimSpace(req.GameFolder) != ""
}

// applySaveAutoDetect 入库后自动探测并落库存档路径（失败不影响入库本身）。
func (s *LibraryService) applySaveAutoDetect(ctx context.Context, source, workID string, work map[string]any) {
	if work == nil || s.DB == nil {
		return
	}
	dctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	found, err := savesvc.AutoDetectForWork(dctx, s.DB, source, workID)
	if err != nil {
		// 探测失败当作"没找到"提醒用户手动选择，但不让入库失败。
		work["saveMissing"] = true
		return
	}
	work["saveMissing"] = !found
}

// fillableFields 是允许从其他来源补缺的通用字段（主源优先、只补空值）。
// id / sourceUrl 与各来源原始数据块（steam / vndb 等）保持主源，不参与补缺。
var fillableFields = []string{
	"name", "maker", "makerId", "series", "seriesId", "workType", "ageRating",
	"releaseDate", "price", "currency", "coverUrl", "summary",
	"tags", "previewImages", "outline",
}

// fillMissingFromSupplements 用其他来源的匹配结果补齐主记录缺失字段。
// 主源已有值不动；空串/空数组/0 视为缺失；补上的字段记入 raw_json.filledFrom；
// 补缺来源优先读库中完整 raw_json，没有再联网；任一来源失败静默跳过。
func (s *LibraryService) fillMissingFromSupplements(ctx context.Context, primarySource, primaryID string, work map[string]any, supplements []StoreSupplement) {
	if work == nil || len(supplements) == 0 {
		return
	}
	filled := map[string]any{}
	if existing, ok := work["filledFrom"].(map[string]any); ok {
		for k, v := range existing {
			filled[k] = v
		}
	}
	for _, sup := range supplements {
		src := normalizeWorkSource(sup.Source)
		adapter, ok := getmeta.GetSource(src)
		if !ok {
			continue
		}
		supID := adapter.NormalizeID(strings.TrimSpace(sup.WorkID))
		if supID == "" {
			continue
		}
		if src == primarySource && strings.EqualFold(supID, primaryID) {
			continue
		}
		// 补缺来源：优先读库中完整 raw_json，没有再联网。
		var supWork map[string]any
		if row, err := s.DB.FindLibraryWork(ctx, src, supID); err == nil && row != nil {
			if stored, ok := workFromRawJSON(row); ok && workIsComplete(stored) {
				supWork = stored
			}
		}
		if supWork == nil {
			fetched, err := adapter.Fetch(ctx, s.ensureMeta(), supID)
			if err != nil || fetched == nil {
				continue
			}
			supWork = fetched
		}
		for _, field := range fillableFields {
			if !fieldIsEmpty(work[field]) {
				continue
			}
			value, has := supWork[field]
			if !has || fieldIsEmpty(value) {
				continue
			}
			work[field] = value
			filled[field] = src
		}
		// 网上评分：主源没有有效评分时，用其他来源的（0–5 制）
		if primaryRating, _ := webRatingOf(work); primaryRating <= 0 {
			if rating, count := webRatingOf(supWork); rating > 0 {
				work["webRating"] = rating
				work["webRatingCount"] = count
				filled["webRating"] = src
			}
		}
		// 附加区块（VNDB / Hikarinagi 的角色、发行、制作人员等）：
		// 只认一个来源：主源自带附加区块时不接受其它来源；主源没有附加区块时只接受一个补源。
		if allowSupplementExtras(primarySource, src, work) {
			if extras := sourceExtraFields(src); len(extras) > 0 {
				for _, field := range extras {
					if existing, has := work[field]; has && !isEmptyFieldValue(existing) {
						continue
					}
					value, has := supWork[field]
					if !has || value == nil {
						continue
					}
					if existing, ok := value.([]any); ok && len(existing) == 0 {
						continue
					}
					work[field] = value
					filled[field] = src
				}
			}
		}
	}
	if len(filled) > 0 {
		work["filledFrom"] = filled
	}
}

// fieldIsEmpty 判断一个字段是否算"缺失"：空串 / 空数组 / nil / 数值 0。
func fieldIsEmpty(v any) bool {
	if isEmptyFieldValue(v) {
		return true
	}
	switch value := v.(type) {
	case float64:
		return value == 0
	case float32:
		return value == 0
	case int:
		return value == 0
	case int64:
		return value == 0
	}
	return false
}

// ensureSourceCover 按来源把封面落盘（入库/复用两条路径共用）：
//   - Steam：从本机 appcache\librarycache 导入（找不到就不使用图像，不算错误）；
//   - 其他来源：用元数据里的 coverUrl 下载并记账（空 URL 直接跳过）。
func (s *LibraryService) ensureSourceCover(ctx context.Context, source, workID string, work map[string]any) error {
	if source == database.SourceSteam {
		_, err := s.importSteamCover(ctx, workID)
		return err
	}
	coverURL := strOf(work["coverUrl"])
	if coverURL == "" {
		return nil
	}
	_, err := s.ensureMeta().DownloadCoverForSource(ctx, source, workID, coverURL)
	return err
}

// ===== Steam 好评率：按本地自然日缓存 + 节流 =====
//
// 规则：同一本地自然日内成功查到一次后不再查询；查到的分数与日期同时落库。
// 显式刷新（refresh=true）绕过闸门；查询失败或没有评测时不写库，保留旧分数。
// 闸门逻辑集中在 fetchSteamRatingGated，所有调用点统一经过它。

// steamReviewFetcher 是「查询好评率」的函数类型，生产环境为 MetaApiService.FetchSteamReviewSummary；
// 抽成函数类型便于测试闸门与写库逻辑。
type steamReviewFetcher func(ctx context.Context, appID string) (percent int, count int64, ok bool)

// steamRatingResult 是一次「过闸门、且真的查到了」的好评率。
type steamRatingResult struct {
	Rating float64 // 换算成 5 星制（percent / 20，与前端 ratingStars 的 Steam 口径一致）
	Count  int64
	Day    string // 这次成功的本地自然日（已经写进库；返回给入库路径是为了随新行一起落）
}

// steamRatingLocation 是判断自然日用的时区；取不到 Asia/Shanghai 时退回进程本地时区。
var steamRatingLocation = func() *time.Location {
	if loc, err := time.LoadLocation("Asia/Shanghai"); err == nil {
		return loc
	}
	return time.Local
}()

// localDay 把时间点转成本地自然日的日期文本（YYYY-MM-DD，与 work_play_time.day 同一口径）。
func localDay(at time.Time) string {
	return at.In(steamRatingLocation).Format("2006-01-02")
}

// shouldQuerySteamRating 判断今天是否还要查询好评率。
// lastDay 为上次成功日期；hasRating 表示库里是否有分数。
// 仅当上次成功在今天且已有分数才跳过；today 为空时放行。
func shouldQuerySteamRating(lastDay, today string, hasRating bool) bool {
	today = strings.TrimSpace(today)
	if today == "" {
		return true
	}
	if !hasRating {
		return true
	}
	return strings.TrimSpace(lastDay) != today
}

// persistSteamRating 把本次查到的分数与今天的日期一次性落库。
// 写库失败只忽略错误，本次结果仍返回给调用方。
func persistSteamRating(ctx context.Context, db *database.SQLiteService, appID string, result steamRatingResult) {
	if db == nil {
		return
	}
	_ = db.SaveWebRating(ctx, database.SourceSteam, appID, result.Rating, result.Count, result.Day)
}

// fetchSteamRatingGated 是查询 Steam 好评率的唯一入口，统一处理自然日闸门。
// force=true 跳过闸门；先读库状态，再联网，成功后分数与日期一起落库；
// 查询失败或无评测时不写库并保留旧分数；db 为 nil 时不做节流。
func fetchSteamRatingGated(ctx context.Context, db *database.SQLiteService, appID string, force bool, fetch steamReviewFetcher) (steamRatingResult, bool) {
	if fetch == nil {
		return steamRatingResult{}, false
	}
	appID = getmeta.NormalizeSteamAppID(appID)
	if appID == "" {
		return steamRatingResult{}, false
	}
	day := localDay(time.Now())
	if db != nil && !force {
		stored, count, lastDay, err := db.GetWebRatingState(ctx, database.SourceSteam, appID)
		// 读状态失败时按「没查过」处理：宁可能多查一次，也不要因为一次读库失败
		// 把当天的刷新永久堵住。
		hasRating := err == nil && stored > 0
		if err == nil && !shouldQuerySteamRating(lastDay, day, hasRating) {
			return steamRatingResult{}, false
		}
		// 库里其实已经有今天的分（强刷路径也可能走到这里）：不必再发请求，直接回报
		// 库里那份 —— 调用方要的是"今天的分是多少"，不是"今天查过几次"。
		if force && err == nil && hasRating && strings.TrimSpace(lastDay) == day {
			return steamRatingResult{Rating: stored, Count: count, Day: day}, true
		}
	}
	percent, count, ok := fetch(ctx, appID)
	if !ok || percent <= 0 {
		return steamRatingResult{}, false
	}
	result := steamRatingResult{Rating: float64(percent) / 20, Count: count, Day: day}
	persistSteamRating(ctx, db, appID, result)
	return result, true
}

// fillSteamWebRating 给一份刚抓到的 Steam 元数据补上网上缓存评分。
// appdetails 没有好评率，需额外查询 GetItems 的 reviews.summary_filtered，按 percent / 20 换算 5 星制。
// 拿不到（失败/无评测/今天已查过且有分）时不写 work；返回值非 nil 时调用方可用 Day 一起入库。
func fillSteamWebRating(ctx context.Context, db *database.SQLiteService, meta *getmeta.MetaApiService, appID string, work map[string]any, force bool) *steamRatingResult {
	if meta == nil || work == nil {
		return nil
	}
	result, ok := fetchSteamRatingGated(ctx, db, appID, force, meta.FetchSteamReviewSummary)
	if !ok {
		return nil
	}
	work["webRating"] = result.Rating
	work["webRatingCount"] = result.Count
	return &result
}

// backfillSteamWebRating 给已在库且 web_rating <= 0 的 Steam 老记录补一次评分。
// 失败静默；闸门内部直接落库。
func backfillSteamWebRating(ctx context.Context, db *database.SQLiteService, meta *getmeta.MetaApiService, appID string) {
	if meta == nil || db == nil {
		return
	}
	_, _ = fetchSteamRatingGated(ctx, db, appID, false, meta.FetchSteamReviewSummary)
}

// importSteamCover 把 Steam 缓存的封面复制进 covers/ 并记账，返回源文件路径；找不到返回空串。
func (s *LibraryService) importSteamCover(ctx context.Context, appID string) (string, error) {
	image, err := scan.SteamCoverImage(ctx, appID)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(image) == "" {
		return "", nil
	}
	if _, ierr := s.ensureMeta().ImportCoverFile(ctx, database.SourceSteam, appID, image); ierr != nil {
		return "", fmt.Errorf("元数据已入库，但导入 Steam 封面失败: %w", ierr)
	}
	return image, nil
}

// normalizeWorkSource 统一来源标识：空值一律当 dlsite（与 database 的口径一致）。
func normalizeWorkSource(source string) string {
	s := strings.ToLower(strings.TrimSpace(source))
	if s == "" {
		return database.SourceDLsite
	}
	return s
}

// List 列出游戏库里所有作品（最近入库的在前）。source 传空串 = 所有来源。
func (s *LibraryService) List(ctx context.Context, source string) ([]model.LibraryWork, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	if s.DB == nil {
		return []model.LibraryWork{}, nil
	}
	return s.DB.ListLibraryWorks(ctx, source)
}

// Remove 从游戏库删除一条作品，并删除 covers/ 中入库时保存的封面图片。
// 先删文件再删库记录：文件删除失败时保留记录便于重试；
// 按 library_cover_files 记录逐个删除（可能有多张重名 -2/-3 封面）。
func (s *LibraryService) Remove(ctx context.Context, workID, source string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if s.DB == nil {
		return errors.New("数据库未就绪")
	}
	workID = strings.TrimSpace(workID)
	if workID == "" {
		return errors.New("作品编号为空")
	}
	if strings.TrimSpace(source) == "" {
		source = database.SourceDLsite
	}

	covers, err := s.DB.ListCoverFiles(ctx, source, workID)
	if err != nil {
		return fmt.Errorf("读取封面记录失败: %w", err)
	}
	row, ferr := s.DB.FindLibraryWork(ctx, source, workID)
	if ferr != nil {
		return ferr
	}

	// 作品表里的 cover_abs_path 可能指向一条没有下载记录的旧文件，也一并删；
	// 路径去重（Windows 大小写不敏感）。
	paths := make([]string, 0, len(covers)+1)
	seen := make(map[string]struct{}, len(covers)+1)
	addPath := func(path string) {
		path = strings.TrimSpace(path)
		if path == "" {
			return
		}
		key := strings.ToLower(path)
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		paths = append(paths, path)
	}
	for _, cover := range covers {
		addPath(cover.AbsPath)
	}
	if row != nil {
		addPath(row.CoverAbsPath)
	}

	for _, path := range paths {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("删除封面图片 %s 失败: %w", path, err)
		}
	}
	// 裁剪留下的封面 .orig 备份也随作品删除一并清掉
	removeWorkImageBackups(s.ensureMeta().CoversDir(), imageKindCover, source, workID)
	// hero 原图是可再生成的缓存，删不掉也不该阻止移除作品
	s.removeHeroCache(workID, source)
	if err := s.DB.DeleteLibraryWork(ctx, source, workID); err != nil {
		applog.Warn("library", "删除作品失败: source=%s id=%s err=%v", source, workID, err)
		return err
	}
	applog.Info("library", "已删除作品: source=%s id=%s", source, workID)
	return nil
}

// ===== 作品标签 =====
// 标签统一为一份列表：抓取来的 tags 与用户添加的标签一起整理，保存后整份写入 work_tags 并标记已改写；
// 重新抓取不会覆盖已保存的标签。归属按「来源 + 编号」，未入库作品也可整理。

// maxUserTagLength 是单个标签的长度上限（按字符数，不是字节）。
const maxUserTagLength = 32

// maxUserTagCount 是一次保存的标签条数上限（抓取来的标签本身 ≤64，留出追加空间）。
const maxUserTagCount = 128

// normalizeUserTag 标签清洗：去掉首尾空白，中间连续空白压成一个空格。
func normalizeUserTag(raw string) string {
	return strings.Join(strings.Fields(raw), " ")
}

// normalizeTagSet 清洗用户提交的整份标签列表：逐条 normalize、丢空值、按首次出现去重。
// 太长/太多直接报错而不是静默截断 —— 用户能看见是哪一条出了问题，改完再保存。
func normalizeTagSet(raw []string) ([]string, error) {
	out := make([]string, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for _, item := range raw {
		tag := normalizeUserTag(item)
		if tag == "" {
			continue
		}
		if utf8.RuneCountInString(tag) > maxUserTagLength {
			return nil, fmt.Errorf("标签「%s」超过 %d 个字符", tag, maxUserTagLength)
		}
		if _, dup := seen[tag]; dup {
			continue
		}
		seen[tag] = struct{}{}
		out = append(out, tag)
	}
	if len(out) > maxUserTagCount {
		return nil, fmt.Errorf("标签最多 %d 个", maxUserTagCount)
	}
	return out, nil
}

// GetTags 读一个作品的标签集合。
//
//   - Edited=true：用户保存过整份列表，Tags 就是他定的那一份（work_tags 里的全部）；
//   - Edited=false：还没整理过，Tags 里只有旧版本逐条加过的标签（可能为空），
//     前端要再与抓取来的 tags 合并成初始列表。
func (s *LibraryService) GetTags(ctx context.Context, workID, source string) (model.TagSet, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	if s.DB == nil {
		return model.TagSet{Tags: []string{}}, nil
	}
	workID = strings.TrimSpace(workID)
	if workID == "" {
		return model.TagSet{}, errors.New("作品编号为空")
	}
	edited, err := s.DB.WorkTagsEdited(ctx, source, workID)
	if err != nil {
		return model.TagSet{}, err
	}
	tags, err := s.DB.ListWorkTags(ctx, source, workID)
	if err != nil {
		return model.TagSet{}, err
	}
	if tags == nil {
		tags = []string{}
	}
	return model.TagSet{Tags: tags, Edited: edited}, nil
}

// SetTags 用整份列表覆盖保存这个作品的标签（用户点「保存」时才调用）。
// 返回保存后的集合（已清洗、已去重），前端据此更新"已保存"基准。
func (s *LibraryService) SetTags(ctx context.Context, workID, source string, tags []string) (model.TagSet, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if s.DB == nil {
		return model.TagSet{}, errors.New("数据库未就绪")
	}
	workID = strings.TrimSpace(workID)
	if workID == "" {
		return model.TagSet{}, errors.New("作品编号为空")
	}
	cleaned, err := normalizeTagSet(tags)
	if err != nil {
		return model.TagSet{}, err
	}
	if err := s.DB.SaveWorkTags(ctx, source, workID, cleaned); err != nil {
		return model.TagSet{}, err
	}
	return model.TagSet{Tags: cleaned, Edited: true}, nil
}

// SetPlayStatus 修改作品的游玩状态。
// 五个状态固定为想玩/在玩/玩过/搁置/弃坑，默认想玩，没有未标记状态。
// 状态独立于标签；只手动设置，启动游戏/累计时长不会自动改。仅对已入库作品有效。
// 返回归一化后的状态；非法值落到想玩。
func (s *LibraryService) SetPlayStatus(ctx context.Context, workID, source, status string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	if s.DB == nil {
		return "", errors.New("数据库未就绪")
	}
	workID = strings.TrimSpace(workID)
	if workID == "" {
		return "", errors.New("作品编号为空")
	}
	return s.DB.SetPlayStatus(ctx, source, workID, status)
}

// SetUserRating 写作品的自定义评价。
// 只更新 user_rating：0 表示清空，0.5 一档、最多 5 星；与网上缓存评分 web_rating 互不影响。
// 仅对已入库作品有效。
func (s *LibraryService) SetUserRating(ctx context.Context, workID, source string, rating float64) (float64, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	if s.DB == nil {
		return 0, errors.New("数据库未就绪")
	}
	workID = strings.TrimSpace(workID)
	if workID == "" {
		return 0, errors.New("作品编号为空")
	}
	return s.DB.SetUserRating(ctx, normalizeWorkSource(source), workID, rating)
}

// UpdateMeta 保存用户对作品元数据的修改（作品详情页编辑页保存）。
// 语义为补丁：只改 Fields 中出现的键；空串/空数组表示清掉这一项；编号不可改，名称不可清空。
// 仅更新已入库作品；写入复用 UpsertLibraryWork，不覆盖 cover_* / monitor_path / launch_mode。
func (s *LibraryService) UpdateMeta(ctx context.Context, req UpdateMetaRequest) (map[string]any, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	if s.DB == nil {
		return nil, errors.New("数据库未就绪")
	}
	workID := strings.ToUpper(strings.TrimSpace(req.WorkID))
	if workID == "" {
		return nil, errors.New("作品编号为空，无法保存")
	}
	source := normalizeWorkSource(req.Source)

	row, err := s.DB.FindLibraryWork(ctx, source, workID)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, fmt.Errorf("作品 %s 不在游戏库中，请先入库再编辑", workID)
	}

	work, ok := workFromRawJSON(row)
	if !ok {
		// raw_json 坏了/为空：从库里那几列重建一份底稿，别让一次编辑把记录写丢
		work = map[string]any{
			"id": workID, "name": row.Name, "maker": row.Maker, "makerId": row.MakerID,
			"series": row.Series, "seriesId": row.SeriesID, "workType": row.WorkType,
			"ageRating": row.AgeRating, "releaseDate": row.ReleaseDate,
			"coverUrl": row.CoverURL, "sourceUrl": row.SourceURL,
		}
	}
	// 编号是定位键，库里已有记录的编号不允许被前端改掉
	work["id"] = workID

	for key, value := range req.Fields {
		key = strings.TrimSpace(key)
		if key == "" || key == "id" {
			continue
		}
		if isEmptyFieldValue(value) {
			delete(work, key)
			continue
		}
		work[key] = value
	}
	// 记录手动编辑过的字段：换数据源时保留，补缺时不再回填。
	markUserEditedFields(work, req.Fields)
	if strings.TrimSpace(strOf(work["name"])) == "" {
		return nil, errors.New("作品名称不能为空")
	}
	// 编辑不等于重新抓取：抓取时间保持不变（raw 里一般已有，缺了用库里的补回）
	if _, has := work["fetchedAt"]; !has && row.FetchedAt != "" {
		work["fetchedAt"] = row.FetchedAt
	}

	next := rowFromWork(source, work)
	// 用户在编辑页**主动清空**评分/评价数时，库里的网上缓存评分也要一起清掉。
	// UpsertLibraryWork 的 CASE 是「只有抓到了新值（>0）才覆盖」，本意是防解析退化冲掉旧值；
	// 但手动清空是显式意图，不该被那条规则保住。
	if isFieldCleared(req.Fields, "rating") && isFieldCleared(req.Fields, "ratingCount") {
		next.WebRating = 0
		next.WebRatingCount = 0
	}
	if err := s.DB.UpsertLibraryWork(ctx, &next); err != nil {
		return nil, fmt.Errorf("保存作品元数据失败: %w", err)
	}
	// 上面两个字段被清空时 Upsert 会保旧值：显式写一次 0 才算真的清掉
	if isFieldCleared(req.Fields, "rating") && isFieldCleared(req.Fields, "ratingCount") {
		if werr := s.DB.SetWebRating(ctx, source, workID, 0, 0); werr != nil {
			return nil, fmt.Errorf("清空网上评分失败: %w", werr)
		}
	}

	// 重新读一行再挂缓存信息：updatedAt 是数据库写的，不能沿用编辑前的 row
	if saved, ferr := s.DB.FindLibraryWork(ctx, source, workID); ferr == nil && saved != nil {
		return decorate(work, saved, true), nil
	}
	return decorate(work, nil, true), nil
}

// isFieldCleared 判断这次补丁是否**显式**把某个字段清空了
// （键存在、且值为空串/空数组 —— 与 UpdateMeta 的「清空」语义一致）。
// 与「键根本没出现」区分开：后者是"没动这一项"。
func isFieldCleared(fields map[string]any, key string) bool {
	value, has := fields[key]
	return has && isEmptyFieldValue(value)
}

// isEmptyFieldValue 判断补丁里的值是否表示「清空这一项」：
// 空串、空数组、null 都算（前端把清空的输入框/清空的标签列表传成这些值）。
func isEmptyFieldValue(v any) bool {
	switch value := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(value) == ""
	case []any:
		return len(value) == 0
	case []string:
		return len(value) == 0
	}
	return false
}

// CoverDataURL 把库中记录的本地封面读成 data URL 给 <img> 显示。
// 文件不存在时返回空串（表示没有缓存封面，不是错误）。
func (s *LibraryService) CoverDataURL(ctx context.Context, workID, source string) (string, error) {
	if s.DB == nil {
		return "", nil
	}
	if strings.TrimSpace(source) == "" {
		source = database.SourceDLsite
	}
	row, err := s.DB.FindLibraryWork(ctx, source, workID)
	if err != nil || row == nil {
		return "", nil
	}

	data, err := os.ReadFile(strings.TrimSpace(row.CoverAbsPath))
	if err != nil || len(data) == 0 {
		// 本地封面缺失时用本地 hero 居中裁成 2:3 顶上；真封面补下来后自动切回。
		if fallback := s.heroCoverDataURL(source, workID); fallback != "" {
			return fallback, nil
		}
		return "", nil
	}

	mime := mimeBySuffix(row.CoverSuffix)
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}

// SteamHeroImage 读取本机 Steam 客户端缓存的 hero 背景图并转成 data URL。
// 找不到时返回空串 + nil，由前端回落到商店接口预览图；扫描规则见 internal/service/scan。
// 详情页 hero 图由 HeroImage（internal/service/hero_image.go）统一解析缓存，此方法保留给旧调用。
func (s *LibraryService) SteamHeroImage(ctx context.Context, appID string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	image, err := scan.SteamHeroImage(ctx, getmeta.NormalizeSteamAppID(appID))
	if err != nil || strings.TrimSpace(image) == "" {
		return "", err
	}
	data, err := os.ReadFile(image)
	if err != nil || len(data) == 0 {
		return "", nil
	}
	mime := mimeBySuffix(filepath.Ext(image))
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}

// ===== 内部实现 =====

// resolveStoreMonitorPath 决定本次入库记录的监视程序位置。
// 1) 直接给了 exe → 用它；
// 2) 只给了游戏文件夹 → 递归挑主程序（最多 4 层；Game.exe 优先，按与文件夹名匹配度）；
// 3) Steam 源未给文件夹 → 按 appid 找安装目录再走第 2 步；
// 4) 都找不到 → 空串，前端提醒用户手动选择；挑不到不阻断入库。
func (s *LibraryService) resolveStoreMonitorPath(ctx context.Context, req StoreRequest) string {
	if path := strings.TrimSpace(req.MonitorPath); path != "" {
		return path
	}
	folder := strings.TrimSpace(req.GameFolder)
	folderName := strings.TrimSpace(req.GameFolderName)
	source := normalizeWorkSource(req.Source)
	if folder == "" && source == database.SourceSteam {
		folder = s.resolveSteamFolderForStore(ctx, strings.TrimSpace(req.WorkID))
		if folder != "" {
			folderName = filepath.Base(folder)
		}
	}
	if folder == "" {
		return ""
	}
	picked, err := scan.PickGameExecutable(ctx, folder, folderName)
	if err != nil {
		return ""
	}
	return picked
}

// resolveSteamFolderForStore 按 appid 找本机 Steam 游戏安装目录（入库时补监控对象用）。
// 先读 appmanifest 的 installdir；读不到再用 Steam 商店英文名去 common 下匹配文件夹名。
// 任何一步失败都返回空串（不影响入库）。
func (s *LibraryService) resolveSteamFolderForStore(ctx context.Context, appID string) string {
	appID = strings.TrimSpace(appID)
	if appID == "" {
		return ""
	}
	if folder, ok := scan.ResolveSteamAppFolder(appID); ok {
		return folder
	}
	if s.Meta != nil {
		if englishName, err := s.Meta.FetchSteamEnglishName(ctx, appID); err == nil {
			if folder, ok := scan.FindSteamCommonFolderByName(englishName); ok {
				return folder
			}
		}
	}
	return ""
}

// saveMonitorPath 记录作品在本机的监视程序位置。
// 空路径不覆盖库里已有位置；路径统一为绝对路径后落库。
func (s *LibraryService) saveMonitorPath(ctx context.Context, source, workID, raw string) error {
	path := strings.TrimSpace(raw)
	if path == "" {
		return nil
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = filepath.Clean(abs)
	}
	if err := s.DB.SetMonitorPath(ctx, source, workID, path); err != nil {
		return fmt.Errorf("元数据已入库，但记录监视程序失败: %w", err)
	}
	return nil
}

// saveGameFolder 记录作品的游戏安装目录（扫描添加或存档管理选择的目录）。
// 空值不覆盖已有记录；目录不存在时不写入。
func (s *LibraryService) saveGameFolder(ctx context.Context, source, workID, raw string) error {
	folder := strings.TrimSpace(raw)
	if folder == "" {
		return nil
	}
	if abs, err := filepath.Abs(folder); err == nil {
		folder = filepath.Clean(abs)
	}
	if info, err := os.Stat(folder); err != nil || !info.IsDir() {
		return nil
	}
	if err := s.DB.SetGameFolder(ctx, source, workID, folder); err != nil {
		return fmt.Errorf("元数据已入库，但记录游戏安装目录失败: %w", err)
	}
	return nil
}

// decorate 把缓存信息挂到作品 map 上（不另造返回结构体，保持与 metaApi 返回形状一致）。
func decorate(work map[string]any, row *model.LibraryWork, cached bool) map[string]any {
	work["cached"] = cached
	if row == nil {
		return work
	}
	work["workId"] = row.WorkID
	work["libraryCreatedAt"] = row.CreatedAt
	work["libraryUpdatedAt"] = row.UpdatedAt
	work["coverDir"] = row.CoverDir
	work["coverPath"] = row.CoverPath
	work["coverAbsPath"] = row.CoverAbsPath
	work["coverBytes"] = row.CoverBytes
	work["coverSuffix"] = row.CoverSuffix
	// 监视程序与元数据同表（library_works.monitor_path），一起带给前端：
	// 详情页据此决定「入库」按钮是否已经变成「游戏启动」并显示在哪个程序上。
	work["monitorPath"] = row.MonitorPath
	// 游戏安装目录（library_works.game_folder）：本地存档扫描靠它定位游戏根目录。
	work["gameFolder"] = row.GameFolder
	// 启动方式（library_works.launch_mode）：空 = 按来源取默认（steam 源走 steam://rungameid，其它走本地 exe）。
	work["launchMode"] = row.LaunchMode
	// 启动配置：启动程序 / 参数 / 管理员运行 / 启动前与退出后脚本。
	work["launchPath"] = row.LaunchPath
	work["launchArgs"] = row.LaunchArgs
	work["runAsAdmin"] = row.RunAsAdmin
	work["preLaunchScript"] = row.PreLaunchScript
	work["postExitScript"] = row.PostExitScript
	// 游玩状态（library_works.play_status）：hero 右上角胶囊读它；老库缺值时按默认值想玩。
	work["playStatus"] = database.NormalizePlayStatus(row.PlayStatus)
	// hero 大图缓存（library_works.hero_*）：详情页默认只读本地图，没有才联网补并落盘；同时带上目录/相对/绝对路径。
	work["heroDir"] = row.HeroDir
	work["heroPath"] = row.HeroPath
	work["heroAbsPath"] = row.HeroAbsPath
	work["heroBytes"] = row.HeroBytes
	work["heroSuffix"] = row.HeroSuffix
	work["heroUrl"] = row.HeroURL
	// 游玩统计：动作栏的「上次启动时间 / 运行总时长」直接用这两格；老记录缺 quit 时按添加时间回落。
	quit := row.QuitGameTimeStamp
	if strings.TrimSpace(quit) == "" && !row.CreatedAt.IsZero() {
		quit = row.CreatedAt.Format(time.RFC3339)
	}
	work["quitGameTimeStamp"] = quit
	work["lastLaunchAt"] = row.LastLaunchAt
	work["playTimeTotalSeconds"] = row.PlayTimeTotalSeconds
	// 评分两份：网上缓存评分与用户评分；前端星级显示统一用这两个规范化列值（0–5 分）。
	// 原始 rating 字符串仍在 raw_json 中。
	work["webRating"] = row.WebRating
	work["webRatingCount"] = row.WebRatingCount
	work["userRating"] = row.UserRating
	// 网上评分的上次成功查询日期（library_works.web_rating_checked_day）：空串 = 从没成功查过。
	work["webRatingCheckedDay"] = row.WebRatingCheckedDay
	return work
}

// workFromRawJSON 把库里的 raw_json 还原成 map（即当初抓到的 DLsiteWork json）。
func workFromRawJSON(row *model.LibraryWork) (map[string]any, bool) {
	raw := strings.TrimSpace(row.RawJSON)
	if raw == "" || raw == "{}" {
		return nil, false
	}
	work := map[string]any{}
	if err := json.Unmarshal([]byte(raw), &work); err != nil {
		return nil, false
	}
	return work, true
}

// workIsComplete 判断元数据是否足以入库/复用缓存：必须有编号、名称，且至少一个详情字段（社团/作品形式/发售日/简介/容量）。
// 该校验防止仅含编号/名称/封面的空壳被当作完整数据复用。
func workIsComplete(work map[string]any) bool {
	if strings.TrimSpace(strOf(work["id"])) == "" || strings.TrimSpace(strOf(work["name"])) == "" {
		return false
	}
	for _, key := range []string{"maker", "workType", "releaseDate", "summary", "fileSize"} {
		if strings.TrimSpace(strOf(work[key])) != "" {
			return true
		}
	}
	return false
}

// rowFromWork 从抓取结果抽出入库需要的列，完整数据留在 raw_json。
// 评分列只取网上缓存那份：DLsite 用 rating 字符串，Steam 用预计算的 work["webRating"]。
// 用户评分 user_rating 不经过这里，只由 SetUserRating 写。
func rowFromWork(source string, work map[string]any) model.LibraryWork {
	webRating, webRatingCount := webRatingOf(work)
	return model.LibraryWork{
		Source:         source,
		WorkID:         strings.ToUpper(strOf(work["id"])),
		Name:           strOf(work["name"]),
		Maker:          strOf(work["maker"]),
		MakerID:        strOf(work["makerId"]),
		Series:         strOf(work["series"]),
		SeriesID:       strOf(work["seriesId"]),
		WorkType:       strOf(work["workType"]),
		AgeRating:      strOf(work["ageRating"]),
		ReleaseDate:    strOf(work["releaseDate"]),
		CoverURL:       strOf(work["coverUrl"]),
		SourceURL:      strOf(work["sourceUrl"]),
		RawJSON:        jsonOf(work),
		FetchedAt:      strOf(work["fetchedAt"]),
		WebRating:      webRating,
		WebRatingCount: webRatingCount,
	}
}

// webRatingOf 从抓取结果取网上缓存评分（0–5 分 + 评价数）。
// 优先 work["webRating"] / work["webRatingCount"]，其次 work["rating"] / work["ratingCount"]。
// 取不到返回 0/0；0 在 UpsertLibraryWork 中表示本次未抓到，不覆盖库里已有值。
func webRatingOf(work map[string]any) (float64, int64) {
	if work == nil {
		return 0, 0
	}
	if value, ok := numberOf(work["webRating"]); ok && value > 0 {
		count, _ := numberOf(work["webRatingCount"])
		return value, int64(count)
	}
	value, ok := numberOf(work["rating"])
	if !ok || value <= 0 {
		return 0, 0
	}
	count, _ := numberOf(work["ratingCount"])
	return value, int64(count)
}

// numberOf 把 map 里的任意数值（float64 / int / string）转成 float64。
func numberOf(v any) (float64, bool) {
	switch value := v.(type) {
	case float64:
		return value, true
	case float32:
		return float64(value), true
	case int:
		return float64(value), true
	case int64:
		return float64(value), true
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		if err != nil {
			return 0, false
		}
		return parsed, true
	default:
		return 0, false
	}
}

func strOf(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}

// ===== 收藏（暂未实现）=====

// GetFavorite 查询作品是否已收藏。暂未实现。
func (s *LibraryService) GetFavorite(ctx context.Context, source, workID string) (bool, error) {
	return false, ErrNotImplemented
}

// SetFavorite 设置或取消收藏。暂未实现。
func (s *LibraryService) SetFavorite(ctx context.Context, source, workID string, favorite bool) error {
	return ErrNotImplemented
}

func jsonOf(work map[string]any) string {
	blob, err := json.Marshal(work)
	if err != nil {
		return "{}"
	}
	return string(blob)
}

func mimeBySuffix(suffix string) string {
	switch strings.ToLower(suffix) {
	case ".webp":
		return "image/webp"
	case ".png":
		return "image/png"
	case ".gif":
		return "image/gif"
	case ".avif":
		return "image/avif"
	case ".bmp":
		return "image/bmp"
	default:
		return "image/jpeg"
	}
}
