// internal/database/library_repo.go
//
// 游戏库的持久化层：表结构（惰性创建与补列）以及作品、封面、游玩统计、评分、标签的读写。
//
// 设计约束：
//  1. 表是**来源无关**的：作品信息（id/名字/社团/…）放公共列，具体来源只体现在 `source` 列的值上，
//     加新来源不需要加表；原始数据整份进 raw_json。
//  2. 表是**惰性创建**的：每次操作前都 ensureLibraryTables()，启动时的 initAllTables 不建这两张表，
//     没人往库里存东西时库里就不存在这两张表（省掉空表占的 page）；代价是每次读写多一条 CREATE TABLE IF NOT EXISTS，
//     幂等且极快，也兼容库文件缺少这些表的情况。
//
// 这里只做「表 ↔ 结构体」的搬运，不含解析或格式化逻辑：
// 抓取在 internal/service/getMeta，编排在 internal/service/library_service.go。

package database

import (
	"SilverRoom/internal/model"
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// SourceDLsite / SourceSteam / SourceVNDB / SourceBangumi / SourceHikarinagi 是当前支持的元数据来源标识。
// 加新来源时在这里补常量，入库时把 source 传进来即可（表结构来源无关）。
const (
	SourceDLsite     = "dlsite"
	SourceSteam      = "steam"      // Steam 商店（appid 当编号），封面取本机 appcache\librarycache
	SourceVNDB       = "vndb"       // VNDB（vndbid 当编号，如 v17），元数据来自 Kana API
	SourceBangumi    = "bangumi"    // Bangumi（subject id 当编号，如 12345），元数据来自 api.bgm.tv v0
	SourceHikarinagi = "hikarinagi" // Hikarinagi（galgame id 当编号），元数据来自 api.hikarinagi.org v3
)

// LaunchMode* 是「怎么启动这个游戏」的取值（library_works.launch_mode）：
//
//   - LaunchModeSteam：跑 steam://rungameid/<appid>，由 Steam 客户端拉起游戏
//     （只有 steam 来源才有意义，steam 来源**默认**用它）；
//   - LaunchModeExe：直接跑本机记录的启动程序（launch_path，空 = 监视程序 monitor_path），其它来源默认用它。
//
// 空串 = 还没选过，按来源取默认值（见 internal/service/game/game_service.go 的 resolveLaunchMode）。
const (
	LaunchModeSteam = "steam"
	LaunchModeExe   = "exe"
)

// PlayStatus* 是玩家游玩状态的取值（library_works.play_status），界面在作品详情 hero 右上角。
//
//   - PlayStatusWishlist 想玩（**入库默认值**，必须选一个）
//   - PlayStatusPlaying  在玩
//   - PlayStatusFinished 玩过
//   - PlayStatusOnHold   搁置
//   - PlayStatusDropped  弃坑
//
// 取值用英文短词而不是中文：状态同时要当筛选键与可能的 URL/排序键用，
// 中文在库文件、日志、前端比较里更容易出岔子；显示文案由前端映射。
const (
	PlayStatusWishlist = "wishlist"
	PlayStatusPlaying  = "playing"
	PlayStatusFinished = "finished"
	PlayStatusOnHold   = "onhold"
	PlayStatusDropped  = "dropped"
)

// PlayStatusValues 是全部合法游玩状态（按界面显示顺序）。
var PlayStatusValues = []string{
	PlayStatusWishlist,
	PlayStatusPlaying,
	PlayStatusFinished,
	PlayStatusOnHold,
	PlayStatusDropped,
}

// NormalizePlayStatus 归一化游玩状态：承认大小写与别名，非法值退回「想玩」。
//
// 不返回错误：字段语义是必须选一个，任何不认识的输入都当作还没选过，落到默认值。
func NormalizePlayStatus(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case PlayStatusWishlist, "want", "wish":
		return PlayStatusWishlist
	case PlayStatusPlaying, "inprogress":
		return PlayStatusPlaying
	case PlayStatusFinished, "played", "done":
		return PlayStatusFinished
	case PlayStatusOnHold, "hold", "paused":
		return PlayStatusOnHold
	case PlayStatusDropped, "drop", "abandoned":
		return PlayStatusDropped
	}
	return PlayStatusWishlist
}

// workColumns 列顺序固定在这里，读写共用，免得多处手写漏列。
//
// **加列时必须三处同步**：这里、ensureLibraryTables 的 CREATE TABLE、
// libraryWorkColumns 的 ALTER 清单，另外还要在 rowToLibraryWork 里取值。
// 行是以「列名 → 值」的 map 交给 rowToLibraryWork 的，所以列的先后不影响取值；
// 但漏了任何一处都会出事：漏在这里 = 这一列永远读不出来（静默变成零值），
// 漏在迁移清单 = 老库上 SELECT 直接报 no such column。
// 新列一律**追加在末尾**，这样 diff 最小、也不会有人改乱既有的对齐。
const workColumns = `source, work_id, name, maker, maker_id, series, series_id,
	work_type, age_rating, release_date, cover_url, source_url, raw_json, fetched_at,
	cover_dir, cover_path, cover_abs_path, cover_bytes, cover_suffix, game_folder, launch_mode,
	play_status, hero_dir, hero_path, hero_abs_path, hero_bytes, hero_suffix, hero_url,
	quit_game_time_stamp, last_launch_at, play_time_total_seconds,
	web_rating, web_rating_count, user_rating,
	created_at, updated_at,
	web_rating_checked_day,
	monitor_path, launch_path, launch_args, run_as_admin, pre_launch_script, post_exit_script`

// normalizeSource 统一来源标识：空值一律当 dlsite（历史数据/老调用都只可能是它）。
func normalizeSource(source string) string {
	s := strings.ToLower(strings.TrimSpace(source))
	if s == "" {
		return SourceDLsite
	}
	return s
}

// normalizeWorkID 统一编号：全大写、去空格（RJ01721474）。
func normalizeWorkID(workID string) string {
	return strings.ToUpper(strings.TrimSpace(workID))
}

// ensureLibraryTables 惰性建表（幂等）。
// 每个公开方法入口都要调一次 —— 这是"启动时少建两张空表"换来的代价。
func (s *SQLiteService) ensureLibraryTables(ctx context.Context) error {
	if s == nil || s.DB == nil {
		return fmt.Errorf("数据库未就绪")
	}

	queries := []string{
		// 作品表：一条 = 一个来源下的一个作品（UNIQUE(source, work_id)）。
		// 公共字段（名称/社团/…)单独成列，方便列表页直接排序与筛选；
		// raw_json 存整份原始 json，来源特有的字段全在里面，不丢也不占公共列。
		`CREATE TABLE IF NOT EXISTS library_works (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			source TEXT NOT NULL DEFAULT 'dlsite',
			work_id TEXT NOT NULL,
			name TEXT NOT NULL DEFAULT '',
			maker TEXT DEFAULT '',
			maker_id TEXT DEFAULT '',
			series TEXT DEFAULT '',
			series_id TEXT DEFAULT '',
			work_type TEXT DEFAULT '',
			age_rating TEXT DEFAULT '',
			release_date TEXT DEFAULT '',
			cover_url TEXT DEFAULT '',
			source_url TEXT DEFAULT '',
			raw_json TEXT NOT NULL DEFAULT '{}',
			fetched_at TEXT DEFAULT '',
			cover_dir TEXT DEFAULT '',
			cover_path TEXT DEFAULT '',
			cover_abs_path TEXT DEFAULT '',
			cover_bytes INTEGER DEFAULT 0,
			cover_suffix TEXT DEFAULT '',
			game_folder TEXT DEFAULT '',
			launch_mode TEXT DEFAULT '',
			monitor_path TEXT DEFAULT '',
			launch_path TEXT DEFAULT '',
			launch_args TEXT DEFAULT '',
			run_as_admin INTEGER DEFAULT 0,
			pre_launch_script TEXT DEFAULT '',
			post_exit_script TEXT DEFAULT '',
			play_status TEXT DEFAULT 'wishlist',
			hero_dir TEXT DEFAULT '',
			hero_path TEXT DEFAULT '',
			hero_abs_path TEXT DEFAULT '',
			hero_bytes INTEGER DEFAULT 0,
			hero_suffix TEXT DEFAULT '',
			hero_url TEXT DEFAULT '',
			quit_game_time_stamp DATETIME DEFAULT '',
			last_launch_at DATETIME DEFAULT '',
			play_time_total_seconds INTEGER DEFAULT 0,
			web_rating REAL DEFAULT 0,
			web_rating_count INTEGER DEFAULT 0,
			user_rating REAL DEFAULT 0,
			web_rating_checked_day TEXT DEFAULT '',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(source, work_id)
		)`,

		// 封面下载记录：每次「下载封面」写一行。
		// 下载实现刻意不覆盖同名文件（重名加 -2 / -3 后缀），所以同一作品可能有多行；
		// 作品表里的 cover_* 只指向最新那一行。
		`CREATE TABLE IF NOT EXISTS library_cover_files (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			source TEXT NOT NULL DEFAULT 'dlsite',
			work_id TEXT NOT NULL,
			dir TEXT DEFAULT '',
			path TEXT DEFAULT '',
			abs_path TEXT DEFAULT '',
			bytes INTEGER DEFAULT 0,
			suffix TEXT DEFAULT '',
			cover_url TEXT DEFAULT '',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,

		`CREATE INDEX IF NOT EXISTS idx_library_cover_files_work
			ON library_cover_files (source, work_id)`,

		// 按天的游玩时长：一天一个桶（sessions 跨午夜时切开分别累加）。
		// 与 library_works 上的 play_time_total_seconds 同时写：总数用于动作栏秒开，
		// 日桶留给「游戏统计」页做每天/每周曲线。
		`CREATE TABLE IF NOT EXISTS work_play_time (
			source TEXT NOT NULL DEFAULT 'dlsite',
			work_id TEXT NOT NULL,
			day TEXT NOT NULL,
			seconds INTEGER NOT NULL DEFAULT 0,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			PRIMARY KEY (source, work_id, day)
		)`,

		// 单次游玩会话：一行 = 一次「启动到退出」的区间。
		// 日桶只记"某天一共多久"，回答不了
		// 「玩了几次」「晚上几点最常玩」「一次最长玩了多久」—— 那些都需要**区间**。
		// 日桶仍是时长的权威来源（老数据全在日桶里），会话表只补充区间维度。
		//
		// 起点/终点都存 RFC3339 本地时区（与 quit_game_time_stamp 同一口径），
		// 不存 Unix 秒：直接在日桶的 day 文本上对齐，也方便 sqlite3 CLI 查看。
		`CREATE TABLE IF NOT EXISTS work_play_sessions (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			source TEXT NOT NULL DEFAULT 'dlsite',
			work_id TEXT NOT NULL,
			started_at DATETIME NOT NULL,
			ended_at DATETIME NOT NULL,
			seconds INTEGER NOT NULL DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,

		`CREATE INDEX IF NOT EXISTS idx_work_play_sessions_work
			ON work_play_sessions (source, work_id, started_at)`,

		`CREATE INDEX IF NOT EXISTS idx_work_play_sessions_started
			ON work_play_sessions (started_at)`,

		// 存档路径候选：一条 = 一个作品的一个候选存档文件夹，供本地存档探测使用。
		// 独立成表是因为一个游戏可能有多处存档，且用户可手动增删/设默认；
		// 生命周期随作品：删作品一起删，改 source/work_id 一起迁移。
		`CREATE TABLE IF NOT EXISTS work_save_paths (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			source TEXT NOT NULL DEFAULT 'dlsite',
			work_id TEXT NOT NULL,
			path TEXT NOT NULL,
			kind TEXT NOT NULL DEFAULT 'manual',
			label TEXT DEFAULT '',
			is_default INTEGER NOT NULL DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(source, work_id, path)
		)`,

		`CREATE INDEX IF NOT EXISTS idx_work_save_paths_work
			ON work_save_paths (source, work_id)`,
	}

	for _, query := range queries {
		if err := s.Execute(ctx, query); err != nil {
			return fmt.Errorf("初始化游戏库表失败: %w", err)
		}
	}

	// 旧库文件里 library_works 可能缺后补的列（launch_mode、hero_*、游玩统计三列、评分、play_status 等）。
	// CREATE TABLE IF NOT EXISTS 不会补列，所以这里显式迁移一次：
	// 一条 PRAGMA 查清现有列，只 ALTER 缺的那几列（每次读写都要走，别做成一列一次）。
	existing, added, err := s.ensureLibraryWorkColumns(ctx, libraryWorkColumns)
	if err != nil {
		return err
	}
	// 旧库的 game_path 语义搬进 monitor_path；只在本次刚补上 monitor_path 且旧列存在时执行一次。
	if _, ok := added["monitor_path"]; ok {
		if _, legacy := existing["game_path"]; legacy {
			if err := s.Execute(ctx,
				`UPDATE library_works SET monitor_path = game_path
				 WHERE TRIM(COALESCE(monitor_path, '')) = '' AND TRIM(COALESCE(game_path, '')) != ''`); err != nil {
				return fmt.Errorf("迁移旧游戏路径失败: %w", err)
			}
		}
	}
	return s.ensureCollectionTables(ctx)
}

// libraryColumn 是给旧库文件的 library_works 补的一列。
type libraryColumn struct {
	name string
	ddl  string
}

// libraryWorkColumns 是 library_works 需要补列的列清单（幂等）。
// 加新列时：这里的 ddl、上面的 CREATE TABLE、workColumns、rowToLibraryWork 四处一起改。
var libraryWorkColumns = []libraryColumn{
	{"game_folder", `ALTER TABLE library_works ADD COLUMN game_folder TEXT DEFAULT ''`},
	{"launch_mode", `ALTER TABLE library_works ADD COLUMN launch_mode TEXT DEFAULT ''`},
	{"monitor_path", `ALTER TABLE library_works ADD COLUMN monitor_path TEXT DEFAULT ''`},
	{"launch_path", `ALTER TABLE library_works ADD COLUMN launch_path TEXT DEFAULT ''`},
	{"launch_args", `ALTER TABLE library_works ADD COLUMN launch_args TEXT DEFAULT ''`},
	{"run_as_admin", `ALTER TABLE library_works ADD COLUMN run_as_admin INTEGER DEFAULT 0`},
	{"pre_launch_script", `ALTER TABLE library_works ADD COLUMN pre_launch_script TEXT DEFAULT ''`},
	{"post_exit_script", `ALTER TABLE library_works ADD COLUMN post_exit_script TEXT DEFAULT ''`},
	{"hero_dir", `ALTER TABLE library_works ADD COLUMN hero_dir TEXT DEFAULT ''`},
	{"hero_path", `ALTER TABLE library_works ADD COLUMN hero_path TEXT DEFAULT ''`},
	{"hero_abs_path", `ALTER TABLE library_works ADD COLUMN hero_abs_path TEXT DEFAULT ''`},
	{"hero_bytes", `ALTER TABLE library_works ADD COLUMN hero_bytes INTEGER DEFAULT 0`},
	{"hero_suffix", `ALTER TABLE library_works ADD COLUMN hero_suffix TEXT DEFAULT ''`},
	{"hero_url", `ALTER TABLE library_works ADD COLUMN hero_url TEXT DEFAULT ''`},
	{"quit_game_time_stamp", `ALTER TABLE library_works ADD COLUMN quit_game_time_stamp DATETIME DEFAULT ''`},
	{"last_launch_at", `ALTER TABLE library_works ADD COLUMN last_launch_at DATETIME DEFAULT ''`},
	{"play_time_total_seconds", `ALTER TABLE library_works ADD COLUMN play_time_total_seconds INTEGER DEFAULT 0`},
	// play_status 补列时给老记录直接填默认值「想玩」：状态必须选一个，历史记录也不该是空的。
	{"play_status", `ALTER TABLE library_works ADD COLUMN play_status TEXT DEFAULT 'wishlist'`},
	// 评分三列：
	//   - web_rating / web_rating_count 是网上抓来的缓存，会被重新抓取刷新；
	//   - user_rating 初始 0 = 没评价，只由用户点星写入，重抓不覆盖。
	{"web_rating", `ALTER TABLE library_works ADD COLUMN web_rating REAL DEFAULT 0`},
	{"web_rating_count", `ALTER TABLE library_works ADD COLUMN web_rating_count INTEGER DEFAULT 0`},
	{"user_rating", `ALTER TABLE library_works ADD COLUMN user_rating REAL DEFAULT 0`},
	// web_rating_checked_day 记上次成功查到好评率的本地自然日（YYYY-MM-DD），用于 Steam 好评率按自然日节流。
	// 补列时默认空串 = 老记录从没查过，第一次照样会去查一次（不会因为补列被永久跳过）。
	{"web_rating_checked_day", `ALTER TABLE library_works ADD COLUMN web_rating_checked_day TEXT DEFAULT ''`},
}

// ensureLibraryWorkColumns 给 library_works 补齐一批列（幂等）：先 PRAGMA 查有没有，没有才 ALTER。
//
// 为什么用 PRAGMA 先查再加列，而不是直接 ALTER 然后吃掉错误：
// 直接 ALTER 在每次读写前都会失败一次，靠字符串匹配错误码判断「字段已存在」
// 既脆弱又吵；PRAGMA table_info 是一次极快的内存查询，先把事实问清楚更稳。
// 并发首次读写时两个 goroutine 可能都判断"缺列"、都去 ALTER，后一个会报
// duplicate column —— 这种竞争按已存在处理即可。
func (s *SQLiteService) ensureLibraryWorkColumns(ctx context.Context, columns []libraryColumn) (map[string]struct{}, map[string]struct{}, error) {
	if s == nil || s.DB == nil {
		return nil, nil, fmt.Errorf("数据库未就绪")
	}
	rows, err := s.Query(ctx, `PRAGMA table_info(library_works)`)
	if err != nil {
		return nil, nil, fmt.Errorf("读取游戏库表结构失败: %w", err)
	}
	existing := make(map[string]struct{}, len(rows))
	for _, row := range rows {
		existing[textOf(row["name"])] = struct{}{}
	}
	added := make(map[string]struct{})
	for _, column := range columns {
		if _, ok := existing[column.name]; ok {
			continue
		}
		if err := s.Execute(ctx, column.ddl); err != nil {
			// 竞争窗口：另一个调用已经加上了这一列
			if strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
				continue
			}
			return existing, added, fmt.Errorf("为游戏库表添加 %s 列失败: %w", column.name, err)
		}
		added[column.name] = struct{}{}
	}
	return existing, added, nil
}

// FindLibraryWork 按（来源, 编号）查一条。
// **查不到返回 (nil, nil)** —— "没有缓存"是正常分支而非错误，调用方据此决定要不要联网抓。
func (s *SQLiteService) FindLibraryWork(ctx context.Context, source, workID string) (*model.LibraryWork, error) {
	if s == nil || s.DB == nil {
		return nil, nil
	}
	workID = normalizeWorkID(workID)
	if workID == "" {
		return nil, nil
	}
	if err := s.ensureLibraryTables(ctx); err != nil {
		return nil, err
	}

	row, err := s.QueryRow(ctx,
		`SELECT `+workColumns+` FROM library_works WHERE source = ? AND work_id = ?`,
		normalizeSource(source), workID)
	if err != nil {
		// QueryRow 查不到时返回"没有找到记录"，按无缓存处理
		if strings.Contains(err.Error(), "没有找到记录") {
			return nil, nil
		}
		return nil, fmt.Errorf("查询作品缓存失败: %w", err)
	}
	work := rowToLibraryWork(row)
	return &work, nil
}

// ListLibraryWorks 列出游戏库作品，最近入库的在前。
// source 传空串表示"所有来源"。
func (s *SQLiteService) ListLibraryWorks(ctx context.Context, source string) ([]model.LibraryWork, error) {
	if s == nil || s.DB == nil {
		return []model.LibraryWork{}, nil
	}
	if err := s.ensureLibraryTables(ctx); err != nil {
		return nil, err
	}

	query := `SELECT ` + workColumns + ` FROM library_works ORDER BY created_at DESC, id DESC`
	args := []interface{}{}
	if strings.TrimSpace(source) != "" {
		query = `SELECT ` + workColumns + ` FROM library_works WHERE source = ? ORDER BY created_at DESC, id DESC`
		args = append(args, normalizeSource(source))
	}

	rows, err := s.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("查询游戏库失败: %w", err)
	}

	works := make([]model.LibraryWork, 0, len(rows))
	for _, row := range rows {
		works = append(works, rowToLibraryWork(row))
	}

	// 标签顺带一次补齐：游戏库页要做标签筛选，逐个作品发一次 GetTags 会变成 N+1 次 IPC。
	// 这里整表读一次
	// work_tags / work_tag_edits 再在内存里分发，与 ListPlayTagCounts 同一套做法。
	//
	// 失败**不影响列表本身**：标签拿不到就不填（前端按"没有标签"处理），
	// 不该因为标签表读失败让整个游戏库打不开。
	if err := s.fillWorkTags(ctx, works); err != nil {
		return works, nil
	}
	return works, nil
}

// fillWorkTags 给一批作品补上 Tags（就地写回切片元素）。
//
// 口径与 ListPlayTagCounts 的注释**完全一致**（按作品二选一）：
//   - 整理过（work_tag_edits 有行）：只认 work_tags 那份，整理成空列表就是"没有标签"，
//     绝不回落到抓取标签 —— 否则用户在详情页删掉的抓取标签又会在筛选项里冒出来；
//   - 没整理过：raw_json.tags ∪ work_tags（后者是逐条加标签留下的用户标签）。
//
// 一次读两张表而不是按作品逐条查：作品量级是几十到几千，拼 IN 列表要处理参数上限，
// 整表读反而更简单也更快（两张表只装"用户动过标签的作品"）。
func (s *SQLiteService) fillWorkTags(ctx context.Context, works []model.LibraryWork) error {
	if s == nil || s.DB == nil || len(works) == 0 {
		return nil
	}
	if err := s.ensureWorkTagsTable(ctx); err != nil {
		return err
	}

	editRows, err := s.Query(ctx, `SELECT source, work_id FROM work_tag_edits`)
	if err != nil {
		return fmt.Errorf("读取标签标记失败: %w", err)
	}
	edited := make(map[string]struct{}, len(editRows))
	for _, row := range editRows {
		edited[sessionKey(textOf(row["source"]), textOf(row["work_id"]))] = struct{}{}
	}

	tagRows, err := s.Query(ctx, `SELECT source, work_id, tag FROM work_tags ORDER BY id ASC`)
	if err != nil {
		return fmt.Errorf("读取标签失败: %w", err)
	}
	saved := make(map[string][]string, len(tagRows))
	for _, row := range tagRows {
		key := sessionKey(textOf(row["source"]), textOf(row["work_id"]))
		saved[key] = append(saved[key], textOf(row["tag"]))
	}

	for i := range works {
		key := sessionKey(works[i].Source, works[i].WorkID)
		var tags []string
		if _, ok := edited[key]; ok {
			tags = tagList(saved[key])
		} else {
			tags = tagList(append(rawJSONTags(works[i].RawJSON), saved[key]...))
		}
		works[i].Tags = tags
	}
	return nil
}

// UpsertLibraryWork 写入或更新一条作品。
//
// 用 ON CONFLICT 而不是先查后写：抓取是幂等的，重复抓同一部作品就是"刷新它的缓存"，
// 而且这样不会因为并发/重试插出两行（UNIQUE(source, work_id) 兜底）。
// **不覆盖 cover_* 列**：封面是独立下载的，刷新元数据不该把已下好的图丢掉。
func (s *SQLiteService) UpsertLibraryWork(ctx context.Context, w *model.LibraryWork) error {
	if s == nil || s.DB == nil || w == nil {
		return nil
	}
	workID := normalizeWorkID(w.WorkID)
	if workID == "" {
		return fmt.Errorf("work_id 为空，无法入库")
	}
	source := normalizeSource(w.Source)
	if err := s.ensureLibraryTables(ctx); err != nil {
		return err
	}

	// quit_game_time_stamp 只在**首次入库**时写：初始值 = 添加时间。
	// ON CONFLICT 的 SET 里刻意不含它 —— 之后这一格只由 game 服务的启动/退出改写。
	quitAt := strings.TrimSpace(w.QuitGameTimeStamp)
	if quitAt == "" {
		quitAt = formatTimeStamp(time.Now())
	}

	// play_status 同理只在**首次入库**时写（默认「想玩」）：状态必须选一个，
	// 手动改过的状态不该因为重新抓取/重新入库被冲回默认值 —— 所以它也不在
	// ON CONFLICT 的 SET 里，改状态只走 SetPlayStatus。
	playStatus := NormalizePlayStatus(w.PlayStatus)

	query := `INSERT INTO library_works
		(source, work_id, name, maker, maker_id, series, series_id, work_type, age_rating,
		 release_date, cover_url, source_url, raw_json, fetched_at, quit_game_time_stamp, play_status,
		 web_rating, web_rating_count, web_rating_checked_day)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(source, work_id) DO UPDATE SET
			name = excluded.name,
			maker = excluded.maker,
			maker_id = excluded.maker_id,
			series = excluded.series,
			series_id = excluded.series_id,
			work_type = excluded.work_type,
			age_rating = excluded.age_rating,
			release_date = excluded.release_date,
			cover_url = excluded.cover_url,
			source_url = excluded.source_url,
			raw_json = excluded.raw_json,
			fetched_at = excluded.fetched_at,
			-- 网上缓存评分：只有本次抓到有效值（> 0）才覆盖；抓不到时保留库里旧值。
			web_rating = CASE WHEN excluded.web_rating > 0 THEN excluded.web_rating ELSE library_works.web_rating END,
			web_rating_count = CASE WHEN excluded.web_rating_count > 0 THEN excluded.web_rating_count ELSE library_works.web_rating_count END,
			-- 评分查询日期：只有本次带上非空日期才覆盖，空值保留库里旧日期。
			web_rating_checked_day = CASE WHEN excluded.web_rating_checked_day <> '' THEN excluded.web_rating_checked_day ELSE library_works.web_rating_checked_day END,
			updated_at = CURRENT_TIMESTAMP`

	if err := s.Execute(ctx, query,
		source, workID, w.Name, w.Maker, w.MakerID, w.Series, w.SeriesID,
		w.WorkType, w.AgeRating, w.ReleaseDate, w.CoverURL, w.SourceURL,
		w.RawJSON, w.FetchedAt, quitAt, playStatus,
		w.WebRating, w.WebRatingCount, strings.TrimSpace(w.WebRatingCheckedDay),
	); err != nil {
		return fmt.Errorf("写入作品失败: %w", err)
	}
	return nil
}

// DeleteLibraryWork 把一条作品连同它的封面下载记录、游戏启动位置一起删掉。
// 磁盘上的图片与游戏程序**不删** —— 那是用户自己的文件，库里删条记录不该顺手删文件。
func (s *SQLiteService) DeleteLibraryWork(ctx context.Context, source, workID string) error {
	if s == nil || s.DB == nil {
		return nil
	}
	workID = normalizeWorkID(workID)
	if workID == "" {
		return fmt.Errorf("work_id 为空")
	}
	source = normalizeSource(source)
	if err := s.ensureLibraryTables(ctx); err != nil {
		return err
	}

	if err := s.Execute(ctx,
		`DELETE FROM library_cover_files WHERE source = ? AND work_id = ?`, source, workID); err != nil {
		return fmt.Errorf("删除封面记录失败: %w", err)
	}
	if err := s.Execute(ctx,
		`DELETE FROM work_save_paths WHERE source = ? AND work_id = ?`, source, workID); err != nil {
		return fmt.Errorf("删除存档路径记录失败: %w", err)
	}
	if err := s.Execute(ctx,
		`DELETE FROM library_collection_works WHERE source = ? AND work_id = ?`, source, workID); err != nil {
		return fmt.Errorf("删除收藏库成员记录失败: %w", err)
	}
	if err := s.Execute(ctx,
		`DELETE FROM library_works WHERE source = ? AND work_id = ?`, source, workID); err != nil {
		return fmt.Errorf("删除作品失败: %w", err)
	}
	return nil
}

// ChangeLibraryWorkIdentity 把一条作品从旧 (source, work_id) 改键到新 (source, work_id)，
// 同时把同一作品的子表（封面记录 / 游玩日桶 / 游玩会话 / 用户标签 / 标签编辑标记）迁移到新键。
//
// 元数据列用 w 的最新值覆盖；**用户数据列保持原值**：
// cover_* / hero_* / monitor_path / launch_path / launch_mode / play_status / quit_game_time_stamp /
// last_launch_at / play_time_total_seconds / user_rating / created_at。
// 整个过程在一个事务里；目标键已存在时返回错误（调用方需先删除冲突记录）。
func (s *SQLiteService) ChangeLibraryWorkIdentity(ctx context.Context, oldSource, oldWorkID, newSource, newWorkID string, w *model.LibraryWork) error {
	if s == nil || s.DB == nil || w == nil {
		return fmt.Errorf("数据库未就绪")
	}
	oldSource = normalizeSource(oldSource)
	newSource = normalizeSource(newSource)
	oldWorkID = normalizeWorkID(oldWorkID)
	newWorkID = normalizeWorkID(newWorkID)
	if oldWorkID == "" || newWorkID == "" {
		return fmt.Errorf("作品编号不能为空")
	}
	if oldSource == newSource && oldWorkID == newWorkID {
		return fmt.Errorf("新旧数据源和编号相同")
	}
	if err := s.ensureLibraryTables(ctx); err != nil {
		return err
	}
	if err := s.ensureWorkTagsTable(ctx); err != nil {
		return err
	}
	oldRow, err := s.FindLibraryWork(ctx, oldSource, oldWorkID)
	if err != nil {
		return err
	}
	if oldRow == nil {
		return fmt.Errorf("原作品不存在")
	}
	target, err := s.FindLibraryWork(ctx, newSource, newWorkID)
	if err != nil {
		return err
	}
	if target != nil {
		return fmt.Errorf("目标键 (%s, %s) 已存在作品", newSource, newWorkID)
	}

	return s.Transaction(ctx, func(txCtx context.Context) error {
		// 元数据列换成新源结果；用户列保持库里的原值（不在 SET 里出现）
		if err := s.Execute(txCtx, `UPDATE library_works SET
			source = ?, work_id = ?, name = ?, maker = ?, maker_id = ?, series = ?, series_id = ?,
			work_type = ?, age_rating = ?, release_date = ?, cover_url = ?, source_url = ?,
			raw_json = ?, fetched_at = ?, web_rating = ?, web_rating_count = ?,
			web_rating_checked_day = ?, updated_at = CURRENT_TIMESTAMP
			WHERE source = ? AND work_id = ?`,
			newSource, newWorkID, w.Name, w.Maker, w.MakerID, w.Series, w.SeriesID,
			w.WorkType, w.AgeRating, w.ReleaseDate, w.CoverURL, w.SourceURL,
			w.RawJSON, w.FetchedAt, w.WebRating, w.WebRatingCount,
			strings.TrimSpace(w.WebRatingCheckedDay), oldSource, oldWorkID); err != nil {
			return fmt.Errorf("更新作品数据源失败: %w", err)
		}
		children := []string{
			`UPDATE library_cover_files SET source = ?, work_id = ? WHERE source = ? AND work_id = ?`,
			`UPDATE work_play_time SET source = ?, work_id = ? WHERE source = ? AND work_id = ?`,
			`UPDATE work_play_sessions SET source = ?, work_id = ? WHERE source = ? AND work_id = ?`,
			`UPDATE work_tags SET source = ?, work_id = ? WHERE source = ? AND work_id = ?`,
			`UPDATE work_tag_edits SET source = ?, work_id = ? WHERE source = ? AND work_id = ?`,
			`UPDATE work_save_paths SET source = ?, work_id = ? WHERE source = ? AND work_id = ?`,
		}
		for _, query := range children {
			if err := s.Execute(txCtx, query, newSource, newWorkID, oldSource, oldWorkID); err != nil {
				return fmt.Errorf("迁移作品关联数据失败: %w", err)
			}
		}
		if err := s.Execute(txCtx,
			`INSERT OR IGNORE INTO library_collection_works (collection_id, source, work_id)
			 SELECT collection_id, ?, ? FROM library_collection_works WHERE source = ? AND work_id = ?`,
			newSource, newWorkID, oldSource, oldWorkID); err != nil {
			return fmt.Errorf("迁移收藏库成员失败: %w", err)
		}
		if err := s.Execute(txCtx,
			`DELETE FROM library_collection_works WHERE source = ? AND work_id = ?`,
			oldSource, oldWorkID); err != nil {
			return fmt.Errorf("迁移收藏库成员失败: %w", err)
		}
		return nil
	})
}

// RecordCoverFile 记一次封面下载：先插一行下载记录，再把这个作品的
// cover_* 指针更新为最新文件。
//
// 作品不在库里时只插下载记录（UPDATE 影响 0 行）—— 调试页可能只下了张图、
// 没走游戏库的入库流程，这种情况不该凭空造一条作品。
func (s *SQLiteService) RecordCoverFile(ctx context.Context, f *model.CoverFile) error {
	if s == nil || s.DB == nil || f == nil {
		return nil
	}
	workID := normalizeWorkID(f.WorkID)
	if workID == "" {
		return nil
	}
	source := normalizeSource(f.Source)
	if err := s.ensureLibraryTables(ctx); err != nil {
		return err
	}

	insert := `INSERT INTO library_cover_files (source, work_id, dir, path, abs_path, bytes, suffix, cover_url)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`
	if err := s.Execute(ctx, insert, source, workID, f.Dir, f.Path, f.AbsPath, f.Bytes, f.Suffix, f.CoverURL); err != nil {
		return fmt.Errorf("记录封面文件失败: %w", err)
	}

	update := `UPDATE library_works SET
		cover_dir = ?, cover_path = ?, cover_abs_path = ?, cover_bytes = ?, cover_suffix = ?,
		updated_at = CURRENT_TIMESTAMP
		WHERE source = ? AND work_id = ?`
	if err := s.Execute(ctx, update, f.Dir, f.Path, f.AbsPath, f.Bytes, f.Suffix, source, workID); err != nil {
		return fmt.Errorf("更新作品封面指针失败: %w", err)
	}
	return nil
}

// ListCoverFiles 列出某个作品的所有封面落地记录（按下载顺序）。
//
// 从游戏库删除作品时要按这些记录逐个删磁盘文件：一次入库可能下过多次
// （重名会加 -2/-3），只删作品表里的最新指针会留下旧图。
func (s *SQLiteService) ListCoverFiles(ctx context.Context, source, workID string) ([]model.CoverFile, error) {
	if s == nil || s.DB == nil {
		return []model.CoverFile{}, nil
	}
	workID = normalizeWorkID(workID)
	if workID == "" {
		return []model.CoverFile{}, nil
	}
	if err := s.ensureLibraryTables(ctx); err != nil {
		return nil, err
	}

	rows, err := s.Query(ctx,
		`SELECT id, source, work_id, dir, path, abs_path, bytes, suffix, cover_url, created_at
		 FROM library_cover_files WHERE source = ? AND work_id = ? ORDER BY id ASC`,
		normalizeSource(source), workID)
	if err != nil {
		return nil, fmt.Errorf("查询封面记录失败: %w", err)
	}

	files := make([]model.CoverFile, 0, len(rows))
	for _, row := range rows {
		files = append(files, model.CoverFile{
			ID:        intOf(row["id"]),
			Source:    textOf(row["source"]),
			WorkID:    textOf(row["work_id"]),
			Dir:       textOf(row["dir"]),
			Path:      textOf(row["path"]),
			AbsPath:   textOf(row["abs_path"]),
			Bytes:     intOf(row["bytes"]),
			Suffix:    textOf(row["suffix"]),
			CoverURL:  textOf(row["cover_url"]),
			CreatedAt: timeOf(row["created_at"]),
		})
	}
	return files, nil
}

// ===== 游戏启动与监视位置 =====
//
// 位置是 library_works 上的一组列（不单开表）：一个库记录对应一份启动配置，
// 生命周期和这条记录绑在一起 —— 删库记录时自动消失，重新抓元数据时不会被 Upsert 覆盖。
//   - monitor_path：监视程序（.exe），用于运行状态、计时与截图提醒；
//   - launch_path：启动程序（exe / bat / cmd / lnk），空 = 与 monitor_path 相同；
//   - launch_args：可选启动参数；run_as_admin：是否以管理员身份启动；
//   - pre_launch_script / post_exit_script：可选启动前 / 退出后脚本。
//
// 旧库文件没有这些列，由 ensureLibraryWorkColumns 补齐；旧 game_path 迁移到 monitor_path。

// LaunchConfig 是一个作品的启动与监视配置。
type LaunchConfig struct {
	WorkID          string `json:"workId"`
	Mode            string `json:"mode"`
	LaunchPath      string `json:"launchPath"`
	LaunchArgs      string `json:"launchArgs"`
	MonitorPath     string `json:"monitorPath"`
	RunAsAdmin      bool   `json:"runAsAdmin"`
	PreLaunchScript string `json:"preLaunchScript"`
	PostExitScript  string `json:"postExitScript"`
}

// GetMonitorPath 读一个作品的监视程序位置；没有记录/还没设置时返回空串 + nil。
//
// 「没有设置」是正常状态（老库作品、只入了元数据还没指定程序），不是错误 ——
// 前端据此决定第一次点「游戏启动」时要不要弹系统文件框让用户选 exe。
func (s *SQLiteService) GetMonitorPath(ctx context.Context, source, workID string) (string, error) {
	if s == nil || s.DB == nil {
		return "", nil
	}
	workID = normalizeWorkID(workID)
	if workID == "" {
		return "", nil
	}
	if err := s.ensureLibraryTables(ctx); err != nil {
		return "", err
	}

	rows, err := s.Query(ctx,
		`SELECT monitor_path FROM library_works WHERE source = ? AND work_id = ?`,
		normalizeSource(source), workID)
	if err != nil {
		return "", fmt.Errorf("查询监视程序失败: %w", err)
	}
	if len(rows) == 0 {
		return "", nil
	}
	return strings.TrimSpace(textOf(rows[0]["monitor_path"])), nil
}

// SetMonitorPath 写入/更新一个作品的监视程序位置（幂等：重复设置就是覆盖那一格）。
//
// 只更新**已在游戏库里**的作品：库里没有这条记录时报错，而不是顺手插一条
// 只有路径的空壳（那会让游戏库网格里冒出一个没有名字/封面的作品）。
func (s *SQLiteService) SetMonitorPath(ctx context.Context, source, workID, path string) error {
	if s == nil || s.DB == nil {
		return fmt.Errorf("数据库未就绪")
	}
	workID = normalizeWorkID(workID)
	path = strings.TrimSpace(path)
	if workID == "" {
		return fmt.Errorf("work_id 为空，无法记录监视程序")
	}
	if path == "" {
		return fmt.Errorf("监视程序为空")
	}
	source = normalizeSource(source)
	if err := s.ensureLibraryTables(ctx); err != nil {
		return err
	}
	row, err := s.FindLibraryWork(ctx, source, workID)
	if err != nil {
		return err
	}
	if row == nil {
		return fmt.Errorf("作品 %s 不在游戏库中，无法记录监视程序（请先入库）", workID)
	}

	if err := s.Execute(ctx,
		`UPDATE library_works SET monitor_path = ?, updated_at = CURRENT_TIMESTAMP
		 WHERE source = ? AND work_id = ?`,
		path, source, workID); err != nil {
		return fmt.Errorf("记录监视程序失败: %w", err)
	}
	return nil
}

// GetLaunchConfig 读一个作品的启动配置；没有记录/未设置时返回零值（WorkID 为归一化编号）。
func (s *SQLiteService) GetLaunchConfig(ctx context.Context, source, workID string) (LaunchConfig, error) {
	workID = normalizeWorkID(workID)
	cfg := LaunchConfig{WorkID: workID}
	if s == nil || s.DB == nil || workID == "" {
		return cfg, nil
	}
	if err := s.ensureLibraryTables(ctx); err != nil {
		return cfg, err
	}
	rows, err := s.Query(ctx,
		`SELECT launch_mode, launch_path, launch_args, monitor_path, run_as_admin,
		        pre_launch_script, post_exit_script
		 FROM library_works WHERE source = ? AND work_id = ?`,
		normalizeSource(source), workID)
	if err != nil {
		return cfg, fmt.Errorf("查询启动配置失败: %w", err)
	}
	if len(rows) == 0 {
		return cfg, nil
	}
	row := rows[0]
	cfg.Mode = strings.ToLower(strings.TrimSpace(textOf(row["launch_mode"])))
	cfg.LaunchPath = strings.TrimSpace(textOf(row["launch_path"]))
	cfg.LaunchArgs = strings.TrimSpace(textOf(row["launch_args"]))
	cfg.MonitorPath = strings.TrimSpace(textOf(row["monitor_path"]))
	cfg.RunAsAdmin = intOf(row["run_as_admin"]) != 0
	cfg.PreLaunchScript = strings.TrimSpace(textOf(row["pre_launch_script"]))
	cfg.PostExitScript = strings.TrimSpace(textOf(row["post_exit_script"]))
	return cfg, nil
}

// SetLaunchConfig 覆盖写入一个作品的启动配置；只更新已在游戏库里的作品。
func (s *SQLiteService) SetLaunchConfig(ctx context.Context, source, workID string, cfg LaunchConfig) error {
	if s == nil || s.DB == nil {
		return fmt.Errorf("数据库未就绪")
	}
	workID = normalizeWorkID(workID)
	if workID == "" {
		return fmt.Errorf("work_id 为空，无法记录启动配置")
	}
	mode := strings.ToLower(strings.TrimSpace(cfg.Mode))
	if mode != "" && mode != LaunchModeSteam && mode != LaunchModeExe {
		return fmt.Errorf("不支持的启动方式: %q（只能是 steam / exe / 空）", cfg.Mode)
	}
	source = normalizeSource(source)
	if err := s.ensureLibraryTables(ctx); err != nil {
		return err
	}
	row, err := s.FindLibraryWork(ctx, source, workID)
	if err != nil {
		return err
	}
	if row == nil {
		return fmt.Errorf("作品 %s 不在游戏库中，无法记录启动配置（请先入库）", workID)
	}
	runAsAdmin := 0
	if cfg.RunAsAdmin {
		runAsAdmin = 1
	}
	if err := s.Execute(ctx,
		`UPDATE library_works
		 SET launch_mode = ?, launch_path = ?, launch_args = ?, monitor_path = ?,
		     run_as_admin = ?, pre_launch_script = ?, post_exit_script = ?, updated_at = CURRENT_TIMESTAMP
		 WHERE source = ? AND work_id = ?`,
		mode, strings.TrimSpace(cfg.LaunchPath), strings.TrimSpace(cfg.LaunchArgs),
		strings.TrimSpace(cfg.MonitorPath), runAsAdmin,
		strings.TrimSpace(cfg.PreLaunchScript), strings.TrimSpace(cfg.PostExitScript),
		source, workID); err != nil {
		return fmt.Errorf("记录启动配置失败: %w", err)
	}
	return nil
}

// GetGameFolder 读一个作品记录的游戏安装目录（game_folder）。
// 没设置时返回空串 + nil；本地存档扫描在 game_path 缺失或 exe 位于深层子目录时靠它找游戏根目录。
func (s *SQLiteService) GetGameFolder(ctx context.Context, source, workID string) (string, error) {
	if s == nil || s.DB == nil {
		return "", nil
	}
	workID = normalizeWorkID(workID)
	if workID == "" {
		return "", nil
	}
	if err := s.ensureLibraryTables(ctx); err != nil {
		return "", err
	}
	rows, err := s.Query(ctx,
		`SELECT game_folder FROM library_works WHERE source = ? AND work_id = ?`,
		normalizeSource(source), workID)
	if err != nil {
		return "", fmt.Errorf("查询游戏安装目录失败: %w", err)
	}
	if len(rows) == 0 {
		return "", nil
	}
	return strings.TrimSpace(textOf(rows[0]["game_folder"])), nil
}

// SetGameFolder 写入/更新一个作品的游戏安装目录（只更新已在库里的作品，口径同 SetMonitorPath）。
func (s *SQLiteService) SetGameFolder(ctx context.Context, source, workID, folder string) error {
	if s == nil || s.DB == nil {
		return fmt.Errorf("数据库未就绪")
	}
	workID = normalizeWorkID(workID)
	folder = strings.TrimSpace(folder)
	if workID == "" {
		return fmt.Errorf("work_id 为空，无法记录游戏安装目录")
	}
	if folder == "" {
		return fmt.Errorf("游戏安装目录为空")
	}
	source = normalizeSource(source)
	if err := s.ensureLibraryTables(ctx); err != nil {
		return err
	}
	row, err := s.FindLibraryWork(ctx, source, workID)
	if err != nil {
		return err
	}
	if row == nil {
		return fmt.Errorf("作品 %s 不在游戏库中，无法记录游戏安装目录（请先入库）", workID)
	}
	if err := s.Execute(ctx,
		`UPDATE library_works SET game_folder = ?, updated_at = CURRENT_TIMESTAMP
		 WHERE source = ? AND work_id = ?`,
		folder, source, workID); err != nil {
		return fmt.Errorf("记录游戏安装目录失败: %w", err)
	}
	return nil
}

// ===== 游戏启动方式 =====
//
// launch_mode 和 monitor_path / launch_path 同表同生命周期：空 = 没选过，按来源取默认值
// （steam 源默认走 steam://rungameid，其它源默认跑本地 exe）。

// GetLaunchMode 读一个作品的启动方式；没选过时返回空串 + nil（不是错误）。
func (s *SQLiteService) GetLaunchMode(ctx context.Context, source, workID string) (string, error) {
	if s == nil || s.DB == nil {
		return "", nil
	}
	workID = normalizeWorkID(workID)
	if workID == "" {
		return "", nil
	}
	if err := s.ensureLibraryTables(ctx); err != nil {
		return "", err
	}

	rows, err := s.Query(ctx,
		`SELECT launch_mode FROM library_works WHERE source = ? AND work_id = ?`,
		normalizeSource(source), workID)
	if err != nil {
		return "", fmt.Errorf("查询启动方式失败: %w", err)
	}
	if len(rows) == 0 {
		return "", nil
	}
	return strings.ToLower(strings.TrimSpace(textOf(rows[0]["launch_mode"]))), nil
}

// SetLaunchMode 写入/更新一个作品的启动方式（mode 只接受 steam / exe / 空串）。
//
// 与 SetMonitorPath 一样只更新**已在游戏库里**的作品：库里没有这条记录时报错，
// 不顺手插一条只有启动方式的空壳。
func (s *SQLiteService) SetLaunchMode(ctx context.Context, source, workID, mode string) error {
	if s == nil || s.DB == nil {
		return fmt.Errorf("数据库未就绪")
	}
	workID = normalizeWorkID(workID)
	mode = strings.ToLower(strings.TrimSpace(mode))
	if workID == "" {
		return fmt.Errorf("work_id 为空，无法记录启动方式")
	}
	if mode != "" && mode != LaunchModeSteam && mode != LaunchModeExe {
		return fmt.Errorf("不支持的启动方式: %q（只能是 steam / exe / 空）", mode)
	}
	source = normalizeSource(source)
	if err := s.ensureLibraryTables(ctx); err != nil {
		return err
	}
	row, err := s.FindLibraryWork(ctx, source, workID)
	if err != nil {
		return err
	}
	if row == nil {
		return fmt.Errorf("作品 %s 不在游戏库中，无法记录启动方式（请先入库）", workID)
	}

	if err := s.Execute(ctx,
		`UPDATE library_works SET launch_mode = ?, updated_at = CURRENT_TIMESTAMP
		 WHERE source = ? AND work_id = ?`,
		mode, source, workID); err != nil {
		return fmt.Errorf("记录启动方式失败: %w", err)
	}
	return nil
}

// GetPlayStatus 读一个作品的游玩状态。
// 库里没有这条记录或这一格是空的（老库刚补列）都返回默认值「想玩」。
func (s *SQLiteService) GetPlayStatus(ctx context.Context, source, workID string) (string, error) {
	if s == nil || s.DB == nil {
		return PlayStatusWishlist, nil
	}
	workID = normalizeWorkID(workID)
	if workID == "" {
		return PlayStatusWishlist, nil
	}
	if err := s.ensureLibraryTables(ctx); err != nil {
		return PlayStatusWishlist, err
	}
	rows, err := s.Query(ctx,
		`SELECT play_status FROM library_works WHERE source = ? AND work_id = ?`,
		normalizeSource(source), workID)
	if err != nil {
		return PlayStatusWishlist, fmt.Errorf("查询游玩状态失败: %w", err)
	}
	if len(rows) == 0 {
		return PlayStatusWishlist, nil
	}
	return NormalizePlayStatus(textOf(rows[0]["play_status"])), nil
}

// SetPlayStatus 写一个作品的游玩状态（hero 右上角那颗胶囊点选后调用）。
//
// 与 SetLaunchMode / SetMonitorPath 同一条原则：只更新**已在游戏库里**的作品，
// 库里没有就报错 —— 不顺手插一条只有状态的空壳记录（前端也按"未入库不显示胶囊"挡掉）。
// 非法取值不报错而是归一化成「想玩」（NormalizePlayStatus 的语义，见那里注释）。
func (s *SQLiteService) SetPlayStatus(ctx context.Context, source, workID, status string) (string, error) {
	if s == nil || s.DB == nil {
		return "", fmt.Errorf("数据库未就绪")
	}
	workID = normalizeWorkID(workID)
	if workID == "" {
		return "", fmt.Errorf("work_id 为空，无法记录游玩状态")
	}
	source = normalizeSource(source)
	if err := s.ensureLibraryTables(ctx); err != nil {
		return "", err
	}
	row, err := s.FindLibraryWork(ctx, source, workID)
	if err != nil {
		return "", err
	}
	if row == nil {
		return "", fmt.Errorf("作品 %s 不在游戏库中，无法记录游玩状态（请先入库）", workID)
	}

	normalized := NormalizePlayStatus(status)
	if err := s.Execute(ctx,
		`UPDATE library_works SET play_status = ?, updated_at = CURRENT_TIMESTAMP
		 WHERE source = ? AND work_id = ?`,
		normalized, source, workID); err != nil {
		return "", fmt.Errorf("记录游玩状态失败: %w", err)
	}
	return normalized, nil
}

// ===== 评分 =====
//
// 评分分两份：
//   - 网上缓存评价（web_rating / web_rating_count）由入库/重新抓取写，见 UpsertLibraryWork；
//   - 用户评价（user_rating）只走 SetUserRating，重新抓取永远不碰它。

// UserRatingValues 是用户评价允许的取值：0（没有评价）+ 0.5 ~ 5 每一档。
// 取值为半星粒度（与网上评分的显示口径一致）。
const (
	// UserRatingMax 用户评价上限（5 星）
	UserRatingMax = 5.0
	// UserRatingStep 最小刻度（半星）
	UserRatingStep = 0.5
)

// SetWebRating 只更新网上缓存评分两列（不动 raw_json、不动用户评价）。
// 打开详情页时如果 raw_json 里已有商店评分而库里还是 0，用这里补写一次；抓到的值与库里不一致时也走这里。
// 作品不在库里时不报错：Fetch 是只读路径，没入库的作品本来就该什么都不写。
func (s *SQLiteService) SetWebRating(ctx context.Context, source, workID string, rating float64, count int64) error {
	if s == nil || s.DB == nil {
		return nil
	}
	workID = normalizeWorkID(workID)
	if workID == "" {
		return fmt.Errorf("work_id 为空，无法记录网上评分")
	}
	if err := s.ensureLibraryTables(ctx); err != nil {
		return err
	}
	if err := s.Execute(ctx,
		`UPDATE library_works SET web_rating = ?, web_rating_count = ?, updated_at = CURRENT_TIMESTAMP
		 WHERE source = ? AND work_id = ?`,
		rating, count, normalizeSource(source), workID); err != nil {
		return fmt.Errorf("记录网上评分失败: %w", err)
	}
	return nil
}

// SaveWebRating 把网上缓存评分与这次成功查询的本地自然日**一次性**写进同一行。
// 分数与日期绑在同一个 UPDATE 里：要么两列一起更新，要么都没更新，
// 不会出现「今天已经查过、但分数还是 0」的中间态（那样按自然日节流的闸门会一整天不再请求）。
// 作品不在库里时不报错（UPDATE 影响 0 行）：Fetch 是只读路径；入库时 storeSteamWork 会把 Day 一起写进新行。
func (s *SQLiteService) SaveWebRating(ctx context.Context, source, workID string, rating float64, count int64, day string) error {
	if s == nil || s.DB == nil {
		return nil
	}
	workID = normalizeWorkID(workID)
	if workID == "" {
		return fmt.Errorf("work_id 为空，无法记录网上评分")
	}
	if err := s.ensureLibraryTables(ctx); err != nil {
		return err
	}
	// day 为空表示"这次不算一次成功的按日查询"（只有分数、没有节流语义）：
	// 那种情况下不去冲掉库里已有的日期，保持该格原有的语义。
	query := `UPDATE library_works
		SET web_rating = ?, web_rating_count = ?, updated_at = CURRENT_TIMESTAMP
		WHERE source = ? AND work_id = ?`
	args := []any{rating, count, normalizeSource(source), workID}
	if trimmed := strings.TrimSpace(day); trimmed != "" {
		query = `UPDATE library_works
			SET web_rating = ?, web_rating_count = ?, web_rating_checked_day = ?, updated_at = CURRENT_TIMESTAMP
			WHERE source = ? AND work_id = ?`
		args = []any{rating, count, trimmed, normalizeSource(source), workID}
	}
	if err := s.Execute(ctx, query, args...); err != nil {
		return fmt.Errorf("记录网上评分失败: %w", err)
	}
	return nil
}

// GetWebRatingState 一次读出网上评分与上次成功查询日期，给节流闸门用。
// 闸门判据需要**同时**看两列（分数有没有、日期是不是今天）；一次读出避免两次读之间被另一处写改掉。
// 作品不在库里返回全零 + nil（= 没查过、也没有分），不当作错误。
func (s *SQLiteService) GetWebRatingState(ctx context.Context, source, workID string) (rating float64, count int64, day string, err error) {
	if s == nil || s.DB == nil {
		return 0, 0, "", nil
	}
	workID = normalizeWorkID(workID)
	if workID == "" {
		return 0, 0, "", nil
	}
	if err := s.ensureLibraryTables(ctx); err != nil {
		return 0, 0, "", err
	}
	rows, err := s.Query(ctx,
		`SELECT web_rating, web_rating_count, web_rating_checked_day
		 FROM library_works WHERE source = ? AND work_id = ?`,
		normalizeSource(source), workID)
	if err != nil {
		return 0, 0, "", fmt.Errorf("查询网上评分状态失败: %w", err)
	}
	if len(rows) == 0 {
		return 0, 0, "", nil
	}
	return floatOf(rows[0]["web_rating"]), intOf(rows[0]["web_rating_count"]),
		strings.TrimSpace(textOf(rows[0]["web_rating_checked_day"])), nil
}

// SetWebRatingCheckedDay 记下这个作品的网上好评率是哪一天成功查到的（library_works.web_rating_checked_day，Steam 好评率按自然日节流用）。
// 只写这一列、**不碰 web_rating**：调用方可能先用 SetWebRating 落分，
// 也可能这次的值与库里相同（不需要改分）但只要查询成功就该记日期 —— 两件事拆开才不会互相牵连。
// 同理不动 updated_at：那一列是界面上显示的入库时间，一次自动查询不该让它跳动。
// 作品不在库里时不报错（UPDATE 影响 0 行）：Fetch 是只读路径。
func (s *SQLiteService) SetWebRatingCheckedDay(ctx context.Context, source, workID, day string) error {
	if s == nil || s.DB == nil {
		return nil
	}
	workID = normalizeWorkID(workID)
	if workID == "" {
		return fmt.Errorf("work_id 为空，无法记录评分查询日期")
	}
	if err := s.ensureLibraryTables(ctx); err != nil {
		return err
	}
	if err := s.Execute(ctx,
		`UPDATE library_works SET web_rating_checked_day = ?
		 WHERE source = ? AND work_id = ?`,
		strings.TrimSpace(day), normalizeSource(source), workID); err != nil {
		return fmt.Errorf("记录评分查询日期失败: %w", err)
	}
	return nil
}

// GetWebRatingCheckedDay 读上次成功查到网上好评率的本地自然日（空串 = 从没成功查过）。
// 闸门（internal/service/library_service.go 的 shouldQuerySteamRating）在每次入库/刷新时都要问一次，
// 而 FindLibraryWork 会把整份 raw_json 一起搬出来，所以单独提供只读日期的方法。
// 作品不在库里返回 ("", nil)：没入库 = 没查过，这是正常分支而非错误。
func (s *SQLiteService) GetWebRatingCheckedDay(ctx context.Context, source, workID string) (string, error) {
	if s == nil || s.DB == nil {
		return "", nil
	}
	workID = normalizeWorkID(workID)
	if workID == "" {
		return "", nil
	}
	if err := s.ensureLibraryTables(ctx); err != nil {
		return "", err
	}
	rows, err := s.Query(ctx,
		`SELECT web_rating_checked_day FROM library_works WHERE source = ? AND work_id = ?`,
		normalizeSource(source), workID)
	if err != nil {
		return "", fmt.Errorf("查询评分查询日期失败: %w", err)
	}
	if len(rows) == 0 {
		return "", nil
	}
	return strings.TrimSpace(textOf(rows[0]["web_rating_checked_day"])), nil
}

// NormalizeUserRating 把任意分数收拢到「0 或 0.5 的整数倍、且不超过 5」。
// 0 表示没有评价，所以负数与非法值一律回到 0。
func NormalizeUserRating(value float64) float64 {
	if value <= 0 {
		return 0
	}
	if value > UserRatingMax {
		value = UserRatingMax
	}
	// 四舍五入到最近的半星档，避免前端传上来 3.7000001 这种浮点残渣
	return float64(int(value/UserRatingStep+0.5)) * UserRatingStep
}

// SetUserRating 写一个作品的**用户自定义评价**（0 = 清空评价）。
//
// 与 SetPlayStatus / SetMonitorPath 同一条原则：只更新**已在游戏库里**的作品，
// 库里没有就报错 —— 用户评价跟着库记录走，不凭空造空壳行。
// 返回归一化后的分值（前端据此校正星星）。
func (s *SQLiteService) SetUserRating(ctx context.Context, source, workID string, rating float64) (float64, error) {
	if s == nil || s.DB == nil {
		return 0, fmt.Errorf("数据库未就绪")
	}
	workID = normalizeWorkID(workID)
	if workID == "" {
		return 0, fmt.Errorf("work_id 为空，无法记录用户评价")
	}
	source = normalizeSource(source)
	if err := s.ensureLibraryTables(ctx); err != nil {
		return 0, err
	}
	row, err := s.FindLibraryWork(ctx, source, workID)
	if err != nil {
		return 0, err
	}
	if row == nil {
		return 0, fmt.Errorf("作品 %s 不在游戏库中，无法记录用户评价（请先入库）", workID)
	}

	normalized := NormalizeUserRating(rating)
	if err := s.Execute(ctx,
		`UPDATE library_works SET user_rating = ?, updated_at = CURRENT_TIMESTAMP
		 WHERE source = ? AND work_id = ?`,
		normalized, source, workID); err != nil {
		return 0, fmt.Errorf("记录用户评价失败: %w", err)
	}
	return normalized, nil
}

// ===== 游玩统计（quitGameTimeStamp / lastLaunchAt / playTimeTotalSeconds）=====
//
// 三列都在 library_works 上（与 monitor_path / launch_mode 同一个思路：生命周期跟着
// 库记录走，Upsert 刷新元数据不会碰它们）。日桶另起 work_play_time。
//
// 语义：
//   - quit_game_time_stamp：入库时 = 添加时间；启动时临时写成启动时间（计时起点）；
//     退出时写成真正的退出时间 —— 退出那格与启动那格相减就是本次游玩时长；
//   - last_launch_at：上一次启动时间，启动时写、退出后保留（动作栏显示它）；
//   - play_time_total_seconds：累计运行总时长（秒）。

// GamePlayStats 是一个作品的动作栏要显示的游玩统计（全从库里读）。
type GamePlayStats struct {
	QuitGameTimeStamp    time.Time
	LastLaunchAt         time.Time
	PlayTimeTotalSeconds int64
}

// GetGamePlayStats 读一个作品的游玩统计；没入过库/没有记录时返回零值 + nil。
//
// quit 这一格在**老库记录**里是空的（列是后补的）：按「初始值为添加时间」的语义，
// 这里回落到 created_at，而不是返回零值。
func (s *SQLiteService) GetGamePlayStats(ctx context.Context, source, workID string) (GamePlayStats, error) {
	var stats GamePlayStats
	if s == nil || s.DB == nil {
		return stats, nil
	}
	workID = normalizeWorkID(workID)
	if workID == "" {
		return stats, nil
	}
	if err := s.ensureLibraryTables(ctx); err != nil {
		return stats, err
	}

	rows, err := s.Query(ctx,
		`SELECT quit_game_time_stamp, last_launch_at, play_time_total_seconds, created_at
		 FROM library_works WHERE source = ? AND work_id = ?`,
		normalizeSource(source), workID)
	if err != nil {
		return stats, fmt.Errorf("查询游玩统计失败: %w", err)
	}
	if len(rows) == 0 {
		return stats, nil
	}

	stats.QuitGameTimeStamp = timeOf(rows[0]["quit_game_time_stamp"])
	if stats.QuitGameTimeStamp.IsZero() {
		stats.QuitGameTimeStamp = timeOf(rows[0]["created_at"])
	}
	stats.LastLaunchAt = timeOf(rows[0]["last_launch_at"])
	stats.PlayTimeTotalSeconds = intOf(rows[0]["play_time_total_seconds"])
	return stats, nil
}

// MarkGameLaunched 记录这个作品刚刚启动：quit 与 lastLaunchAt 都写成启动时间。
// 启动这一格就是本次的计时起点；应用中途被杀掉时，下次也能从这一格恢复计时
// （internal/service/game/game_service.go 里 quit == lastLaunchAt 即「还在跑」）。
// 注意：不动 updated_at，那一列被界面当作入库时间显示，启动游戏不该改它。
func (s *SQLiteService) MarkGameLaunched(ctx context.Context, source, workID string, at time.Time) error {
	if s == nil || s.DB == nil {
		return fmt.Errorf("数据库未就绪")
	}
	workID = normalizeWorkID(workID)
	if workID == "" {
		return fmt.Errorf("work_id 为空，无法记录启动时间")
	}
	if err := s.ensureLibraryTables(ctx); err != nil {
		return err
	}
	if err := s.Execute(ctx,
		`UPDATE library_works SET quit_game_time_stamp = ?, last_launch_at = ?
		 WHERE source = ? AND work_id = ?`,
		formatTimeStamp(at), formatTimeStamp(at), normalizeSource(source), workID); err != nil {
		return fmt.Errorf("记录游戏启动时间失败: %w", err)
	}
	return nil
}

// RecordGameSession 结算一次游戏会话：更新退出时间、累计总时长、并按天累加日桶。
// seconds 与 days 由 game 服务算好（它负责"跨午夜切到第二天"的规则）。
// 额外写一行 work_play_sessions（一次启动到退出 = 一行区间），供数据分析页做「游玩次数 / 时段分布 / 最长一次」。
// 注意：区间写入在账本事务之外单独执行，失败只让本次调用返回错误，不回滚总时长与日桶。
func (s *SQLiteService) RecordGameSession(
	ctx context.Context,
	source, workID string,
	quitAt time.Time,
	seconds int64,
	days []model.PlayTimeDay,
) error {
	return s.RecordGameSessionSpan(ctx, source, workID, time.Time{}, quitAt, seconds, days)
}

// RecordGameSessionSpan 带**起点**的结算：额外把 [startedAt, quitAt] 记进 work_play_sessions。
//
// startedAt 传零值时只写账本（总时长 + 日桶），不写会话行 —— 老调用方
// （以及"起点已经无从考证"的恢复会话）走这条路，界面上表现为"这段有时长没有次数"。
func (s *SQLiteService) RecordGameSessionSpan(
	ctx context.Context,
	source, workID string,
	startedAt, quitAt time.Time,
	seconds int64,
	days []model.PlayTimeDay,
) error {
	if s == nil || s.DB == nil {
		return fmt.Errorf("数据库未就绪")
	}
	workID = normalizeWorkID(workID)
	if workID == "" {
		return fmt.Errorf("work_id 为空，无法记录游玩时长")
	}
	if seconds < 0 {
		seconds = 0
	}
	src := normalizeSource(source)
	if err := s.ensureLibraryTables(ctx); err != nil {
		return err
	}

	err := s.Transaction(ctx, func(ctx context.Context) error {
		if err := s.Execute(ctx,
			`UPDATE library_works
			 SET quit_game_time_stamp = ?, play_time_total_seconds = play_time_total_seconds + ?
			 WHERE source = ? AND work_id = ?`,
			formatTimeStamp(quitAt), seconds, src, workID); err != nil {
			return fmt.Errorf("记录游戏退出时间失败: %w", err)
		}
		for _, day := range days {
			day.Day = strings.TrimSpace(day.Day)
			if day.Day == "" || day.Seconds <= 0 {
				continue
			}
			if err := s.Execute(ctx,
				`INSERT INTO work_play_time (source, work_id, day, seconds) VALUES (?, ?, ?, ?)
				 ON CONFLICT(source, work_id, day) DO UPDATE SET
					seconds = work_play_time.seconds + excluded.seconds,
					updated_at = CURRENT_TIMESTAMP`,
				src, workID, day.Day, day.Seconds); err != nil {
				return fmt.Errorf("累加 %s 的游玩时长失败: %w", day.Day, err)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	// 会话区间：单独一步、在账本事务之外执行，失败只让本次调用返回错误（见函数注释）。
	if seconds > 0 && !startedAt.IsZero() && quitAt.After(startedAt) {
		if err := s.Execute(ctx,
			`INSERT INTO work_play_sessions (source, work_id, started_at, ended_at, seconds)
			 VALUES (?, ?, ?, ?, ?)`,
			src, workID, formatTimeStamp(startedAt), formatTimeStamp(quitAt), seconds); err != nil {
			return fmt.Errorf("记录游玩区间失败: %w", err)
		}
	}
	return nil
}

// ListPlayTimeDays 列出某个作品按天的游玩时长（日期升序）。
// 动作栏只显示总时长，日桶留给「游戏统计」页做趋势。
func (s *SQLiteService) ListPlayTimeDays(ctx context.Context, source, workID string) ([]model.PlayTimeDay, error) {
	days := []model.PlayTimeDay{}
	if s == nil || s.DB == nil {
		return days, nil
	}
	workID = normalizeWorkID(workID)
	if workID == "" {
		return days, nil
	}
	if err := s.ensureLibraryTables(ctx); err != nil {
		return nil, err
	}
	rows, err := s.Query(ctx,
		`SELECT day, seconds FROM work_play_time WHERE source = ? AND work_id = ? ORDER BY day ASC`,
		normalizeSource(source), workID)
	if err != nil {
		return nil, fmt.Errorf("查询每日游玩时长失败: %w", err)
	}
	for _, row := range rows {
		days = append(days, model.PlayTimeDay{
			Day:     textOf(row["day"]),
			Seconds: intOf(row["seconds"]),
		})
	}
	return days, nil
}

// ===== hero 大图缓存 =====
//
// 一个作品只留当前这一张：换图时 game/library 服务会把旧文件删掉再写新指针。
// 只更新**已在游戏库里**的作品；未入库的作品也可能缓存过 hero（文件在 covers/），
// 那种情况 UPDATE 影响 0 行，不算错误。

// SetWorkHeroImage 记录一个作品的 hero 图落地位置（目录 / 相对路径 / 绝对路径都写）。
func (s *SQLiteService) SetWorkHeroImage(ctx context.Context, source, workID string, rec *model.HeroImageFile) error {
	if s == nil || s.DB == nil {
		return fmt.Errorf("数据库未就绪")
	}
	workID = normalizeWorkID(workID)
	if workID == "" || rec == nil {
		return nil
	}
	if err := s.ensureLibraryTables(ctx); err != nil {
		return err
	}
	if err := s.Execute(ctx,
		`UPDATE library_works SET
			hero_dir = ?, hero_path = ?, hero_abs_path = ?, hero_bytes = ?, hero_suffix = ?, hero_url = ?
		 WHERE source = ? AND work_id = ?`,
		rec.Dir, rec.Path, rec.AbsPath, rec.Bytes, rec.Suffix, rec.URL,
		normalizeSource(source), workID); err != nil {
		return fmt.Errorf("记录 hero 图位置失败: %w", err)
	}
	return nil
}

// ClearWorkHeroImage 清掉一个作品的 hero 指针（文件删除失败时也不影响库状态）。
func (s *SQLiteService) ClearWorkHeroImage(ctx context.Context, source, workID string) error {
	if s == nil || s.DB == nil {
		return fmt.Errorf("数据库未就绪")
	}
	workID = normalizeWorkID(workID)
	if workID == "" {
		return nil
	}
	if err := s.ensureLibraryTables(ctx); err != nil {
		return err
	}
	return s.Execute(ctx,
		`UPDATE library_works SET
			hero_dir = '', hero_path = '', hero_abs_path = '', hero_bytes = 0, hero_suffix = '', hero_url = ''
		 WHERE source = ? AND work_id = ?`,
		normalizeSource(source), workID)
}

// ===== 行 → 结构体 =====

// rowToLibraryWork 把一行 map 摊成 LibraryWork。
// SQLite 驱动返回的 TEXT 是 string、INTEGER 是 int64、DATETIME 是 time.Time；
// 但可空列可能是 nil，所以逐列做安全取值（直接类型断言会在空列上 panic）。
func rowToLibraryWork(row map[string]interface{}) model.LibraryWork {
	return model.LibraryWork{
		Source:          textOf(row["source"]),
		WorkID:          textOf(row["work_id"]),
		Name:            textOf(row["name"]),
		Maker:           textOf(row["maker"]),
		MakerID:         textOf(row["maker_id"]),
		Series:          textOf(row["series"]),
		SeriesID:        textOf(row["series_id"]),
		WorkType:        textOf(row["work_type"]),
		AgeRating:       textOf(row["age_rating"]),
		ReleaseDate:     textOf(row["release_date"]),
		CoverURL:        textOf(row["cover_url"]),
		SourceURL:       textOf(row["source_url"]),
		RawJSON:         textOf(row["raw_json"]),
		FetchedAt:       textOf(row["fetched_at"]),
		CoverDir:        textOf(row["cover_dir"]),
		CoverPath:       textOf(row["cover_path"]),
		CoverAbsPath:    textOf(row["cover_abs_path"]),
		CoverBytes:      intOf(row["cover_bytes"]),
		CoverSuffix:     textOf(row["cover_suffix"]),
		MonitorPath:     textOf(row["monitor_path"]),
		GameFolder:      textOf(row["game_folder"]),
		LaunchMode:      strings.ToLower(strings.TrimSpace(textOf(row["launch_mode"]))),
		LaunchPath:      textOf(row["launch_path"]),
		LaunchArgs:      textOf(row["launch_args"]),
		RunAsAdmin:      intOf(row["run_as_admin"]) != 0,
		PreLaunchScript: textOf(row["pre_launch_script"]),
		PostExitScript:  textOf(row["post_exit_script"]),
		PlayStatus:      NormalizePlayStatus(textOf(row["play_status"])),
		HeroDir:         textOf(row["hero_dir"]),
		HeroPath:        textOf(row["hero_path"]),
		HeroAbsPath:     textOf(row["hero_abs_path"]),
		HeroBytes:       intOf(row["hero_bytes"]),
		HeroSuffix:      textOf(row["hero_suffix"]),
		HeroURL:         textOf(row["hero_url"]),

		QuitGameTimeStamp:    textOf(row["quit_game_time_stamp"]),
		LastLaunchAt:         textOf(row["last_launch_at"]),
		PlayTimeTotalSeconds: intOf(row["play_time_total_seconds"]),

		WebRating:      floatOf(row["web_rating"]),
		WebRatingCount: intOf(row["web_rating_count"]),
		UserRating:     floatOf(row["user_rating"]),

		// 上次成功查到网上好评率的本地自然日（节流用）。
		// 注意：行是「列名 → 值」的 map，取哪个列靠这里的键名而不是位置，
		// 所以新列只要出现在 workColumns 里就不会串位；漏写这里则静默变成空串。
		WebRatingCheckedDay: strings.TrimSpace(textOf(row["web_rating_checked_day"])),

		CreatedAt: timeOf(row["created_at"]),
		UpdatedAt: timeOf(row["updated_at"]),
	}
}

func textOf(v interface{}) string {
	switch value := v.(type) {
	case string:
		return value
	case []byte:
		return string(value)
	case nil:
		return ""
	default:
		return fmt.Sprint(value)
	}
}

func intOf(v interface{}) int64 {
	switch value := v.(type) {
	case int64:
		return value
	case int:
		return int64(value)
	case float64:
		return int64(value)
	default:
		return 0
	}
}

// floatOf 把行里的 REAL 列转成 float64（评分列用；老库没有这一列时是 nil → 0）。
// 驱动对 REAL 列可能给 float64 / int64 / 字符串，都认；其它情况按 0 处理。
func floatOf(v interface{}) float64 {
	switch value := v.(type) {
	case float64:
		return value
	case int64:
		return float64(value)
	case int:
		return float64(value)
	case string:
		if parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64); err == nil {
			return parsed
		}
		return 0
	default:
		return 0
	}
}

// timeOf 把行里的时间列转成 time.Time。
// 驱动对 DATETIME 列可能给 time.Time，也可能给字符串，所以两种都认；
// 新写入的时间戳统一是 RFC3339（带本地时区），老数据是 CURRENT_TIMESTAMP
// 的 CURRENT_TIMESTAMP 文本（UTC）。
func timeOf(v interface{}) time.Time {
	switch value := v.(type) {
	case time.Time:
		return value
	case string:
		return parseTimeStamp(value)
	}
	return time.Time{}
}

// parseTimeStamp 解析库里存的时间戳文本；认不出来返回零值。
func parseTimeStamp(text string) time.Time {
	text = strings.TrimSpace(text)
	if text == "" {
		return time.Time{}
	}
	// RFC3339(Nano) 是本项目自己写的格式；后面几个兼容 CURRENT_TIMESTAMP /
	// modernc 驱动可能带回来的其它写法。
	for _, layout := range []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05.999999999",
		"2006-01-02 15:04:05",
		"2006-01-02",
	} {
		if parsed, err := time.Parse(layout, text); err == nil {
			return parsed
		}
	}
	return time.Time{}
}

// formatTimeStamp 把时间写成 RFC3339（**带本地时区**），与前端 new Date() 的口径一致。
// 零值写空串 —— 界面上"没有这个时间"比 0001-01-01 更好判断。
func formatTimeStamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.RFC3339)
}

// ===== 作品标签 =====
//
// 两张表都惰性创建，且都刻意不挂在 library_works 上（外键/同一行）：作品库详情页
// 可以打开一个还没入库的作品，用户在那里整理的标签也要能存下来 —— 标签的归属是
// 「来源 + 编号」，和"是否已入库"无关。
//
//   - work_tags      —— 标签行，id 递增 = 保存时的顺序；
//   - work_tag_edits —— 「这个作品的标签被用户整份改写过」的标记（每作品一行）。
//
// 需要标记：整份改写后 work_tags 里存的就是权威列表；但"用户把标签全删光"
// 同样会让 work_tags 变空，光看行数分不清「从没整理过」与「整理成空列表」——
// 前者要拿抓取来的 tags 当前置内容，后者必须显示为空。

// ensureWorkTagsTable 惰性建表（幂等）。
func (s *SQLiteService) ensureWorkTagsTable(ctx context.Context) error {
	if s == nil || s.DB == nil {
		return fmt.Errorf("数据库未就绪")
	}
	queries := []string{
		`CREATE TABLE IF NOT EXISTS work_tags (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			source TEXT NOT NULL DEFAULT 'dlsite',
			work_id TEXT NOT NULL,
			tag TEXT NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(source, work_id, tag)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_work_tags_work ON work_tags (source, work_id)`,
		`CREATE TABLE IF NOT EXISTS work_tag_edits (
			source TEXT NOT NULL,
			work_id TEXT NOT NULL,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			PRIMARY KEY (source, work_id)
		)`,
	}
	for _, query := range queries {
		if err := s.Execute(ctx, query); err != nil {
			return fmt.Errorf("初始化作品标签表失败: %w", err)
		}
	}
	return nil
}

// ListWorkTags 列出某个作品的标签（按保存顺序，即 work_tags.id 递增）。
func (s *SQLiteService) ListWorkTags(ctx context.Context, source, workID string) ([]string, error) {
	if s == nil || s.DB == nil {
		return []string{}, nil
	}
	workID = normalizeWorkID(workID)
	if workID == "" {
		return []string{}, nil
	}
	if err := s.ensureWorkTagsTable(ctx); err != nil {
		return nil, err
	}
	rows, err := s.Query(ctx,
		`SELECT tag FROM work_tags WHERE source = ? AND work_id = ? ORDER BY id ASC`,
		normalizeSource(source), workID)
	if err != nil {
		return nil, fmt.Errorf("查询作品标签失败: %w", err)
	}
	tags := make([]string, 0, len(rows))
	for _, row := range rows {
		if tag, ok := row["tag"].(string); ok && tag != "" {
			tags = append(tags, tag)
		}
	}
	return tags, nil
}

// SaveWorkTags 用整份列表**覆盖**某个作品的标签（用户点「保存」时才走这里）：
// 先清空、再按顺序插入、最后记一行"已改写"标记 —— 三步在同一个事务里，
// 中途失败不会留下半份标签、也不会出现"标记了但其实没写进去"的状态。
//
// 传空列表是合法操作（用户把标签全删光）：work_tags 清空但标记保留，表示
// "这个作品的标签就是空"，而不是"从没整理过"。
func (s *SQLiteService) SaveWorkTags(ctx context.Context, source, workID string, tags []string) error {
	if s == nil || s.DB == nil {
		return fmt.Errorf("数据库未就绪")
	}
	workID = normalizeWorkID(workID)
	if workID == "" {
		return fmt.Errorf("作品编号为空")
	}
	if err := s.ensureWorkTagsTable(ctx); err != nil {
		return err
	}
	src := normalizeSource(source)
	return s.Transaction(ctx, func(ctx context.Context) error {
		if err := s.Execute(ctx,
			`DELETE FROM work_tags WHERE source = ? AND work_id = ?`, src, workID); err != nil {
			return fmt.Errorf("清空旧标签失败: %w", err)
		}
		for _, tag := range tags {
			tag = strings.TrimSpace(tag)
			if tag == "" {
				continue
			}
			if err := s.Execute(ctx,
				`INSERT OR IGNORE INTO work_tags (source, work_id, tag) VALUES (?, ?, ?)`,
				src, workID, tag); err != nil {
				return fmt.Errorf("写入标签失败: %w", err)
			}
		}
		if err := s.Execute(ctx,
			`INSERT OR REPLACE INTO work_tag_edits (source, work_id, updated_at) VALUES (?, ?, CURRENT_TIMESTAMP)`,
			src, workID); err != nil {
			return fmt.Errorf("标记标签已改写失败: %w", err)
		}
		return nil
	})
}

// WorkTagsEdited 这个作品的标签是否被用户整份改写过（work_tag_edits 里有行）。
func (s *SQLiteService) WorkTagsEdited(ctx context.Context, source, workID string) (bool, error) {
	if s == nil || s.DB == nil {
		return false, nil
	}
	workID = normalizeWorkID(workID)
	if workID == "" {
		return false, nil
	}
	if err := s.ensureWorkTagsTable(ctx); err != nil {
		return false, err
	}
	rows, err := s.Query(ctx,
		`SELECT COUNT(*) AS n FROM work_tag_edits WHERE source = ? AND work_id = ?`,
		normalizeSource(source), workID)
	if err != nil {
		return false, fmt.Errorf("查询标签标记失败: %w", err)
	}
	if len(rows) == 0 {
		return false, nil
	}
	// 驱动可能给 int64 / int / float64，逐个认
	switch v := rows[0]["n"].(type) {
	case int64:
		return v > 0, nil
	case int:
		return v > 0, nil
	case float64:
		return v > 0, nil
	}
	return false, nil
}
