// internal/database/stats_repo.go
//
// 游玩数据分析的聚合查询层（2026-11-28 用户要求「数据分析需求 … 时间运行分析 /
// 名次统计 / 单日运行时长 / 处理数据服务」）。
//
// 为什么聚合放在 database 层而不是 service 层：
// 这里全部是「同一批表、换个 GROUP BY」的 SQL，没有业务规则。放这里的好处是
// 时间区间、来源过滤、空库回落这些口径只写一次，service 层只管组装和切小时。
// 真正的算法（跨小时切分、区间解析）在 internal/service/stats。
//
// 两张表的分工（重要，别看串）：
//   - work_play_time    秒数的**权威**来源，老数据全在这里；按 day 文本聚合。
//   - work_play_sessions 区间来源（一次启动到退出一行），2026-11-28 起才有数据；
//     次数 / 时段 / 最长一次只能用它。
// 所以同一份报表里 Seconds 与 Sessions 可能对不上（老日期的 Sessions 是 0），
// 这是设计如此，不是 bug —— service 层会用 Overview.SessionsSince 告诉前端断层在哪。
package database

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"SilverRoom/internal/model"
)

// statsQueryTimeout 给聚合查询的上限：报表是整表扫描，但库很小（几千行量级），
// 3 秒足够；真卡住说明库损坏，早报错比挂着好。
const statsQueryTimeout = 5 * time.Second

// StatsRange 是一次分析请求的时间与来源条件。
//
// From / To 都是**本地日期**（YYYY-MM-DD），闭区间（两边都含）：
// 用户看到的是「11-24 到 11-30」这样的日期，用日期比较最不容易出歧义。
// 空 From / To = 不限那一侧。
//
// WorkID 是 2026-12-03 新增的「只看一个作品」维度（作品详情页的「游戏统计」tab 用）：
// 它只在这些聚合查询里生效，认不出的编号等价于「这个作品没有任何游玩记录」，
// 前端拿到的就是空结果 —— 正好是要显示的空态，不必另开一套错误分支。
type StatsRange struct {
	From   string
	To     string
	Source string // 空 = 所有来源
	WorkID string // 空 = 所有作品；非空 = 只看这一个（配合 Source 精确定位）
}

// dayFilter 生成 work_play_time 的 WHERE 子句与参数（day 是 YYYY-MM-DD 文本，可直接比较）。
func (r StatsRange) dayFilter(alias string) (string, []interface{}) {
	clauses := make([]string, 0, 4)
	args := make([]interface{}, 0, 4)
	if day := strings.TrimSpace(r.From); day != "" {
		clauses = append(clauses, alias+"day >= ?")
		args = append(args, day)
	}
	if day := strings.TrimSpace(r.To); day != "" {
		clauses = append(clauses, alias+"day <= ?")
		args = append(args, day)
	}
	if src := strings.ToLower(strings.TrimSpace(r.Source)); src != "" {
		clauses = append(clauses, alias+"source = ?")
		args = append(args, src)
	}
	if workID := normalizeWorkID(r.WorkID); workID != "" {
		clauses = append(clauses, alias+"work_id = ?")
		args = append(args, workID)
	}
	return joinWhere(clauses), args
}

// sessionFilter 生成 work_play_sessions 的 WHERE 子句与参数。
//
// 区间用的是**起点的日期**（started_at 的前 10 个字符）：
// 一段从 23:40 玩到次日 00:20 的会话算在开始那天，和大多数人"这算哪天玩的"直觉一致；
// 而日桶那边是被切成两天的。两者口径不同但各自自洽，报表里不混着看就行。
func (r StatsRange) sessionFilter() (string, []interface{}) {
	clauses := make([]string, 0, 4)
	args := make([]interface{}, 0, 4)
	if day := strings.TrimSpace(r.From); day != "" {
		clauses = append(clauses, "substr(started_at, 1, 10) >= ?")
		args = append(args, day)
	}
	if day := strings.TrimSpace(r.To); day != "" {
		clauses = append(clauses, "substr(started_at, 1, 10) <= ?")
		args = append(args, day)
	}
	if src := strings.ToLower(strings.TrimSpace(r.Source)); src != "" {
		clauses = append(clauses, "source = ?")
		args = append(args, src)
	}
	if workID := normalizeWorkID(r.WorkID); workID != "" {
		clauses = append(clauses, "work_id = ?")
		args = append(args, workID)
	}
	return joinWhere(clauses), args
}

// joinWhere 把子句拼成 " WHERE a AND b"（没有子句时空串）。
func joinWhere(clauses []string) string {
	if len(clauses) == 0 {
		return ""
	}
	return " WHERE " + strings.Join(clauses, " AND ")
}

// ===== 单日运行时长（按天总量）=====

// ListPlayDayTotals 返回区间内每一天的总时长 + 会话数（日期升序）。
//
// 只返回**有数据**的日期：前端要连续日历（补 0）自己补，后端不编造空行 ——
// 报表页的日历热力图需要"哪天没玩"这个信息，那由前端按区间铺满即可。
func (s *SQLiteService) ListPlayDayTotals(ctx context.Context, r StatsRange) ([]model.PlayDayTotal, error) {
	if s == nil || s.DB == nil {
		return []model.PlayDayTotal{}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, statsQueryTimeout)
	defer cancel()
	if err := s.ensureLibraryTables(ctx); err != nil {
		return nil, err
	}

	dayWhere, dayArgs := r.dayFilter("")
	rows, err := s.Query(ctx,
		`SELECT day, SUM(seconds) AS seconds, COUNT(DISTINCT work_id) AS works
		 FROM work_play_time`+dayWhere+`
		 GROUP BY day ORDER BY day ASC`, dayArgs...)
	if err != nil {
		return nil, fmt.Errorf("统计每日游玩时长失败: %w", err)
	}

	out := make([]model.PlayDayTotal, 0, len(rows))
	for _, row := range rows {
		out = append(out, model.PlayDayTotal{
			Day:     textOf(row["day"]),
			Seconds: intOf(row["seconds"]),
		})
	}
	if len(out) == 0 {
		return out, nil
	}

	// 会话数单独查一遍：它来自另一张表，直接 JOIN 会把"只有日桶的老日期"整个丢掉。
	sessWhere, sessArgs := r.sessionFilter()
	sessRows, err := s.Query(ctx,
		`SELECT substr(started_at, 1, 10) AS day, COUNT(*) AS sessions
		 FROM work_play_sessions`+sessWhere+`
		 GROUP BY day`, sessArgs...)
	if err != nil {
		return nil, fmt.Errorf("统计每日游玩次数失败: %w", err)
	}
	sessions := make(map[string]int64, len(sessRows))
	for _, row := range sessRows {
		sessions[textOf(row["day"])] = intOf(row["sessions"])
	}
	for i := range out {
		out[i].Sessions = sessions[out[i].Day]
	}
	return out, nil
}

// ===== 名次统计（按作品）=====

// ListPlayWorkRanks 返回区间内每个作品的时长与次数，按**秒数降序**（前端取前 N 画名次）。
//
// limit <= 0 表示不限。时长来自日桶，次数来自会话表；两者在 SQL 里没法一次算准
// （不同表、不同粒度），所以分两步查再按「来源|编号」合并 —— 合并结果是并集：
// 只出现在日桶里的老作品也保留（Sessions=0），只是排得靠后。
func (s *SQLiteService) ListPlayWorkRanks(ctx context.Context, r StatsRange, limit int) ([]model.PlayWorkRank, error) {
	if s == nil || s.DB == nil {
		return []model.PlayWorkRank{}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, statsQueryTimeout)
	defer cancel()
	if err := s.ensureLibraryTables(ctx); err != nil {
		return nil, err
	}

	dayWhere, dayArgs := r.dayFilter("")
	rows, err := s.Query(ctx,
		`SELECT source, work_id, SUM(seconds) AS seconds
		 FROM work_play_time`+dayWhere+`
		 GROUP BY source, work_id ORDER BY seconds DESC`, dayArgs...)
	if err != nil {
		return nil, fmt.Errorf("统计作品游玩时长失败: %w", err)
	}

	out := make([]model.PlayWorkRank, 0, len(rows))
	index := make(map[string]int, len(rows))
	for _, row := range rows {
		key := sessionKey(textOf(row["source"]), textOf(row["work_id"]))
		index[key] = len(out)
		out = append(out, model.PlayWorkRank{
			Source:  textOf(row["source"]),
			WorkID:  textOf(row["work_id"]),
			Seconds: intOf(row["seconds"]),
		})
	}

	// 会话：次数 + 最后一次退出时间，按同一 key 合并进上一步的结果
	sessWhere, sessArgs := r.sessionFilter()
	sessRows, err := s.Query(ctx,
		`SELECT source, work_id, COUNT(*) AS sessions, MAX(ended_at) AS last_at
		 FROM work_play_sessions`+sessWhere+`
		 GROUP BY source, work_id`, sessArgs...)
	if err != nil {
		return nil, fmt.Errorf("统计作品游玩次数失败: %w", err)
	}
	for _, row := range sessRows {
		source := textOf(row["source"])
		workID := textOf(row["work_id"])
		key := sessionKey(source, workID)
		pos, ok := index[key]
		if !ok {
			// 只有会话没有日桶：理论上不该出现（同一事务里两张表一起写），
			// 但历史上手工改库/半截写入可能留下这种记录，宁可显示出来也别丢。
			pos = len(out)
			index[key] = pos
			out = append(out, model.PlayWorkRank{Source: source, WorkID: workID})
		}
		out[pos].Sessions = intOf(row["sessions"])
		out[pos].LastPlayedAt = formatTimeOf(row["last_at"])
	}

	// 补齐作品名（库里有就显示名字，被移出游戏库的回落成编号）
	if err := s.fillWorkNames(ctx, out); err != nil {
		return nil, err
	}

	// 合并后顺序可能被"只有会话"的新行打乱，这里重新按秒数排一次（稳定：同秒比名字）
	sortRanks(out)
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// fillWorkNames 给排名行补上作品名（一条 SQL 拿全表，不逐条查）。
//
// 查全表而不是 IN (...)：作品名是展示用的，库规模是"一个人玩过的游戏"，
// 一次全取比拼可变长度的 IN 更简单，也避免 SQL 参数上限的问题。
func (s *SQLiteService) fillWorkNames(ctx context.Context, ranks []model.PlayWorkRank) error {
	if len(ranks) == 0 {
		return nil
	}
	rows, err := s.Query(ctx, `SELECT source, work_id, name FROM library_works`)
	if err != nil {
		return fmt.Errorf("读取作品名称失败: %w", err)
	}
	names := make(map[string]string, len(rows))
	for _, row := range rows {
		names[sessionKey(textOf(row["source"]), textOf(row["work_id"]))] = textOf(row["name"])
	}
	for i := range ranks {
		if name := names[sessionKey(ranks[i].Source, ranks[i].WorkID)]; name != "" {
			ranks[i].Name = name
		}
		if ranks[i].Name == "" {
			// 作品已经被移出游戏库：仍然有游玩记录，用编号兜底而不是留空白
			ranks[i].Name = ranks[i].WorkID
		}
	}
	return nil
}

// sortRanks 按时长降序、同时长按名字升序（结果稳定，两次请求顺序一致）。
func sortRanks(ranks []model.PlayWorkRank) {
	sort.SliceStable(ranks, func(i, j int) bool {
		if ranks[i].Seconds != ranks[j].Seconds {
			return ranks[i].Seconds > ranks[j].Seconds
		}
		return ranks[i].Name < ranks[j].Name
	})
}

// sessionKey 归一化成「来源|编号」，与 game 服务的 playSessionKey 同一口径。
// 各处拼 key 都走这里，免得大小写/空格写法不一致导致同样的作品被算成两条。
func sessionKey(source, workID string) string {
	return normalizeSource(source) + "|" + normalizeWorkID(workID)
}

// formatTimeOf 把行里的时间转成 RFC3339 本地时区字符串；零值写空串
// （前端看到空串就显示「—」，比 0001-01-01 好判断）。
func formatTimeOf(v interface{}) string {
	return formatTimeStamp(timeOf(v))
}

// metaFilter 生成 work_play_sessions 的「只看来源/作品、不看日期」的 WHERE 子句。
//
// 与 sessionFilter 的唯一差别是不带 From / To —— 用在 SessionsTotal / SessionsSince
// 这类「这个作品到底有没有会话记录」的判断上（它们问的是全历史，不受区间影响）。
func (r StatsRange) metaFilter() (string, []interface{}) {
	clauses := make([]string, 0, 2)
	args := make([]interface{}, 0, 2)
	if src := strings.ToLower(strings.TrimSpace(r.Source)); src != "" {
		clauses = append(clauses, "source = ?")
		args = append(args, src)
	}
	if workID := normalizeWorkID(r.WorkID); workID != "" {
		clauses = append(clauses, "work_id = ?")
		args = append(args, workID)
	}
	return joinWhere(clauses), args
}

// ===== 标签分布（按标签）=====

// ListPlayTagCounts 返回区间内「每个标签被多少部有游玩时长的作品带着」，
// 按作品数降序（并列按标签升序），最多 limit 条（limit <= 0 = 不限）。
//
// 2026-12-10 用户要求「游玩游戏标签数量统计 使用饼状统计图」，2026-12-13 又要求
// 「当前标签统计是只有自己手动添加过标签的才统计 去除这条限制 其他保持现状」。
// 两版合起来，现在的口径是：
//
//	· 入选作品 = 区间内 work_play_time.seconds > 0 的 (source, work_id)；
//	  所以"这周玩过的游戏都带什么标签"与顶部日期区间、来源过滤口径一致；
//	· 标签**按作品二选一**：这个作品被用户整理过（work_tag_edits 里有行）就只认
//	  work_tags 里那几行；没整理过的 = raw_json 里抓取来的 tags（再并上旧版本逐条
//	  加过的标签，见下面 ③ 那段）。
//	  不能把两张表简单 UNION —— 整理过的作品会同时冒出抓取标签（正是用户亲手删掉的
//	  那些）；也不能因为"没整理过"就当它没标签 —— 那是这次要拿掉的限制；
//	· 计数单位是**作品数**，不是标签出现次数，也不是时长。同一作品上的重复标签
//	  （work_tags 有 UNIQUE 兜底，raw_json 里可没保证）在合并时就洗掉了，不会重复计。
//
// 时长的口径要小心：一个作品带 3 个标签时，它的秒数会在 3 个标签上各算一次。
// 这是"按标签看时长"的必然结果，不是 bug；但它意味着**不能把这些秒数相加**
// 当总时长用，界面上要写清楚（前端目前只画作品数，不画时长）。
//
// 为什么标签合并放 Go 而不是继续一句 SQL 聚合：raw_json 是一整份文本，SQLite 里
// 展不开（还要同时吃 []string / []any 两种形态），而"按作品二选一"本身是有状态的判断。
// 所以 SQL 只收敛出候选作品，标签在内存里聚一次。查询数固定三次（候选作品 / work_tags /
// work_tag_edits），作品量是几十到几千，不是 N+1。
//
// 候选作品用 LEFT JOIN library_works：标签行的归属是「来源 + 编号」，与"是否还在库里"
// 无关（见 ensureWorkTagsTable 上面那段），被移出游戏库的作品只要当初整理过标签、
// 区间内又有时长，仍然应该出现 —— 那是它的旧记录还在，不是错误数据。
//
// work_tags / work_tag_edits 是惰性建表（见 ensureWorkTagsTable）：这里显式调一次，
// 表还没建时它会建出来 —— 空表查询返回空结果，不影响"还没整理过标签"的用户。
func (s *SQLiteService) ListPlayTagCounts(ctx context.Context, r StatsRange, limit int) ([]model.PlayTagCount, error) {
	if s == nil || s.DB == nil {
		return []model.PlayTagCount{}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, statsQueryTimeout)
	defer cancel()
	if err := s.ensureLibraryTables(ctx); err != nil {
		return nil, err
	}
	if err := s.ensureWorkTagsTable(ctx); err != nil {
		return nil, err
	}

	// ① 候选作品：区间内真的有游玩时长的那些，顺手把 raw_json 带出来（抓取标签在里面）。
	// 先收敛再 JOIN：反过来（先 JOIN 再过滤）会把没有时长作品的标签也带进来，
	// 还得在外层补一次 GROUP BY 去重。日期与来源过滤都在子查询里做完
	// （dayFilter("") 就是给 work_play_time 用的），外层不用再写一遍。
	dayWhere, dayArgs := r.dayFilter("")
	candidates, err := s.Query(ctx,
		`SELECT p.source AS source, p.work_id AS work_id, p.seconds AS seconds,
		        lw.raw_json AS raw_json
		 FROM (
		     SELECT source, work_id, SUM(seconds) AS seconds
		     FROM work_play_time`+dayWhere+`
		     GROUP BY source, work_id
		 ) p
		 LEFT JOIN library_works lw ON lw.source = p.source AND lw.work_id = p.work_id
		 WHERE p.seconds > 0`, dayArgs...)
	if err != nil {
		return nil, fmt.Errorf("统计标签分布失败: %w", err)
	}
	if len(candidates) == 0 {
		return []model.PlayTagCount{}, nil
	}

	// ② 两张标签表整表读一次（不是按作品逐条查）：它们只装"用户手动整理过的作品"，
	// 量级与候选作品同阶，一次读比拼可变长度的 IN 简单（与 fillWorkNames 取作品名同理），
	// 也避免 SQL 参数上限。work_tags 按 id 升序 = 用户保存时的顺序。
	editRows, err := s.Query(ctx, `SELECT source, work_id FROM work_tag_edits`)
	if err != nil {
		return nil, fmt.Errorf("统计标签分布失败: %w", err)
	}
	edited := make(map[string]struct{}, len(editRows))
	for _, row := range editRows {
		edited[sessionKey(textOf(row["source"]), textOf(row["work_id"]))] = struct{}{}
	}

	tagRows, err := s.Query(ctx, `SELECT source, work_id, tag FROM work_tags ORDER BY id ASC`)
	if err != nil {
		return nil, fmt.Errorf("统计标签分布失败: %w", err)
	}
	savedTags := make(map[string][]string, len(tagRows))
	for _, row := range tagRows {
		key := sessionKey(textOf(row["source"]), textOf(row["work_id"]))
		savedTags[key] = append(savedTags[key], textOf(row["tag"]))
	}

	// ③ 内存里按"一个作品一份标签列表"聚合：整理过的以 work_tags 为准（整理成空列表
	// 就是"这个作品没有标签"，绝不会回落到抓取标签）；没整理过的取"抓取标签 + 旧标签"。
	//
	// 后者为什么还要并上 work_tags：没有 edits 标记的 work_tags 行不是抓取数据，而是
	// 旧版本「逐条加标签」留下的用户自建标签 —— 详情页读到 Edited=false 时也正是把
	// 两者合并显示的（见 libraryService.getTags 的注释）。所以统计跟着展示口径走：
	// 用户在详情页看得见的标签，饼图上就得有，否则等于把"手动添加过的标签"从统计里
	// 抹掉了，与 2026-12-13 这次「去除限制」的方向正好相反。
	type tagBucket struct {
		works   int64
		seconds int64
	}
	buckets := make(map[string]*tagBucket, 16)
	for _, row := range candidates {
		key := sessionKey(textOf(row["source"]), textOf(row["work_id"]))
		seconds := intOf(row["seconds"])

		var tags []string
		if _, ok := edited[key]; ok {
			tags = tagList(savedTags[key])
		} else {
			tags = tagList(append(rawJSONTags(textOf(row["raw_json"])), savedTags[key]...))
		}

		for _, tag := range tags {
			bucket, ok := buckets[tag]
			if !ok {
				bucket = &tagBucket{}
				buckets[tag] = bucket
			}
			bucket.works++
			bucket.seconds += seconds
		}
	}

	out := make([]model.PlayTagCount, 0, len(buckets))
	for tag, bucket := range buckets {
		out = append(out, model.PlayTagCount{
			Tag:     tag,
			Works:   bucket.works,
			Seconds: bucket.seconds,
		})
	}
	// map 的遍历顺序是随机的：这里排死（作品数降序、并列按标签升序），
	// 否则同样的数据两次请求颜色/顺序都会变，看图的人会以为数据在动。
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Works != out[j].Works {
			return out[i].Works > out[j].Works
		}
		return out[i].Tag < out[j].Tag
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// rawJSONTags 从 library_works.raw_json 里取出抓取来的 "tags" 列表。
//
// DLsite 与 Steam 的作品元数据都有这个键，但形态不稳：直接 Unmarshal 进 map 之后
// 是 []any（元素不保证是字符串），有的旧记录经过一次 json 往返又是 []string。
// 所以两种都认，其余元素（数字、嵌套对象）一律丢掉 —— 标签名要拿去按名字合并计数，
// 混进一个 "" 或 "0" 就会在饼图上多出一个莫名其妙的切片。
//
// 解析失败（raw_json 是空壳 / 坏掉的文本）当作"这个作品没有抓取标签"，不报错：
// 一份坏 json 不该让整张报表变成错误页。
func rawJSONTags(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "{}" {
		return nil
	}
	work := map[string]interface{}{}
	if err := json.Unmarshal([]byte(raw), &work); err != nil {
		return nil
	}
	switch value := work["tags"].(type) {
	case []string:
		return tagList(value)
	case []interface{}:
		out := make([]string, 0, len(value))
		for _, item := range value {
			if tag, ok := item.(string); ok {
				out = append(out, tag)
			}
		}
		return tagList(out)
	}
	return nil
}

// tagList 清洗一份标签：去两头空白、丢空串、按首次出现去重并保住顺序。
//
// 只 trim 不折叠中间空白：work_tags 里的文本是用户自己敲的，展示时原样给回去；
// 中间空白的差异在保存时已经由 service 的 normalizeTagSet 收过了。
func tagList(raw []string) []string {
	if len(raw) == 0 {
		return nil
	}
	out := make([]string, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for _, item := range raw {
		tag := strings.TrimSpace(item)
		if tag == "" {
			continue
		}
		if _, ok := seen[tag]; ok {
			continue
		}
		seen[tag] = struct{}{}
		out = append(out, tag)
	}
	return out
}

// ===== 时段分布（按小时）=====

// PlaySessionSpan 是一段会话的起止（时段分布要按真实重叠小时切分）。
type PlaySessionSpan struct {
	Source    string
	WorkID    string
	StartedAt time.Time
	EndedAt   time.Time
	Seconds   int64
}

// ListPlaySessionSpans 返回区间内所有会话的起止时间（按起点升序）。
//
// 为什么不直接在 SQL 里 GROUP BY strftime('%H', started_at)：
// 那样只会把整段时长记到"开始的那个小时"，21:50 玩到 22:40 的会话会全算给 21 点。
// 按小时切分需要同时看两个时间点，交给 Go 做更清楚（见 stats 服务的 splitPlayHours）。
// 代价是把区间内的会话行全取回来 —— 一个人玩游戏的会话量是几百到几千行，可接受。
func (s *SQLiteService) ListPlaySessionSpans(ctx context.Context, r StatsRange) ([]PlaySessionSpan, error) {
	if s == nil || s.DB == nil {
		return []PlaySessionSpan{}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, statsQueryTimeout)
	defer cancel()
	if err := s.ensureLibraryTables(ctx); err != nil {
		return nil, err
	}

	where, args := r.sessionFilter()
	rows, err := s.Query(ctx,
		`SELECT source, work_id, started_at, ended_at, seconds
		 FROM work_play_sessions`+where+`
		 ORDER BY started_at ASC`, args...)
	if err != nil {
		return nil, fmt.Errorf("读取游玩区间失败: %w", err)
	}
	out := make([]PlaySessionSpan, 0, len(rows))
	for _, row := range rows {
		start := timeOf(row["started_at"])
		end := timeOf(row["ended_at"])
		if start.IsZero() || end.IsZero() || !end.After(start) {
			continue
		}
		out = append(out, PlaySessionSpan{
			Source:    textOf(row["source"]),
			WorkID:    textOf(row["work_id"]),
			StartedAt: start,
			EndedAt:   end,
			Seconds:   intOf(row["seconds"]),
		})
	}
	return out, nil
}

// ===== 总览 =====

// GetPlayOverview 汇总区间内的总时长 / 会话数 / 活跃天数 / 作品数 / 最长一次。
//
// 前三项来自日桶与会话表各自的聚合，最后两项（最长一次、首末时间）只能来自会话表。
func (s *SQLiteService) GetPlayOverview(ctx context.Context, r StatsRange) (model.PlayOverview, error) {
	var out model.PlayOverview
	if s == nil || s.DB == nil {
		return out, nil
	}
	ctx, cancel := context.WithTimeout(ctx, statsQueryTimeout)
	defer cancel()
	if err := s.ensureLibraryTables(ctx); err != nil {
		return out, err
	}

	dayWhere, dayArgs := r.dayFilter("")
	dayRows, err := s.Query(ctx,
		`SELECT COALESCE(SUM(seconds), 0) AS seconds,
		        COUNT(DISTINCT day) AS days,
		        COUNT(DISTINCT source || '|' || work_id) AS works
		 FROM work_play_time`+dayWhere, dayArgs...)
	if err != nil {
		return out, fmt.Errorf("统计总时长失败: %w", err)
	}
	if len(dayRows) > 0 {
		out.TotalSeconds = intOf(dayRows[0]["seconds"])
		out.ActiveDays = intOf(dayRows[0]["days"])
		out.WorkCount = intOf(dayRows[0]["works"])
	}

	sessWhere, sessArgs := r.sessionFilter()
	sessRows, err := s.Query(ctx,
		`SELECT COUNT(*) AS sessions,
		        COALESCE(MAX(seconds), 0) AS longest,
		        MIN(started_at) AS first_at,
		        MAX(ended_at) AS last_at
		 FROM work_play_sessions`+sessWhere, sessArgs...)
	if err != nil {
		return out, fmt.Errorf("统计游玩次数失败: %w", err)
	}
	if len(sessRows) > 0 {
		out.SessionCount = intOf(sessRows[0]["sessions"])
		out.LongestSessionSeconds = intOf(sessRows[0]["longest"])
		out.FirstPlayedAt = formatTimeOf(sessRows[0]["first_at"])
		out.LastPlayedAt = formatTimeOf(sessRows[0]["last_at"])
	}

	// 不受**区间**限制的会话表元信息：前端据此提示"哪些日子只有时长没有次数"。
	// ⚠️ 但**要**受 Source / WorkID 限制：作品详情页问的是「这个作品有没有会话记录」，
	// 拿全表的总数会让它误以为「有数据」，于是画出一张 24 个小时全 0 的时段图。
	metaWhere, metaArgs := r.metaFilter()
	allRows, err := s.Query(ctx,
		`SELECT COUNT(*) AS sessions, MIN(started_at) AS first_at FROM work_play_sessions`+metaWhere, metaArgs...)
	if err != nil {
		return out, fmt.Errorf("读取游玩区间总览失败: %w", err)
	}
	if len(allRows) > 0 {
		out.SessionsTotal = intOf(allRows[0]["sessions"])
		out.SessionsSince = formatTimeOf(allRows[0]["first_at"])
	}
	return out, nil
}
