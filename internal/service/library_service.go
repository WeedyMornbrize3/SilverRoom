// internal/service/library_service.go
//
// 「游戏库」的编排层：把**本地 SQLite 缓存**和**DLsite 联网抓取**接在一起。
//
// 分工：
//   - 抓取/解析      internal/service/getMeta（不知道数据库的存在）
//   - 持久化         internal/database/library_repo.go（只搬数据）
//   - 缓存与入库策略 ← 本文件：Fetch 只读（库里有的直接给，没有才联网，**不写库**）；
//     Store 才是"入库"（抓文本 + 下封面 + 写库），只有用户点「入库」时调用。
//
// 为什么单独一个服务而不是塞进 MetaApiService：
// 调试页要的恰恰是「每次真去 DLsite 抓一遍」，拿它来核对解析结果；
// 作品库要的则是「能缓存就缓存」。两种语义相反，混在一个方法里只能靠布尔开关，
// 反而谁都读不懂。所以 metaApi 保持"永远联网"，libraryApi 才是"缓存优先"。
package service

import (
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
	// MatchSourceByName 可选：测试注入的「按名字匹配补源」替身；nil = 走各来源 adapter 联网搜索。
	// 生产路径永远为 nil，只有单元测试会设置它来覆盖入库自动补源逻辑。
	MatchSourceByName func(ctx context.Context, source, keyword string) (string, bool)
}

// FetchWorkRequest 是前端取一个作品的入参。
//
// WorkID 与 Keyword 二选一（两个都给时 WorkID 优先）；Refresh=true 表示
// 「我要最新的，别给我缓存」。可选参数在 Wails 绑定里不好表达，所以一律用结构体。
type FetchWorkRequest struct {
	Keyword string `json:"keyword"`
	WorkID  string `json:"workId"`
	Source  string `json:"source"` // 元数据来源，空 = dlsite
	Refresh bool   `json:"refresh"`
}

// ensureMeta 兜底：main.go 里如果不小心漏了字段，至少还能抓取（只是不缓存）。
func (s *LibraryService) ensureMeta() *getmeta.MetaApiService {
	if s.Meta == nil {
		s.Meta = getmeta.NewMetaApiService()
	}
	return s.Meta
}

// ===== 对外方法 =====

// Fetch 取一个作品：**缓存优先**（只读）。
//
//  1. 能确定编号时先查 library_works（按 source + work_id），命中就把 raw_json
//     还原成 map 返回（不打网络）；
//  2. 没命中（或 Refresh=true）才联网抓取；
//  3. **不写库**：搜索/浏览不该悄悄把作品塞进游戏库，入库是用户点「入库」的显式动作
//     （见 Store）；
//  4. 返回值里额外注入 cached / cover* 几个键，前端据此显示「缓存」标记与本地封面。
//
// 返回的 map 与 metaApi.FetchWork 的字段完全一致（就是同一份 DLsiteWork 的 json），
// 只是多了上面那几个键 —— 这样两个服务的返回类型对前端是兼容的。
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

	// 编号归一化（dlsite: RJ… / steam: 纯数字 / vndb: V17）；DLsite 还支持从关键词里认编号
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
		// 查缓存失败不该让整个页面不可用：退化成"没缓存"，继续联网抓。
		if err == nil && row != nil {
			// 只复用**完整**的 raw_json：旧版本写下的空壳（只有名字+封面）这里当作没缓存，
			// 联网重抓一份（只读、不写库）—— 否则详情页永远显示不出社团/形式/发售日。
			if work, ok := workFromRawJSON(row); ok && workIsComplete(work) {
				// Steam 老记录缺网上评分（本次改版之前入库的）：按日闸门补抓一次
				if source == database.SourceSteam && row.WebRating <= 0 {
					backfillSteamWebRating(ctx, s.DB, s.ensureMeta(), workID)
					if saved, ferr := s.DB.FindLibraryWork(ctx, source, workID); ferr == nil && saved != nil {
						row = saved
					}
				}
				// 老记录（本次改版之前入库的）web_rating 还是 0：顺手把 raw_json 里
				// 已有的商店评分补写一次；值不一致时才改（用户 2026-12-03 口径）。
				row = s.syncWebRating(ctx, source, workID, work, row)
				return decorate(work, row, true), nil
			}
			// raw_json 坏了或残缺 → 当作没缓存，重新抓一份
		}
	}

	// ② 联网（**只返回，不写库**：写库是「入库」按钮的事）
	var work map[string]any
	if workID == "" {
		// 仅 DLsite：按名字搜最匹配（老行为）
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

	// 强制刷新（refresh=true）也要把库里的记录挂回来：封面指针与 game_path 决定
	// 「入库 / 游戏启动」按钮和封面显示，不该因为"这次走了网络"就丢。
	var row *model.LibraryWork
	if workID != "" {
		row, _ = s.DB.FindLibraryWork(ctx, source, workID)
	}
	keepUserFields(work, row)
	// #67（2026-12-20）：手动刷新（refresh=true）时也自动跨源补缺；已入库的作品把补上的缺失字段写回库
	if req.Refresh {
		s.fillMissingFromAutoSources(ctx, source, workID, work)
		s.persistRefreshFilledFields(ctx, source, workID, work)
		// 2026-12-23：自动补源补上了 coverUrl（而本地原本没有封面）时，顺手把封面下载到
		// covers/ —— 否则 raw_json 里有 URL、库里封面指针还是空，作品页封面一直不显示。
		if row != nil && strings.TrimSpace(row.CoverAbsPath) == "" && strings.TrimSpace(strOf(work["coverUrl"])) != "" {
			if cerr := s.ensureSourceCover(ctx, source, workID, work); cerr == nil {
				if saved, ferr := s.DB.FindLibraryWork(ctx, source, workID); ferr == nil && saved != nil {
					row = saved
				}
			}
		}
	}
	// 刚抓到的网上评分与库里不一致时同步一次（用户 2026-12-03：
	// 「爬取的游戏评价先入库数据库一次，如果拉取到的数据不一致再改变」）。
	row = s.syncWebRating(ctx, source, workID, work, row)
	return decorate(work, row, false), nil
}

// syncWebRating 让库里的「网上缓存评分」跟上这次拿到的数据，返回（可能更新过的）行。
//
// 用户 2026-12-03 的原话：「爬取的游戏评价先[写]入数据库一次 如果拉取到的数据不一致再改变」。
// 落成两条规则：
//   - 库里没有值（老记录 = 0）→ 写一次；
//   - 有值但与这次抓到的不一致 → 改成新的；
//   - 一模一样 / 这次没抓到 → 一次 SQL 都不发。
//
// 只碰 web_rating / web_rating_count 两列；用户评价与 raw_json 都不动。
// 写库失败不影响浏览：返回原始行，页面上照常显示（下次再补）。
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

// keepUserFields 把「只属于用户、抓取拿不到」的字段从库里那行搬回到刚抓回来的 work 上。
//
// 为什么必须有这一步（2026-12-02 实测出来的问题）：Fetch(refresh=true) 是**联网重新解析**，
// 返回的 map 只有来源站能给的东西；raw_json 里用户自己写的内容（当前是 review 短评）
// 不在网络结果里，于是刷新一次详情页上就"消失"了 —— 虽然库里的数据其实还在。
// 这与 UpdateMeta 的承诺（「重新抓取只读，不覆盖编辑过的内容」）是同一件事，
// 所以统一在这里兜：清单位于 userOnlyFields，加新的用户字段时只改那一处。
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

// userOnlyFields 是「只在库里存在、来源站抓不到」的字段清单（raw_json 的键）。
//   - review：用户自己的短评（2026-12-02 新增，作品信息页右下角）
//
// 加字段时同步改：这里、frontend 的 WorkMeta、MetaWorkEditorForm 的 draft/buildPatch。
var userOnlyFields = []string{"review", "userEdited"}

// StoreRequest 是「入库」的入参：来源 + 编号，外加**游戏启动位置的来源**。
//
// 三种情况（前端按扫描方式带进来，用户 2026-11-16 要求「入库时就把 exe 记下来」）：
//   - GamePath：按 exe 名扫到 / 手动搜索时用户选了程序 → 直接记录这个 exe；
//   - GameFolder + GameFolderName：按文件夹名扫到（Steam 库或本地文件夹）→
//     入库时到文件夹里挑主程序（scan.PickGameExecutable：排崩溃处理器、优先 Game.exe、
//     再选与文件夹名匹配字符最多的 exe）；
//   - 都为空：手动搜索且用户取消选择 → 位置留空，第一次启动时再让用户选。
type StoreRequest struct {
	WorkID         string `json:"workId"`
	Source         string `json:"source"`         // 空 = dlsite
	GamePath       string `json:"gamePath"`       // exe 绝对路径（已知时）
	GameFolder     string `json:"gameFolder"`     // 游戏文件夹绝对路径（按文件夹名匹配时）
	GameFolderName string `json:"gameFolderName"` // 文件夹名，用来在多个 exe 里挑主程序
	// Supplements 是扫描时同一文件夹匹配到的**其他来源**（2026-12-17 用户第 3 条）：
	// 入库时用它们补齐主记录缺失的字段（主源优先、只补空值），抓取失败静默跳过。
	Supplements []StoreSupplement `json:"supplements,omitempty"`
}

// StoreSupplement 是一条"其他来源的匹配结果"，入库时用于补缺字段。
type StoreSupplement struct {
	Source string `json:"source"`
	WorkID string `json:"workId"`
}

// UpdateMetaRequest 是「编辑元数据」的入参（作品详情页「编辑」页的保存按钮）。
//
// Fields 里的键直接对应 raw_json 的键（name / maker / releaseDate / summary …），
// 值传空串或空数组表示「清掉这一项」—— 前端把用户清空的输入框原样传空值，
// 后端据此把 raw_json 里的键和对应的公共列一起清掉，界面上不会残留旧值。
//
// 刻意不做"一个字段一个参数"的结构体：编辑页要能改**所有**元数据字段，而字段集
// 会随来源演进（DLsite 与 Steam 不一样），用 map 传补丁才不用每加一个字段就改绑定。
type UpdateMetaRequest struct {
	WorkID string         `json:"workId"`
	Source string         `json:"source"` // 空 = dlsite
	Fields map[string]any `json:"fields"`
}

// Store 把作品**真正收进游戏库**（只有用户点「入库」时才走这里）：
//
//   - 文本：联网抓一份元数据（库里已有**完整** raw_json 时直接复用，不重复下载），写进 library_works；
//   - 图片：DownloadCover 优先下载 webp 并落到 covers/，并把落地位置记进库。
//
// **入库前校验**（扫描添加会一次入库几十部，必须挡住空壳）：抓回来的数据没有编号或名称
// 就报错、不写库；库里已有的 raw_json 如果残缺（旧数据/解析退化）也会重新抓一份。
// 这样"扫描入库"和手动入库写进库里的作品信息是同一份完整元数据。
//
// 与 Fetch 的分工：Fetch 只读不写，Store 才写 —— 搜索、点开详情都不会再自动入库。
// 幂等：已入库且封面也在了，直接返回库里那份（不会重复下图；writeFileUnique 不覆盖，
// 重复调用只会多出 -2 后缀的重复文件）。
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
	// 入库时就确定要记录的游戏程序位置（直接给 exe / 从文件夹里挑 / 留空）
	gamePath := s.resolveStoreGamePath(ctx, req)

	// ① 库里已有**完整**文本：不再抓；只补位置 / 可选项 / 封面。
	//   raw_json 残缺（没有编号/名称）时走联网重抓，避免把空壳一直复用下去。
	if row, err := s.DB.FindLibraryWork(ctx, source, workID); err == nil && row != nil {
		if work, ok := workFromRawJSON(row); ok && workIsComplete(work) {
			// 重新入库时带上扫描到的 exe 路径：顺手把启动位置更新掉
			if perr := s.saveGamePath(ctx, source, workID, gamePath); perr != nil {
				return nil, perr
			}
			if ferr := s.saveGameFolder(ctx, source, workID, req.GameFolder); ferr != nil {
				return nil, ferr
			}
			// Steam 老记录的网上评分还是 0：按日闸门补抓一次
			if source == database.SourceSteam && row.WebRating <= 0 {
				backfillSteamWebRating(ctx, s.DB, s.ensureMeta(), workID)
			}
			if strings.TrimSpace(row.CoverAbsPath) == "" {
				// 2026-12-18：封面失败不再让「已入库」变成「入库失败」。
				// 否则下次扫描会把它当成新作品反复入库，而库里其实已经有完整元数据。
				// 补封面交给 EnsureWorkImages（库页自动 + 右键手动）重试。
				if cerr := s.ensureSourceCover(ctx, source, workID, work); cerr != nil {
					fmt.Printf("封面处理失败（元数据已入库，稍后可重试）: %v\n", cerr)
				}
			}
			// 2026-12-21：入库后自动探测存档位置；saveMissing 供前端提醒用户。
			// 2026-12-23 用户口径：只有本次入库带了游戏程序/安装目录（扫描导入、拖入 exe、
			// 扫描文件夹）才自动扫描存档 —— 手动搜索入库没有游戏目录线索，探测既慢又没有意义。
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
	// 少了编号/名称就是空壳（解析退化/页面改版）：宁可不入库，也不能污染游戏库
	if !workIsComplete(work) {
		return nil, fmt.Errorf("作品 %s 的元数据不完整（缺少编号或名称），已取消入库", workID)
	}

	// ②b 多源补缺（2026-12-17 用户第 3 条）：主源优先、只补空值；
	//     扫描时同一文件夹匹配到的其他来源作为 supplements 传进来。
	s.fillMissingFromSupplements(ctx, source, workID, work, req.Supplements)
	// #67 自动补源（跨源按名称搜索补缺）改到后台并发执行（2026-12-23）：
	// 入库不再等网络搜索；主源入库结果立即返回，补上的字段稍后写回并发事件通知前端。

	// ②c 来源专属补全：Steam 的 appdetails 只有评测数、没有好评率，
	//     多请求一次 GetItems 把好评率换算成 5 星制塞进 work["webRating"]。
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
	if err := s.saveGamePath(ctx, source, workID, gamePath); err != nil {
		return nil, err
	}
	if err := s.saveGameFolder(ctx, source, workID, req.GameFolder); err != nil {
		return nil, err
	}

	// ③ 封面：Steam 从本机 librarycache 导入；其他来源下载 coverUrl 到 covers/。
	//    （文本已入库，这里失败时前端会提示重试）
	coverStart := time.Now()
	if cerr := s.ensureSourceCover(ctx, source, workID, work); cerr != nil {
		// 同上：文本与游戏位置已经写库，封面失败只记日志、返回成功。
		// 用户能在库页看到作品，封面由自动补缺/右键「重新获取封面」再补。
		fmt.Printf("封面处理失败（元数据已入库，稍后可重试）: %v\n", cerr)
	}
	storeLogTiming("封面下载", coverStart)

	// 2026-12-21：入库后自动探测存档位置（#79 #80 #81 #83 #84 #85 #89 #90）；
	// saveMissing=true 时前端提醒用户去作品页「打开存档」手动搜索/选择。
	// 2026-12-23：只有入库时带了游戏程序/安装目录才扫（手动搜索入库不再等这把扫描）。
	if storeAddedGameLocation(req) {
		saveStart := time.Now()
		s.applySaveAutoDetect(ctx, source, workID, work)
		storeLogTiming("存档自动扫描", saveStart)
	}
	storeLogTiming("本次入库合计", storeStart)
	// 后台补源：所有同步步骤完成后异步启动，不占用本次入库的等待时间
	s.startAutoSupplementBackground(source, workID)

	if saved, ferr := s.DB.FindLibraryWork(ctx, source, workID); ferr == nil && saved != nil {
		return decorate(work, saved, false), nil
	}
	return decorate(work, nil, false), nil
}

// storeLogTiming 在 SILVERROOM_STORE_TIMING=1 时打印入库各阶段耗时（排查「入库等太久」用）。
// 默认静默，不影响正常使用。
func storeLogTiming(label string, start time.Time) {
	if strings.TrimSpace(os.Getenv("SILVERROOM_STORE_TIMING")) == "" {
		return
	}
	fmt.Printf("[store-timing] %s: %s\n", label, time.Since(start).Round(time.Millisecond))
}

// storeAddedGameLocation 判断这次入库请求是否带了游戏位置线索（exe 路径或安装目录）。
// 只有扫描导入 / 拖入 exe / 扫描文件夹会带；手动搜索入库不带。
func storeAddedGameLocation(req StoreRequest) bool {
	return strings.TrimSpace(req.GamePath) != "" || strings.TrimSpace(req.GameFolder) != ""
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

// fillableFields 是允许从其他来源补缺的字段（主源优先、只补空值）。
//
// 只列"跨来源语义一致"的通用字段；id / sourceUrl / 各来源的原始数据块
// （steam / vndb / vndbReleases / vndbCharacters）永远保持主源的，不参与补缺。
var fillableFields = []string{
	"name", "maker", "makerId", "series", "seriesId", "workType", "ageRating",
	"releaseDate", "price", "currency", "coverUrl", "summary",
	"tags", "previewImages", "outline",
}

// fillMissingFromSupplements 用其他来源的匹配结果补齐主记录缺失的字段。
//
// 口径（用户 2026-12-17 第 3 条）：「work 不足元素由其他数据源补上」+「主源优先只补空值」。
//   - 主源已有值的字段一律不动；
//   - 只有空串 / 空数组 / 0 才算"缺"；
//   - 补上的字段在 raw_json 的 filledFrom 里记录来自哪个来源（排障/编辑页可追溯）；
//   - 补缺来源优先读库里的完整 raw_json（扫描阶段已经抓过详情），没有再联网抓；
//   - 任何一个补缺来源抓取失败都静默跳过，不影响主记录入库。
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
		// 补缺来源：优先读库里的完整 raw_json（扫描阶段已抓过），没有再联网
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
		// 附加区块（VNDB：vndb / vndbReleases / vndbCharacters；Hikarinagi：hikarinagi /
		// hikarinagiCharacters / hikarinagiStaff / hikarinagiRelations / hikarinagiDevelopers /
		// hikarinagiProducers）：2026-12-19 用户口径「缺失信息优先使用别的数据源查找能不能补全」
		// ——主记录本身不是该来源（如 Steam / DLsite）时，只要补缺来源是它，就把这些区块补进
		// raw_json（只补空）。键名与各来源主源完全一致，前端统一读。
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

// ===== Steam 好评率：按本地自然日缓存 + 节流（2026-12-10 建、2026-12-13 修）=====
//
// 用户 2026-12-10 的口径：「Steam 好评率在同一本地自然日内**成功查过一次就不再查**」。
// 用户 2026-12-13 报的 bug：「评分拉取成功一次后没有重复拉取 但没有保存拉取数据
// 导致网络评分不显示 需要将第一次拉取成功的数据缓存到网络评分 今天都显示当日第一次
// 拉取到的评分 从新抓取元数据则再次拉取 评分没成功拉取则保持原来的评分」。
//
// 两条口径合起来落成四件事：
//   1. **查到就落库，而且分数与日期写在同一句 SQL 里**（database.SaveWebRating）——
//      原来的 bug 就出在"日期记了、分数没落"，于是闸门认为今天查过了、界面却还是 0；
//   2. 闸门的跳过条件收紧成「今天成功查过**并且库里确实有分数**」——只要分数是 0，
//      就还值得再查一次（哪怕日期写着今天），这样"上次存坏了"能自愈；
//   3. **显式重新抓取（refresh=true）绕过闸门**：用户点了刷新就该真去问一次，
//      不能被"今天查过"挡住；
//   4. 查不到（网络失败 / 该条目没有评测）**什么都不写**，库里旧的分数原样保留 ——
//      这就是用户说的「评分没成功拉取则保持原来的评分」。
//
// 为什么闸门必须集中在一处：好评率的调用点有四个（入库前的 fillSteamWebRating、
// 老记录补分的 backfillSteamWebRating、storeSteamWork 的复用分支、fetchSteamWork 的
// 刷新路径）。判断散落四处迟早漏一个，而漏掉的那一处就是"每次点开都打一次 GetItems"。

// steamReviewFetcher 是「查好评率」这个动作的形状（生产环境就是
// MetaApiService.FetchSteamReviewSummary）。抽成函数类型只为一件事：
// 闸门的判定与写库能用假实现来测，不必真去打 Steam。
type steamReviewFetcher func(ctx context.Context, appID string) (percent int, count int64, ok bool)

// steamRatingResult 是一次「过闸门、且真的查到了」的好评率。
type steamRatingResult struct {
	Rating float64 // 换算成 5 星制（percent / 20，与前端 ratingStars 的 Steam 口径一致）
	Count  int64
	Day    string // 这次成功的本地自然日（已经写进库；返回给入库路径是为了随新行一起落）
}

// steamRatingLocation 是判断「自然日」用的时区。
//
// 用户在上海，口径就是 Asia/Shanghai；万一运行环境取不到时区库
// （LoadLocation 失败），退回进程本地时区 —— 宁可口径近似，也不要因为
// 一个时区名取不到就让整个评分功能不可用。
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

// shouldQuerySteamRating 判断「今天还要不要去查好评率」——闸门的判据本身，纯函数好测。
//
// 两个入参缺一不可（2026-12-13 收紧）：
//   - lastDay：库里记的上次**成功**日期（空 = 从没成功查过）；
//   - hasRating：库里**现在有没有**分数。
//
// 只有「上次成功查在今天」**且**「库里已经有分数」才跳过。为什么要加后半个条件：
// 旧版实现见过「日期写着今天、分数还是 0」的脏状态（日期与分数分两步写，后一步没落），
// 那种记录如果还按日期挡住，用户这一天就彻底看不到网络评分了。分数是 0 时一律放行，
// 下一次查询成功就把分数补上 —— 脏状态能自己恢复。
//
// today 为空（时钟/时区异常）时也一律放行：别拿算不出来的东西当理由把查询一直关掉。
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

// persistSteamRating 把「这次查到的分数 + 今天的日期」一次性落库。
//
// 单独成函数是为了让「落库」只有一个写法：将来再加调用点（比如详情页手动刷新）
// 时也走这里，不会有人顺手写成别的列/别的格式，把"日期与分数必须同时写"这条又破坏掉。
// 写库失败只吞掉错误：这次查询的结果仍然交给调用方显示（顶多下次再查一遍，
// 比让用户看不到评分要好）。
func persistSteamRating(ctx context.Context, db *database.SQLiteService, appID string, result steamRatingResult) {
	if db == nil {
		return
	}
	_ = db.SaveWebRating(ctx, database.SourceSteam, appID, result.Rating, result.Count, result.Day)
}

// fetchSteamRatingGated 是查询 Steam 好评率的**唯一入口**：四个调用点都从这里走，
// 于是「同一自然日只成功查一次」只需要在这一个地方判一次。
//
// force=true 跳过闸门（用户显式点了「重新抓取元数据」时用）：口径是
// 「从新抓取元数据则再次拉取」，不能被"今天查过"挡住。
//
// 顺序刻意是「先问库 → 再联网 → 成功后把分数与日期一起落库」：
//   - 库里有分数且日期是今天 → 直接 ok=false，一个网络请求都不发；
//   - 查询失败 / 没有评测 → ok=false 且**什么都不写**，库里旧分原样保留；
//   - 查到了 → 分数与日期一起写库，再把分数交出去。
//
// db 允许为 nil（调试页 / 单元测试里不挂库）：那就没有节流可言，每次都真去查。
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

// fillSteamWebRating 给一份刚抓到的 Steam 元数据补上「网上缓存评分」。
//
// 为什么需要单独一步：appdetails（商店详情）里只有 recommendations.total（评测数），
// **没有好评率**；好评率在 GetItems 的 reviews.summary_filtered 里。
// 所以入库 / 重新抓取时多请求一次，把 percentPositive / 20 换算成 5 星制
// （与前端 ratingStars 的 Steam 口径完全一致：98% → 4.9，再向上取到 0.5 档由前端做）。
//
// 拿不到（网络失败 / 该条目没有评测 / **今天已经成功查过且有分**）就什么都不写：
// work 上不放 webRating，rowFromWork 得到 0，UpsertLibraryWork 的 CASE 会保住库里已有的值。
// 返回值在这一轮真查到了时非 nil，调用方可以拿走 Day 一起入库（见 storeSteamWork）。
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

// backfillSteamWebRating 给**已经在库里**的老记录补一次网上评分。
// 只在库里 web_rating <= 0 时调用（见 storeSteamWork），失败静默 —— 补历史数据
// 不该打断用户的正常操作。「今天已经查过且有分」同样由闸门挡住。
//
// 2026-12-13 起分数由闸门内部直接落库（persistSteamRating），这里不再多写一次，
// 避免"日期在这里写、分数在别处写"那种两处耦合再次出现。
func backfillSteamWebRating(ctx context.Context, db *database.SQLiteService, meta *getmeta.MetaApiService, appID string) {
	if meta == nil || db == nil {
		return
	}
	_, _ = fetchSteamRatingGated(ctx, db, appID, false, meta.FetchSteamReviewSummary)
}

// importSteamCover 把 Steam 缓存的封面复制进 covers/ 并记账，返回源文件路径。
// 找不到封面返回空串 + nil（用户要求：没有对应文件夹就不使用图像）。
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

// Remove 从游戏库删掉一条作品，并删除它入库时保存在 covers/ 的封面图片。
//
// 删文件放在删库记录之前：文件删不掉（被占用/权限）时直接报错、库记录保留，
// 用户还能重试；反过来先删记录会让图片变成谁也找不到的孤儿文件。
// 一次入库可能下过多次封面（重名 -2/-3），所以按 library_cover_files 的记录逐个删，
// 不只删作品表里的最新指针。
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
	return s.DB.DeleteLibraryWork(ctx, source, workID)
}

// ===== 作品标签 =====
//
// 作品详情页只有**一份**标签列表：抓取来的 tags 与用户自己加的标签在这里被当成
// 同一份东西让用户整理（删掉不想要的、补上自己的），点「保存」后整份写进 work_tags，
// 并标记为"已改写"—— 之后重新抓取元数据也不会把它冲掉（与"自己加的标签重抓不丢"
// 是同一条原则）。归属是「来源 + 编号」，所以对还没入库的作品也能整理。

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

// SetPlayStatus 改一个作品的游玩状态（2026-12-03 用户要求，界面在作品详情 hero 右上角）。
//
// 用户定的规则（逐条落实）：
//   - 五个状态固定为 想玩 / 在玩 / 玩过 / 搁置 / 弃坑，**没有"未标记"**（默认「想玩」）；
//   - 状态**独立于标签**：标签编辑器整份覆盖写，混在一起会被一起冲掉；
//   - 只管手动设置，启动游戏 / 累计时长**不会**自动改它（用户明确「只管手动设置」）；
//   - 只对已入库作品有效（未入库的详情页不显示这颗胶囊）。
//
// 返回归一化后的状态。非法取值不报错、落到「想玩」—— 见 NormalizePlayStatus。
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

// SetUserRating 写一个作品的**用户自定义评价**（2026-12-03 用户要求）。
//
// 用户原话：「数据库的评价字段分为两份 一份网上缓存评价 一份用户评价(初始为 0 代表没有评价)」。
// 这条路径只碰 user_rating 那一列：
//   - 0 = 清空（前端再点一次同一颗星就是取消评价）；
//   - 0.5 一档，最多 5 星（NormalizeUserRating 收拢）；
//   - 与网上缓存评分（web_rating）互不影响：重新抓取只改网上那份；
//   - 只对**已入库**的作品有效（未入库时前端不显示可点的星，后端也会报错）。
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

// UpdateMeta 保存用户对作品元数据的修改（作品详情页「编辑」页的保存）。
//
// 语义是「打补丁」，不是整份替换：只有 Fields 里出现的键才改；值传空串/空数组
// 表示删掉这一项（raw_json 删键 + 公共列跟着清空）。编号 id 不允许改 —— 它是
// 库记录的定位键；名称不能清空（列表页与启动提示都要用它）。
//
// 只更新**已在游戏库里**的作品（与 SetGamePath / SetLaunchMode 同一条原则：
// 不顺手造一条只有名字的空壳行）。写入复用 UpsertLibraryWork，与入库同一套列映射；
// 它的 SET 里刻意不含 cover_* / game_path / launch_mode，所以改元数据不会把本地
// 封面与游戏位置冲掉，updated_at 会刷新。
//
// 为什么直接写 raw_json 而不是单独搞一张"用户覆盖字段"表：详情页展示的就是 raw_json
// 还原出来的 map，一份数据只有一个出处最不容易错；重新抓取（Fetch refresh=true）只读
// 不写库，所以用户改过的内容不会因为点一下刷新就丢。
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
	// #58：记录用户手动编辑过的字段（换数据源时保留；补缺时不再回填）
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

// CoverDataURL 把游戏库里记录的本地封面读成 data URL，给 <img> 直接显示。//
// 为什么不用 file://：Wails 的 webview 对本地文件协议限制不确定（调试页的
// file:// 链接至今未实机验证过），改走 base64 是确定能显示的方案；封面本来就只有几百 KB。
// 文件不存在（被手动删了）时返回空串 —— 那是"没有缓存封面"，不该当错误抛给用户。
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
		// 2026-12-18 双向兜底：本地封面没下下来 / 文件被删了，就用本地 hero
		// （VNDB/Steam 的数据源截图）居中裁成 2:3 顶上。真封面补下来后这里自动回到真封面。
		if fallback := s.heroCoverDataURL(source, workID); fallback != "" {
			return fallback, nil
		}
		return "", nil
	}

	mime := mimeBySuffix(row.CoverSuffix)
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}

// SteamHeroImage 读取本机 Steam 客户端缓存的 hero 背景图，转成 data URL 给详情页当大背景。
//
// 用户要求（2026-11-23）：「背景图如果是 steam 源使用本地扫描函数扫描含 hero 字样图片，
// 如果没有就使用 api 获取的预览图填充」。所以这里**找不到就返回空串 + nil**（不是错误），
// 由前端决定回落到商店接口的预览图；扫描规则见 scan.SteamHeroImage。
// 为什么转 data URL 而不是给文件路径：与封面同一原因（Wails webview 对 file:// 没有
// 实机验证过）；hero 图实测 200~450KB，base64 后仍是一次可接受的传输。
//
// 2026-11-27 起详情页的 hero 图改由 HeroImage（hero_image.go）统一解析缓存，
// 这个方法保留给旧前端/调试调用，行为不变（只读本机 Steam 缓存，不落盘）。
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

// resolveStoreGamePath 决定这次入库要记录的游戏程序位置（用户 2026-11-16 要求「入库时便存储相关 exe」，
// 2026-12-21 #88 追加：Steam 导入时根目录可能没有 exe，递归找与游戏名最匹配的 exe）：
//
//  1. 直接给了 exe（按 exe 名扫到 / 手动搜索时用户选了程序）→ 用它；
//  2. 只给了游戏文件夹（按文件夹名/Steam 库扫到）→ 进文件夹**递归**挑主程序
//     （最多 4 层；排除运行库/安装器/崩溃处理器；Game.exe 优先，再按与文件夹名匹配最多）；
//  3. Steam 源且没给文件夹（手动搜索入库）→ 按 appid 找本机 Steam 安装目录，再走第 2 步；
//     这样「歧路旅人 II」这类在 Binaries/Win64 下才放 exe 的 Steam 游戏入库即得到监控对象；
//  4. 都找不到 → 空串，由前端提醒用户手动选择（用户 2026-12-21 确认）。
//
// 挑不到 exe 不阻断入库：位置留空即可，别因为一个探测失败把整部作品卡在库外。
func (s *LibraryService) resolveStoreGamePath(ctx context.Context, req StoreRequest) string {
	if path := strings.TrimSpace(req.GamePath); path != "" {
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

// saveGamePath 记录「这个作品在本机上的游戏程序位置」（扫描添加带进来的 exe 路径）。
//
// 空路径 = 这一次没有带位置（手动搜索入库），**不覆盖**库里可能已经设置好的位置 ——
// 用户之前手动选过的 exe 不该因为再入一次库就丢掉。
// 路径统一成绝对路径再落库：启动进程的工作目录是可执行文件所在目录，
// 库里存相对路径换一个上下文就失效。
func (s *LibraryService) saveGamePath(ctx context.Context, source, workID, raw string) error {
	path := strings.TrimSpace(raw)
	if path == "" {
		return nil
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = filepath.Clean(abs)
	}
	if err := s.DB.SetGamePath(ctx, source, workID, path); err != nil {
		return fmt.Errorf("元数据已入库，但记录游戏位置失败: %w", err)
	}
	return nil
}

// saveGameFolder 记录「这个作品的游戏安装目录」（2026-12-21）：
// 扫描添加带进来的文件夹、或用户在存档管理里选择的游戏安装文件夹都走这里。
// 空值不覆盖已有记录；只在目录确实存在时写入（目录被删/手填错路径时静默跳过）。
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

// decorate 把缓存信息挂到作品 map 上。
// 前端的 WorkMeta 有 `[key: string]: unknown` 索引签名，多出来的键不会报错，
// 缺字段也不会 —— 所以走"加法"而不是另造一个返回结构体：两个服务的返回形状保持一致。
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
	// 游戏启动位置与元数据同表（library_works.game_path），一起带给前端：
	// 详情页据此决定「入库」按钮是否已经变成「游戏启动」并显示在哪个程序上。
	work["gamePath"] = row.GamePath
	// 游戏安装目录（library_works.game_folder，2026-12-21）：本地存档扫描靠它定位游戏根目录。
	work["gameFolder"] = row.GameFolder
	// 启动方式（library_works.launch_mode，2026-11-23）：空 = 按来源取默认
	// （steam 源走 steam://rungameid，其它走本地 exe）。详情页据此显示"通过 Steam / 本地程序"。
	work["launchMode"] = row.LaunchMode
	// 游玩状态（library_works.play_status，2026-12-03）：hero 右上角那颗胶囊读它。
	// 老库刚补列时这一格可能是空的，按默认值「想玩」给（用户要求"必须选一个"）。
	work["playStatus"] = database.NormalizePlayStatus(row.PlayStatus)
	// hero 大图缓存（library_works.hero_*，2026-11-27）：详情页默认只读这张本地图，
	// 没有才由后端联网补一张并落盘。目录/相对路径/绝对路径都带上，调试页能直接核对。
	work["heroDir"] = row.HeroDir
	work["heroPath"] = row.HeroPath
	work["heroAbsPath"] = row.HeroAbsPath
	work["heroBytes"] = row.HeroBytes
	work["heroSuffix"] = row.HeroSuffix
	work["heroUrl"] = row.HeroURL
	// 游玩统计（2026-11-27）：动作栏的「上次启动时间 / 运行总时长」直接用这两格。
	// 老库记录没有 quit 这一格时按"初始值 = 添加时间"回落到入库时间。
	quit := row.QuitGameTimeStamp
	if strings.TrimSpace(quit) == "" && !row.CreatedAt.IsZero() {
		quit = row.CreatedAt.Format(time.RFC3339)
	}
	work["quitGameTimeStamp"] = quit
	work["lastLaunchAt"] = row.LastLaunchAt
	work["playTimeTotalSeconds"] = row.PlayTimeTotalSeconds
	// 评分两份（2026-12-03 用户要求）：网上缓存 + 用户自己。
	// 前端 rating（商店原始字符串）仍然是 raw_json 里那份，这里额外给规范化后的列值，
	// 前端星级显示一律用这两个（口径统一：都是 0–5 的分数）。
	work["webRating"] = row.WebRating
	work["webRatingCount"] = row.WebRatingCount
	work["userRating"] = row.UserRating
	// 网上评分的「上次成功查询日期」（library_works.web_rating_checked_day，
	// 2026-12-10 按自然日节流）：界面上目前不显示，但调试页/排查"为什么今天没刷新"
	// 时能直接看到闸门是拿哪一天判的。空串 = 从没成功查过。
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

// workIsComplete 判断一份元数据足不足以入库/复用缓存：编号与名称是底线，
// 另外**至少要有一个详情字段**（社团 / 作品形式 / 发售日 / 简介 / 容量）。
//
// 为什么要这层校验：2026-11 DLsite 换模板后，旧解析器只认得出名字与封面，
// 写进库的就是"只有编号+名称+封面"的空壳（raw_json 仅 6 个键）。如果只校验编号+名称，
// 这种空壳会被一直当成"完整数据"复用，用户永远看不到详细信息。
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

// rowFromWork 从抓取结果里抽出入库需要的列。
// 只挑查询/展示用得到的字段；完整数据全部留在 raw_json 里。
// source 由调用方传入（当前恒为 dlsite），这样将来换个抓取来源也不用改这里。
//
// 评分（2026-12-03）：库里存**两份**，这一层只负责「网上缓存」那份 ——
//   - DLsite：raw_json 里的 rating 是 0–5 的字符串（"4.43"），直接 parse 成列；
//   - Steam：appdetails 没有好评率，入库前由 storeSteamWork 多请求一次
//     FetchSteamReviewSummary，把 percentPositive/20 先写进 work["webRating"]，
//     这里优先用它。
//
// 用户自己那份（user_rating）**不经过这里**：它只由 SetUserRating 写，
// 重新抓取/编辑元数据都不会带它，所以不会被冲掉。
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

// webRatingOf 从抓取结果里取「网上缓存评分」：返回 0–5 的分数与评价条数。
//
// 取值优先级：
//  1. work["webRating"] / work["webRatingCount"] —— Steam 入库前算好塞进来的；
//  2. work["rating"] / work["ratingCount"] —— DLsite 页面上的平均分（"4.43"）。
//
// 取不到就是 0/0（前端显示「暂无评分」）。0 在 UpsertLibraryWork 里意味着
// 「这次没抓到」，不会覆盖库里已有的值 —— 用户要求的「数据不一致再改变」。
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

// ===== 收藏（预留接口，2026-12-19 用户「收藏功能未来会加 留下 api 空接口 未来实现」）=====
//
// 目前只占位、不读写数据库：GetFavorite 恒返回未收藏，SetFavorite 返回未实现错误。
// 前端 service 已封装并留了 hero 区的占位按钮（点击 toast「收藏功能开发中」），
// 以后实现时只需替换这两个方法的方法体（可能还会新增 favorites 表），接口签名保持不变。

// GetFavorite 查询作品是否已收藏（占位：恒为 false）。
func (s *LibraryService) GetFavorite(ctx context.Context, source, workID string) (bool, error) {
	return false, nil
}

// SetFavorite 设置/取消收藏（占位：返回未实现错误）。
func (s *LibraryService) SetFavorite(ctx context.Context, source, workID string, favorite bool) error {
	return errors.New("收藏功能尚未实现")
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
