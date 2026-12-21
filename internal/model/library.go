// internal/model/library.go
package model

import "time"

// LibraryWork 是「游戏库」里的一条记录：一次 DLsite 抓取的成果 + 本地缓存信息。
//
// 设计要点：
//   - RawJSON 存的是整份 DLsiteWork 的 json（原样），所以哪怕以后前端要新字段、
//     或者解析器加了字段，也不用改表结构 —— 老数据里有的字段都能读出来。
//   - Name / Maker / CoverURL 等列是为「列表页不解析 json 就能排序、筛选、显示」而冗余的，
//     它们与 RawJSON 同源，写入时一起写。
//   - Cover* 系列指向 covers/ 下已经下载好的封面文件：再次访问时直接读本地文件，
//     不必重新联网（这是「优先使用缓存」的落点）。
type LibraryWork struct {
	// Source 是元数据来源（当前只有 "dlsite"）。表本身是来源无关的：
	// 作品信息放公共列，来源特有的字段全部留在 RawJSON 里。
	Source      string `json:"source"`
	WorkID      string `json:"workId"` // RJ01721474
	Name        string `json:"name"`
	Maker       string `json:"maker"`
	MakerID     string `json:"makerId,omitempty"`
	Series      string `json:"series,omitempty"`
	SeriesID    string `json:"seriesId,omitempty"`
	WorkType    string `json:"workType,omitempty"`
	AgeRating   string `json:"ageRating,omitempty"`
	ReleaseDate string `json:"releaseDate,omitempty"`
	CoverURL    string `json:"coverUrl,omitempty"`
	SourceURL   string `json:"sourceUrl,omitempty"`
	RawJSON     string `json:"rawJson"`
	FetchedAt   string `json:"fetchedAt,omitempty"`
	// 下面这几个是本地缓存指针，没下载过封面时全为空
	CoverDir     string `json:"coverDir,omitempty"`
	CoverPath    string `json:"coverPath,omitempty"`
	CoverAbsPath string `json:"coverAbsPath,omitempty"`
	CoverBytes   int64  `json:"coverBytes"`
	CoverSuffix  string `json:"coverSuffix,omitempty"`
	// GamePath 是这个作品在本机上的游戏程序（.exe）位置：游戏库的「游戏启动」用它。
	// 与元数据同表但独立维护 —— 重新抓取/重新入库不会覆盖它，只有用户选程序或
	// 扫描添加带路径入库时才写；空 = 还没设置。
	GamePath string `json:"gamePath,omitempty"`
	// GameFolder 是游戏安装目录（2026-12-21 新增）：扫描添加时带进来的文件夹，或用户在
	// 「存档 → 重新搜索」里选择的游戏安装文件夹。game_path 是递归找到的深层 exe 时，
	// 光靠 exe 所在目录不一定能回到游戏根目录，所以单独记一份给本地存档扫描用。
	// 与 GamePath 一样由独立 setter 维护，Upsert 不会覆盖它。
	GameFolder string `json:"gameFolder,omitempty"`
	// LaunchMode 是启动方式（2026-11-23 新增）：空 = 默认（Steam 源走 Steam URL，
	// 其它源直接跑游戏程序）；"steam" = steam://rungameid/<appid>；"exe" = 本地 exe。
	// 与 GamePath 一样单独维护，Upsert 不会覆盖它。
	LaunchMode string `json:"launchMode,omitempty"`
	// PlayStatus 是用户的游玩状态（2026-12-03 新增）：想玩 / 在玩 / 玩过 / 搁置 / 弃坑，
	// 取值见 database 的 PlayStatus* 常量，界面在作品详情 hero 右上角。
	// **刻意独立于标签**（work_tags）：标签编辑器是整份覆盖写，状态混进标签会在
	// 用户整理标签时被一起冲掉；独立成列还能直接做游戏库筛选与统计。
	// 空串 = 加这一列之前入库的老记录，前端按「想玩」显示（与入库默认值等价）。
	PlayStatus string `json:"playStatus,omitempty"`

	// ===== 评分（2026-12-03 用户要求：DB 里存两份，网上缓存 + 用户自己）=====
	//
	// 用户原话：「数据库的评价字段分为两份 一份网上缓存评价 一份用户评价(初始为 0 代表没有评价)」。
	//   - WebRating / WebRatingCount：从商店页爬来的汇总评分（0–5 分制 + 评价条数），
	//     入库时写一次；之后再爬到的**值不同才更新**（抓不到 / 抓到空的保持旧值，
	//     见 UpsertLibraryWork 的 CASE），这样"网上缓存评价"不会被一次解析退化冲掉。
	//   - UserRating：用户自己打的分（0–5，0.5 一档），**0 = 没有评价**；
	//     只由用户点星星写入（SetUserRating），重新抓取元数据永远不碰它。
	//
	// 为什么不继续只放在 raw_json 里：raw_json 是"商店原样数据"，
	// 重新抓取整份替换；用户自己的评价必须独立成一列才能保证不被覆盖。
	WebRating      float64 `json:"webRating"`
	WebRatingCount int64   `json:"webRatingCount"`
	UserRating     float64 `json:"userRating"`

	// WebRatingCheckedDay 是「上一次**成功**查到网上好评率的本地自然日」
	// （YYYY-MM-DD，2026-12-10 用户要求：Steam 好评率一天只查一次）。
	//
	// 为什么记「日期」而不是「时间戳」：用户要的口径是**本地自然日**——
	// 今天查过就不再查，跨过零点才重新放开；滚动 24 小时会让"早上查过、
	// 晚上还想刷一次"变成不可能，判定也不好解释。与 work_play_time.day 同一套
	// 日期文本（本地时区 Format("2006-01-02")）。
	//
	// 只由 library 服务在**真的拿到 percent > 0** 之后写；失败/无评测保持旧值，
	// 所以失败之后当天还能再试（见 service 的 shouldQuerySteamRating）。
	// 空串 = 加这一列之前入库的老记录，等价于"从没查过"。
	WebRatingCheckedDay string `json:"webRatingCheckedDay,omitempty"`

	// ===== 游玩统计（2026-11-27 用户要求）=====
	//
	// QuitGameTimeStamp 是「上一次退出游戏的时间」，同时充当本次计时的起点：
	//   - 入库时初始化为**添加时间**；
	//   - 每次启动游戏时先临时写成启动时间（用户说的「启动时临时记录 quitGameTimeStamp」）；
	//   - 退出游戏时写成真正的退出时间，与启动那一格相减就是本次游玩时长。
	// 「是不是同一天」用和 TODO 时间筛选同一套时间戳差值思路判定（见 game 服务）。
	QuitGameTimeStamp string `json:"quitGameTimeStamp,omitempty"`
	// LastLaunchAt 是「上一次启动时间」：启动时写、退出后保留，动作栏直接显示。
	LastLaunchAt string `json:"lastLaunchAt,omitempty"`
	// PlayTimeTotalSeconds 是累计运行总时长（秒），每次会话退出时把本次时长累加进来。
	PlayTimeTotalSeconds int64 `json:"playTimeTotalSeconds"`

	// ===== hero 大图缓存（2026-11-27）=====
	//
	// Hero* 指向 covers/ 下已经存好的 hero 大图：详情页默认只读这里，本地没有才联网
	// 补一张并落盘（网络只是兜底）。与 cover_* 一样，目录/相对路径/绝对路径三份都记，
	// 前端与调试页能直接看到图存在哪里。
	HeroDir     string `json:"heroDir,omitempty"`
	HeroPath    string `json:"heroPath,omitempty"`
	HeroAbsPath string `json:"heroAbsPath,omitempty"`
	HeroBytes   int64  `json:"heroBytes,omitempty"`
	HeroSuffix  string `json:"heroSuffix,omitempty"`
	HeroURL     string `json:"heroUrl,omitempty"`

	// ===== 标签（2026-12-14 新增，游戏库筛选用）=====
	//
	// Tags 是「这个作品的标签列表」，口径与 /stats 的标签分布**完全一致**
	// （按作品二选一）：用户整理过标签（work_tag_edits 里有行）就只认 work_tags
	// 里那份，不再回落抓取标签 —— 他删掉的抓取标签不该在这里又冒出来；
	// 没整理过则取 raw_json.tags ∪ work_tags（旧版本逐条加过的标签）。
	//
	// 为什么只在 ListLibraryWorks 里填、不作为表列：
	// 标签的真实存放在 work_tags 表（一对多），这里只是**读出来顺带给前端**，
	// 让游戏库页能纯前端做标签筛选，不必为每个作品各发一次 GetTags（N+1 次 IPC）。
	// Upsert 不写这一列（它压根不是列）；调用 ListLibraryWorks 以外的地方
	// 拿到的 Tags 是 nil，这正好表示"没查过标签"，而不是"没有标签"。
	Tags []string `json:"tags,omitempty"`

	// 入库时间与最后一次更新时间（由数据库维护）
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// HeroImageFile 是一次 hero 大图的落地记录（与 CoverFile 同构）。
//
// 为什么不单独建表：一个作品只留当前这一张 hero（换图时旧文件一起清），
// 直接挂在 library_works 的 hero_* 列上就够了；不像封面那样需要保留每次下载的历史。
type HeroImageFile struct {
	Dir     string `json:"dir"`     // 相对工作目录，固定 covers
	Path    string `json:"path"`    // 相对路径，如 covers/hero_dlsite_RJ01721474.jpg
	AbsPath string `json:"absPath"` // 绝对路径，读图时用这个
	Bytes   int64  `json:"bytes"`
	Suffix  string `json:"suffix"`
	URL     string `json:"url"` // 这张图从哪来（http 直链 / steam-local:<本机路径>）
}

// PlayTimeDay 是「某一天这个作品玩了多久」的日桶（work_play_time 一行）。
// 跨午夜的会话会按本地日期切开分别记录：当日部分留下，超出部分记到第二天。
type PlayTimeDay struct {
	Day     string `json:"day"` // 本地日期 YYYY-MM-DD
	Seconds int64  `json:"seconds"`
}

// CoverFile 是一次封面下载的落地记录。
//
// 为什么要单独一张表：同一个作品会被反复点「下载封面」，而下载实现刻意
// **不覆盖**已有文件（重名加 -2 / -3 后缀）。只有把每一次的文件位置都记下来，
// 才能知道「这个作品到底在磁盘上有哪几张图、分别在哪个目录」。
type CoverFile struct {
	ID        int64     `json:"id"`
	Source    string    `json:"source"` // 元数据来源，同 LibraryWork.Source
	WorkID    string    `json:"workId"`
	Dir       string    `json:"dir"`     // 相对工作目录，如 covers
	Path      string    `json:"path"`    // 相对路径，如 covers/RJ01721474_cover.jpg
	AbsPath   string    `json:"absPath"` // 绝对路径，读图时用这个
	Bytes     int64     `json:"bytes"`
	Suffix    string    `json:"suffix"`
	CoverURL  string    `json:"coverUrl"`
	CreatedAt time.Time `json:"createdAt"`
}

// TagSet 是一个作品的标签集合（作品详情页那一排 chip 的唯一数据源）。
//
// 标签本来有两个来源：抓取来的（DLsite / Steam 元数据里的 tags）与用户自己加的。
// 详情页把两者合成一份列表让用户整理 —— 删掉不想要的、补上自己的，点「保存」后
// 整份列表写进 work_tags，并以 Edited=true 标记"这份列表是用户定的"：
// 之后重新抓取元数据也不会把它冲掉（与"自己加的标签重抓不丢"是同一条原则）。
//
// Edited=false 表示还没整理过：Tags 里只有旧版本逐条加过的标签，前端要再与
// 抓取来的 tags 合并显示。
type TagSet struct {
	Tags   []string `json:"tags"`
	Edited bool     `json:"edited"`
}
