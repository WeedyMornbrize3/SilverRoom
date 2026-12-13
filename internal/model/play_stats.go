// internal/model/play_stats.go
//
// 游玩数据分析的聚合结果（2026-11-28 用户要求「数据分析需求 … 时间运行分析 / 名次统计 /
// 单日运行时长」）。
//
// 为什么单独一个文件而不是塞进 library.go：library.go 描述的是**一条库记录**长什么样，
// 这里描述的是**一组库记录聚合之后**长什么样（全站视角、按天/按小时/按作品切）。
// 前者是持久层的行，后者只存在于一次查询的结果里，不进任何表。
//
// 数据来源有两个，口径不同，别混：
//   - work_play_time（日桶，2026-11-27 起就有）：**秒数**的权威来源。
//     跨午夜的会话在这里已经被切成两天，所以按天求和永远等于真实时长；
//   - work_play_sessions（会话，2026-11-28 新增）：**次数 / 时段 / 起止**的来源。
//     一行 = 一次启动到退出。老数据没有这张表的内容，所以"次数"类字段会是 0。
package model

// PlayDayTotal 是「某一天全站一共玩了多久」（work_play_time 按 day 求和）。
//
// Seconds 来自日桶（含老数据），Sessions 只统计会话表里**当天启动**的那些；
// 所以老日期的 Seconds > 0 而 Sessions == 0 是正常现象，不是算错。
type PlayDayTotal struct {
	Day      string `json:"day"`      // 本地日期 YYYY-MM-DD
	Seconds  int64  `json:"seconds"`  // 当天总时长
	Sessions int64  `json:"sessions"` // 当天启动的会话数（老数据为 0）
}

// PlayWorkRank 是名次统计里的一行：一个作品在所选区间内的时长与次数。
//
// Name 取 library_works.name；作品已被移出游戏库时回落成编号（日桶是独立表，
// 不随 library_works 级联删除，所以这种"孤儿日桶"确实存在）。
type PlayWorkRank struct {
	Source   string `json:"source"`
	WorkID   string `json:"workId"`
	Name     string `json:"name"`
	Seconds  int64  `json:"seconds"`  // 区间内总时长（日桶口径）
	Sessions int64  `json:"sessions"` // 区间内启动次数（会话表口径，老数据为 0）
	// LastPlayedAt 是区间内最后一次**退出**时间（RFC3339 本地时区）；没有会话记录时为空。
	LastPlayedAt string `json:"lastPlayedAt"`
}

// PlayHourBucket 是「0-23 点每个小时各玩了多少」。
//
// 这个维度**只能来自会话表**：日桶只知道"某天一共多久"，不知道落在哪个小时。
// 跨小时的会话按真实重叠时长切进对应小时（见 stats 服务的 splitPlayHours），
// 所以 24 个小时的 Seconds 求和一定等于这些会话的时长之和。
type PlayHourBucket struct {
	Hour     int   `json:"hour"`     // 0-23，本地时区
	Seconds  int64 `json:"seconds"`  // 该小时内的累计游玩时长
	Sessions int64 `json:"sessions"` // 在该小时**开始**的会话数
}

// PlayTagCount 是「标签分布」饼图的一行：一个标签，以及**带这个标签的作品数**。
//
// 2026-12-10 用户要求「游玩游戏标签数量统计 使用饼状统计图」，
// 问清后的口径是：统计区间内**有游玩时长**的作品，各自带哪些标签，
// 每个标签算「有多少部作品带它」—— 所以计数单位是**作品数**，不是标签出现次数，
// 也不是时长。
//
// 标签来源（2026-12-13 用户「当前标签统计是只有自己手动添加过标签的才统计
// 去除这条限制 其他保持现状」之后）：按作品二选一 —— 用户整理过标签的作品只认
// work_tags 里那份（尊重他删掉的抓取标签），没整理过的取 raw_json 里抓取来的 tags。
// 具体实现在 database.ListPlayTagCounts，这里只描述对外可见的口径。
//
// 为什么还要留 Seconds：饼图目前只画 works，但「带这个标签的作品一共玩了多久」
// 是同一句 SQL 顺手能算出来的量，留着不占地方，以后想切换口径不必改签名。
type PlayTagCount struct {
	Tag   string `json:"tag"`   // 标签文本（原样，来自 work_tags.tag 或 raw_json 的 tags）
	Works int64  `json:"works"` // 带这个标签的作品数（区间内有游玩时长的那些）
	// Seconds 是带这个标签的作品在区间内的时长之和（日桶口径）。
	// ⚠️ 同一个作品带多个标签时，它的时长会在每个标签上各计一次 ——
	//    这是"按标签看时长"的必然结果，不能把这些 Seconds 相加当总时长用。
	Seconds int64 `json:"seconds"`
}

// PlayOverview 是分析页顶部那排总览数字。
type PlayOverview struct {
	TotalSeconds          int64 `json:"totalSeconds"`          // 区间内总时长（日桶口径）
	SessionCount          int64 `json:"sessionCount"`          // 区间内会话数
	ActiveDays            int64 `json:"activeDays"`            // 有游玩记录的天数
	WorkCount             int64 `json:"workCount"`             // 玩过的作品数
	LongestSessionSeconds int64 `json:"longestSessionSeconds"` // 最长的一次会话
	// FirstPlayedAt / LastPlayedAt 是该区间内最早开始、最晚结束的会话时间
	// （RFC3339 本地时区；没有会话记录时为空）。
	FirstPlayedAt string `json:"firstPlayedAt"`
	LastPlayedAt  string `json:"lastPlayedAt"`
	// SessionsSince 是会话表里最早的一条启动时间（不受区间限制）。
	// 前端据此提示「X 日之前的时长只有日桶、没有时段/次数」。
	SessionsSince string `json:"sessionsSince"`
	// SessionsTotal 是会话表里的总行数（不受**区间**限制，但要受来源/作品限制）：
	// 0 = 还没产生过任何会话记录，时段分布整块不可用。
	SessionsTotal int64 `json:"sessionsTotal"`
}
