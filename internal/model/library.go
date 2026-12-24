// internal/model/library.go
//
// 游戏库数据模型：LibraryWork 等库记录结构，以及封面/hero 缓存、评分、游玩统计、标签字段。
// 关联：internal/database/library_repo.go（读写与迁移）。

package model

import "time"

// LibraryWork 是游戏库里的一条记录：一次元数据抓取的结果与本地缓存信息。
// RawJSON 保存来源返回的整份 json，新增字段无需改表结构；Name / Maker / CoverURL 等冗余列供列表页排序、筛选、显示，与 RawJSON 同源写入。
// Cover* 指向 covers/ 下已下载的封面文件，存在时直接读本地文件，不再联网。
type LibraryWork struct {
	// Source 是元数据来源（当前只有 "dlsite"）。表本身来源无关：
	// 作品信息放公共列，来源特有字段全部留在 RawJSON 里。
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
	// 本地缓存指针，没下载过封面时全为空
	CoverDir     string `json:"coverDir,omitempty"`
	CoverPath    string `json:"coverPath,omitempty"`
	CoverAbsPath string `json:"coverAbsPath,omitempty"`
	CoverBytes   int64  `json:"coverBytes"`
	CoverSuffix  string `json:"coverSuffix,omitempty"`
	// MonitorPath 是监视程序（.exe）位置：运行状态、计时与截图提醒用它。
	// 与元数据同表但独立维护 —— 重新抓取/重新入库不会覆盖它；空 = 还没设置。
	MonitorPath string `json:"monitorPath,omitempty"`
	// GameFolder 是游戏安装目录：扫描添加时带入的文件夹，或「存档 → 重新搜索」里选择的游戏安装文件夹。
	// monitor_path 是递归找到的深层 exe 时，仅凭 exe 所在目录不一定能回到游戏根目录，所以单独记一份给本地存档扫描用。
	// 与 MonitorPath 一样由独立 setter 维护，Upsert 不会覆盖它。
	GameFolder string `json:"gameFolder,omitempty"`
	// LaunchMode 是启动方式：空 = 默认（Steam 源走 Steam URL，其它源直接跑游戏程序）；
	// "steam" = steam://rungameid/<appid>；"exe" = 本地 exe。
	// 与 MonitorPath 一样单独维护，Upsert 不会覆盖它。
	LaunchMode string `json:"launchMode,omitempty"`
	// LaunchPath 是启动程序（exe / bat / cmd / lnk）位置；空 = 直接启动 MonitorPath。
	LaunchPath string `json:"launchPath,omitempty"`
	// LaunchArgs 是可选启动参数；RunAsAdmin 表示以管理员身份启动。
	LaunchArgs string `json:"launchArgs,omitempty"`
	RunAsAdmin bool   `json:"runAsAdmin,omitempty"`
	// PreLaunchScript / PostExitScript 是可选启动前 / 退出后脚本（bat / cmd / ps1）位置。
	PreLaunchScript string `json:"preLaunchScript,omitempty"`
	PostExitScript  string `json:"postExitScript,omitempty"`
	// PlayStatus 是游玩状态：想玩 / 在玩 / 玩过 / 搁置 / 弃坑，
	// 取值见 internal/database/library_repo.go 的 PlayStatus* 常量，界面在作品详情 hero 右上角。
	// 注意：独立于标签（work_tags 由标签编辑器整份覆盖写），状态混进标签会在整理标签时被冲掉；
	// 独立成列也便于游戏库筛选与统计。空串 = 未写入状态的老记录，前端按「想玩」显示（与入库默认值等价）。
	PlayStatus string `json:"playStatus,omitempty"`

	// 评分：数据库存两份，网上缓存评价与用户评价。
	//   - WebRating / WebRatingCount：商店页汇总评分（0–5 分制 + 评价条数），入库时写一次；
	//     后续只在抓到的值不同时更新，抓不到或抓到空值保持旧值（见 UpsertLibraryWork 的 CASE）。
	//   - UserRating：用户自己打的分（0–5，0.5 一档），0 = 没有评价，只由 SetUserRating 写入。
	// raw_json 是商店原样数据、重抓整份替换，因此用户评价单独成列。
	WebRating      float64 `json:"webRating"`
	WebRatingCount int64   `json:"webRatingCount"`
	UserRating     float64 `json:"userRating"`

	// WebRatingCheckedDay 是上一次成功查到网上好评率的本地自然日（YYYY-MM-DD）。
	// 按本地自然日节流：Steam 好评率一天只查一次，跨零点才重新放开；与 work_play_time.day 同一套本地日期文本。
	// 只在真的拿到 percent > 0 后写；失败或无评测保持旧值，当天仍可重试（见 internal/service/library_service.go 的 shouldQuerySteamRating）。
	// 空串 = 从没查过。
	WebRatingCheckedDay string `json:"webRatingCheckedDay,omitempty"`

	// 游玩统计字段。
	// QuitGameTimeStamp 是上一次退出游戏的时间，同时充当本次计时的起点：
	//   - 入库时初始化为**添加时间**；
	//   - 每次启动游戏时先临时写成启动时间；
	//   - 退出游戏时写成真正的退出时间，与启动时间相减就是本次游玩时长。
	// 「是不是同一天」用与 TODO 时间筛选同一套时间戳差值思路判定（见 internal/service/game/play_time.go）。
	QuitGameTimeStamp string `json:"quitGameTimeStamp,omitempty"`
	// LastLaunchAt 是上一次启动时间：启动时写、退出后保留，动作栏直接显示。
	LastLaunchAt string `json:"lastLaunchAt,omitempty"`
	// PlayTimeTotalSeconds 是累计运行总时长（秒），每次会话退出时把本次时长累加进来。
	PlayTimeTotalSeconds int64 `json:"playTimeTotalSeconds"`

	// Hero* 指向 covers/ 下已存好的 hero 大图：详情页默认只读这里，本地没有才联网补一张并落盘。
	// 与 Cover* 一样记录目录/相对路径/绝对路径，前端与调试页能直接看到图存在哪里。
	HeroDir     string `json:"heroDir,omitempty"`
	HeroPath    string `json:"heroPath,omitempty"`
	HeroAbsPath string `json:"heroAbsPath,omitempty"`
	HeroBytes   int64  `json:"heroBytes,omitempty"`
	HeroSuffix  string `json:"heroSuffix,omitempty"`
	HeroURL     string `json:"heroUrl,omitempty"`

	// 标签：Tags 是该作品的标签列表，只在 ListLibraryWorks 里填，不是表列。
	// 口径与 /stats 的标签分布一致，按作品二选一：整理过标签（work_tag_edits 有行）只认 work_tags 那份，不再回落抓取标签；
	// 没整理过则取 raw_json.tags ∪ work_tags（逐条添加的标签）。
	// 标签真实存放在 work_tags 表，随列表一并读出供前端筛选，避免每个作品各发一次 GetTags。
	// 其他入口拿到的 Tags 为 nil，表示没查过标签，而不是没有标签。
	Tags []string `json:"tags,omitempty"`

	// 入库时间与最后一次更新时间（由数据库维护）
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// HeroImageFile 是一次 hero 大图的落地记录（与 CoverFile 同构）。
// 一个作品只保留当前这一张 hero（换图时旧文件一起清），直接挂在 library_works 的 hero_* 列上；
// 封面需要保留每次下载的历史，见 CoverFile。
type HeroImageFile struct {
	Dir     string `json:"dir"`     // 相对工作目录，固定 covers
	Path    string `json:"path"`    // 相对路径，如 covers/hero_dlsite_RJ01721474.jpg
	AbsPath string `json:"absPath"` // 绝对路径，读图时用这个
	Bytes   int64  `json:"bytes"`
	Suffix  string `json:"suffix"`
	URL     string `json:"url"` // 这张图从哪来（http 直链 / steam-local:<本机路径>）
}

// PlayTimeDay 是某一天这个作品玩了多久的日桶（work_play_time 一行）。
// 跨午夜的会话会按本地日期切开分别记录：当日部分留下，超出部分记到第二天。
type PlayTimeDay struct {
	Day     string `json:"day"` // 本地日期 YYYY-MM-DD
	Seconds int64  `json:"seconds"`
}

// CoverFile 是一次封面下载的落地记录。
// 同一个作品会被反复下载封面，而下载不覆盖已有文件（重名加 -2 / -3 后缀）；
// 记录每次的文件位置，才能知道磁盘上有哪几张图、分别在哪个目录。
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

// TagSet 是一个作品的标签集合（作品详情页标签 chip 的唯一数据源）。
// 标签有两个来源：抓取来的（DLsite / Steam 元数据里的 tags）与用户自己加的。
// 详情页合并两者供用户整理，保存时整份列表写进 work_tags 并标记 Edited=true，
// 之后重新抓取元数据不会冲掉它。
// Edited=false 表示还没整理过：Tags 里只有逐条添加的标签，前端要再与抓取来的 tags 合并显示。
type TagSet struct {
	Tags   []string `json:"tags"`
	Edited bool     `json:"edited"`
}
