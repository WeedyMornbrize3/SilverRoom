// internal/database/stats_repo_test.go
//
// 分析聚合查询的约定（2026-11-28 新增）：
//   - 日桶是秒数的权威来源，会话表只补充"次数/区间"；
//   - 老数据（只有日桶、没有会话）必须照常出现在时长里，Sessions=0；
//   - 作品被移出游戏库后，它的日桶仍然显示（名字回落成编号），不能凭空消失；
//   - 区间过滤按本地日期文本比较，两头都是闭区间。
package database

import (
	"context"
	"testing"
	"time"

	"SilverRoom/internal/model"
)

// seedSession 写一段会话（同时按会话的起止写日桶，模拟真实结算路径）。
func seedSession(t *testing.T, s *SQLiteService, source, workID string, start, end time.Time) {
	t.Helper()
	days := []model.PlayTimeDay{
		{Day: start.Format("2006-01-02"), Seconds: int64(end.Sub(start).Seconds())},
	}
	if err := s.RecordGameSessionSpan(context.Background(), source, workID, start, end,
		int64(end.Sub(start).Seconds()), days); err != nil {
		t.Fatalf("写入会话失败: %v", err)
	}
}

func TestStats_DayTotals(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	if err := s.UpsertLibraryWork(ctx, ptrWork(sampleWork())); err != nil {
		t.Fatalf("入库失败: %v", err)
	}

	day := time.Date(2026, 11, 20, 20, 0, 0, 0, time.Local)
	seedSession(t, s, SourceDLsite, "RJ01721474", day, day.Add(30*time.Minute))
	seedSession(t, s, SourceDLsite, "RJ01721474", day.Add(2*time.Hour), day.Add(2*time.Hour).Add(15*time.Minute))

	totals, err := s.ListPlayDayTotals(ctx, StatsRange{From: "2026-11-20", To: "2026-11-20"})
	if err != nil {
		t.Fatalf("查询每日时长失败: %v", err)
	}
	if len(totals) != 1 {
		t.Fatalf("应只有一天: %+v", totals)
	}
	if totals[0].Seconds != 45*60 {
		t.Errorf("当天总时长应为 2700 秒，实际 %d", totals[0].Seconds)
	}
	if totals[0].Sessions != 2 {
		t.Errorf("当天应有 2 次会话，实际 %d", totals[0].Sessions)
	}

	// 区间外：一天都查不到
	out, err := s.ListPlayDayTotals(ctx, StatsRange{From: "2026-11-21", To: "2026-11-30"})
	if err != nil {
		t.Fatalf("查询每日时长失败: %v", err)
	}
	if len(out) != 0 {
		t.Fatalf("区间外不该有数据: %+v", out)
	}
}

// 老数据：只有日桶、没有会话行 → 时长照常统计，次数为 0。
func TestStats_LegacyDayBucketsStillCount(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	if err := s.UpsertLibraryWork(ctx, ptrWork(sampleWork())); err != nil {
		t.Fatalf("入库失败: %v", err)
	}
	// 不带 startedAt 的旧口径结算（只写账本）
	if err := s.RecordGameSession(ctx, SourceDLsite, "RJ01721474", time.Now(), 1800, []model.PlayTimeDay{
		{Day: "2026-11-01", Seconds: 1800},
	}); err != nil {
		t.Fatalf("旧口径结算失败: %v", err)
	}

	totals, err := s.ListPlayDayTotals(ctx, StatsRange{})
	if err != nil {
		t.Fatalf("查询每日时长失败: %v", err)
	}
	if len(totals) != 1 || totals[0].Seconds != 1800 || totals[0].Sessions != 0 {
		t.Fatalf("老数据应只有时长没有次数: %+v", totals)
	}

	overview, err := s.GetPlayOverview(ctx, StatsRange{})
	if err != nil {
		t.Fatalf("读取总览失败: %v", err)
	}
	if overview.TotalSeconds != 1800 {
		t.Errorf("总时长应为 1800，实际 %d", overview.TotalSeconds)
	}
	if overview.SessionCount != 0 || overview.SessionsTotal != 0 {
		t.Errorf("老数据不该有会话记录: %+v", overview)
	}
}

func TestStats_WorkRanks(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()

	workA := sampleWork()
	workB := sampleWork()
	workB.WorkID = "RJ09999999"
	workB.Name = "第二部作品"
	for _, w := range []model.LibraryWork{workA, workB} {
		if err := s.UpsertLibraryWork(ctx, ptrWork(w)); err != nil {
			t.Fatalf("入库失败: %v", err)
		}
	}

	day := time.Date(2026, 11, 22, 21, 0, 0, 0, time.Local)
	seedSession(t, s, SourceDLsite, "RJ01721474", day, day.Add(2*time.Hour))
	seedSession(t, s, SourceDLsite, "RJ09999999", day.Add(3*time.Hour), day.Add(3*time.Hour).Add(time.Hour))

	ranks, err := s.ListPlayWorkRanks(ctx, StatsRange{}, 10)
	if err != nil {
		t.Fatalf("查询名次失败: %v", err)
	}
	if len(ranks) != 2 {
		t.Fatalf("应有两个作品: %+v", ranks)
	}
	// 排序：RJ01721474 玩了 2 小时 > RJ09999999 1 小时
	if ranks[0].WorkID != "RJ01721474" || ranks[0].Seconds != 7200 {
		t.Errorf("第一名应是 RJ01721474（7200 秒）: %+v", ranks[0])
	}
	if ranks[0].Name == "" {
		t.Error("名次应带上作品名")
	}
	if ranks[0].Sessions != 1 || ranks[0].LastPlayedAt == "" {
		t.Errorf("名次应带次数与最后一次时间: %+v", ranks[0])
	}

	// limit 生效
	top1, err := s.ListPlayWorkRanks(ctx, StatsRange{}, 1)
	if err != nil {
		t.Fatalf("查询名次失败: %v", err)
	}
	if len(top1) != 1 {
		t.Fatalf("limit=1 应只返回一条: %+v", top1)
	}
}

// 作品被移出游戏库：日桶还在（独立表），名字回落成编号。
func TestStats_RanksKeepOrphanWorks(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	work := sampleWork()
	if err := s.UpsertLibraryWork(ctx, ptrWork(work)); err != nil {
		t.Fatalf("入库失败: %v", err)
	}
	day := time.Date(2026, 11, 23, 19, 0, 0, 0, time.Local)
	seedSession(t, s, SourceDLsite, "RJ01721474", day, day.Add(time.Hour))

	if err := s.DeleteLibraryWork(ctx, SourceDLsite, "RJ01721474"); err != nil {
		t.Fatalf("删除作品失败: %v", err)
	}

	ranks, err := s.ListPlayWorkRanks(ctx, StatsRange{}, 10)
	if err != nil {
		t.Fatalf("查询名次失败: %v", err)
	}
	if len(ranks) != 1 {
		t.Fatalf("删掉的作品仍应保留游玩记录: %+v", ranks)
	}
	if ranks[0].Name != "RJ01721474" {
		t.Errorf("没名字时应回落成编号，实际 %q", ranks[0].Name)
	}
}

func TestStats_SessionSpans(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	if err := s.UpsertLibraryWork(ctx, ptrWork(sampleWork())); err != nil {
		t.Fatalf("入库失败: %v", err)
	}
	start := time.Date(2026, 11, 24, 21, 50, 0, 0, time.Local)
	seedSession(t, s, SourceDLsite, "RJ01721474", start, start.Add(50*time.Minute))

	spans, err := s.ListPlaySessionSpans(ctx, StatsRange{})
	if err != nil {
		t.Fatalf("读取区间失败: %v", err)
	}
	if len(spans) != 1 {
		t.Fatalf("应有一段会话: %+v", spans)
	}
	if !spans[0].StartedAt.Equal(start) {
		t.Errorf("起点不对: %+v", spans[0])
	}
	if got := int(spans[0].EndedAt.Sub(spans[0].StartedAt).Minutes()); got != 50 {
		t.Errorf("时长应为 50 分钟，实际 %d", got)
	}
}

// 来源过滤：只看 steam 时不该出现 dlsite 的记录。
func TestStats_SourceFilter(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()

	dlsite := sampleWork()
	steam := sampleWork()
	steam.Source = SourceSteam
	steam.WorkID = "4122860"
	for _, w := range []model.LibraryWork{dlsite, steam} {
		if err := s.UpsertLibraryWork(ctx, ptrWork(w)); err != nil {
			t.Fatalf("入库失败: %v", err)
		}
	}

	day := time.Date(2026, 11, 25, 20, 0, 0, 0, time.Local)
	seedSession(t, s, SourceDLsite, "RJ01721474", day, day.Add(time.Hour))
	seedSession(t, s, SourceSteam, "4122860", day.Add(2*time.Hour), day.Add(2*time.Hour).Add(2*time.Hour))

	all, err := s.ListPlayWorkRanks(ctx, StatsRange{}, 10)
	if err != nil {
		t.Fatalf("查询名次失败: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("不过滤应有两个作品: %+v", all)
	}

	steamOnly, err := s.ListPlayWorkRanks(ctx, StatsRange{Source: SourceSteam}, 10)
	if err != nil {
		t.Fatalf("查询名次失败: %v", err)
	}
	if len(steamOnly) != 1 || steamOnly[0].Source != SourceSteam {
		t.Fatalf("来源过滤没生效: %+v", steamOnly)
	}
}

// ptrWork 取地址（测试里写 UpsertLibraryWork(ctx, &work) 需要它）。
func ptrWork(work model.LibraryWork) *model.LibraryWork {
	return &work
}

// 作品过滤（2026-12-03 作品详情页「游戏统计」tab 要复用这套聚合）：
// 只要把 WorkID 填上，五个接口都应该只算这一个作品；
// 另外 SessionsTotal / SessionsSince 是「全历史」口径 —— 它不受区间影响，
// 但**必须**受作品限制，否则作品页会误以为有时段数据。
func TestStats_WorkIDFilter(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()

	target := sampleWork()
	target.WorkID = "RJ01721474"
	target.Name = "目标作品"
	other := sampleWork()
	other.WorkID = "RJ09999999"
	other.Name = "别的作品"
	for _, w := range []model.LibraryWork{target, other} {
		if err := s.UpsertLibraryWork(ctx, ptrWork(w)); err != nil {
			t.Fatalf("入库失败: %v", err)
		}
	}

	day := time.Date(2026, 11, 26, 20, 0, 0, 0, time.Local)
	seedSession(t, s, SourceDLsite, "RJ01721474", day, day.Add(2*time.Hour))
	seedSession(t, s, SourceDLsite, "RJ09999999", day.Add(3*time.Hour), day.Add(4*time.Hour))

	r := StatsRange{WorkID: "rj01721474"} // 顺带验一下大小写归一化

	overview, err := s.GetPlayOverview(ctx, r)
	if err != nil {
		t.Fatalf("读取总览失败: %v", err)
	}
	if overview.TotalSeconds != 7200 || overview.SessionCount != 1 || overview.WorkCount != 1 {
		t.Errorf("作品过滤没生效: %+v", overview)
	}
	if overview.SessionsTotal != 1 {
		t.Errorf("SessionsTotal 应只算这个作品（1），实际 %d", overview.SessionsTotal)
	}

	days, err := s.ListPlayDayTotals(ctx, r)
	if err != nil {
		t.Fatalf("查询每日时长失败: %v", err)
	}
	if len(days) != 1 || days[0].Seconds != 7200 || days[0].Sessions != 1 {
		t.Errorf("单日时长应只算这个作品: %+v", days)
	}

	ranks, err := s.ListPlayWorkRanks(ctx, r, 10)
	if err != nil {
		t.Fatalf("查询名次失败: %v", err)
	}
	if len(ranks) != 1 || ranks[0].WorkID != "RJ01721474" || ranks[0].Seconds != 7200 {
		t.Errorf("名次应只有目标作品: %+v", ranks)
	}

	spans, err := s.ListPlaySessionSpans(ctx, r)
	if err != nil {
		t.Fatalf("读取区间失败: %v", err)
	}
	if len(spans) != 1 || spans[0].WorkID != "RJ01721474" {
		t.Errorf("会话区间应只有目标作品: %+v", spans)
	}

	// 一个从来没玩过的作品：处处为空，不能报错
	empty := StatsRange{WorkID: "RJ00000000"}
	emptyOverview, err := s.GetPlayOverview(ctx, empty)
	if err != nil {
		t.Fatalf("空作品不该报错: %v", err)
	}
	if emptyOverview.TotalSeconds != 0 || emptyOverview.SessionsTotal != 0 {
		t.Errorf("没玩过的作品应全是 0: %+v", emptyOverview)
	}
}

// ===== 标签分布（ListPlayTagCounts）=====
//
// 口径（2026-12-10 用户确认，2026-12-13 用户「去除这条限制 其他保持现状」后扩成）：
//   - 入选作品 = 区间内 work_play_time.seconds > 0 的那些；
//   - 标签按作品二选一：整理过（work_tag_edits 有行）只认 work_tags，
//     没整理过就认 raw_json 里抓取来的 tags；
//   - 计数单位是**作品数**，不是标签出现次数。
func TestStats_TagCounts(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()

	// ① 全新库、work_tags 表都还没建：必须返回空切片 + nil（不能报错）
	empty, err := s.ListPlayTagCounts(ctx, StatsRange{}, 10)
	if err != nil {
		t.Fatalf("空库查标签分布不该报错: %v", err)
	}
	if len(empty) != 0 {
		t.Fatalf("空库应返回空结果: %+v", empty)
	}

	// ② 两部作品入库，都打上标签；只有 A 有游玩时长
	a := sampleWork()
	a.WorkID = "RJ01111111"
	if err := s.UpsertLibraryWork(ctx, &a); err != nil {
		t.Fatalf("入库 A 失败: %v", err)
	}
	b := sampleWork()
	b.WorkID = "RJ02222222"
	if err := s.UpsertLibraryWork(ctx, &b); err != nil {
		t.Fatalf("入库 B 失败: %v", err)
	}

	if err := s.SaveWorkTags(ctx, SourceDLsite, "RJ01111111", []string{"RPG", "汉化"}); err != nil {
		t.Fatalf("写 A 标签失败: %v", err)
	}
	if err := s.SaveWorkTags(ctx, SourceDLsite, "RJ02222222", []string{"RPG"}); err != nil {
		t.Fatalf("写 B 标签失败: %v", err)
	}

	day := time.Date(2026, 11, 20, 20, 0, 0, 0, time.Local)
	seedSession(t, s, SourceDLsite, "RJ01111111", day, day.Add(30*time.Minute))

	counts, err := s.ListPlayTagCounts(ctx, StatsRange{From: "2026-11-20", To: "2026-11-20"}, 0)
	if err != nil {
		t.Fatalf("查标签分布失败: %v", err)
	}
	// 只有 A 有时长，所以只算 A 的两个标签；B 的 RPG 不该被算进来
	if len(counts) != 2 {
		t.Fatalf("应只有 A 的 2 个标签，实际 %+v", counts)
	}
	byTag := make(map[string]model.PlayTagCount, len(counts))
	for _, item := range counts {
		byTag[item.Tag] = item
	}
	for _, tag := range []string{"RPG", "汉化"} {
		item, ok := byTag[tag]
		if !ok {
			t.Fatalf("缺少标签 %q：%+v", tag, counts)
		}
		if item.Works != 1 {
			t.Errorf("标签 %q 应只有 1 部作品，实际 %d", tag, item.Works)
		}
		if item.Seconds != 30*60 {
			t.Errorf("标签 %q 的时长应为 1800 秒，实际 %d", tag, item.Seconds)
		}
	}

	// ③ B 也开始有游玩时长：RPG 变成 2 部作品（并列时按标签名升序）
	seedSession(t, s, SourceDLsite, "RJ02222222", day, day.Add(10*time.Minute))
	counts, err = s.ListPlayTagCounts(ctx, StatsRange{From: "2026-11-20", To: "2026-11-20"}, 0)
	if err != nil {
		t.Fatalf("查标签分布失败: %v", err)
	}
	if len(counts) != 2 || counts[0].Tag != "RPG" || counts[0].Works != 2 {
		t.Fatalf("应 RPG(2) 排第一: %+v", counts)
	}
	// A 30min + B 10min 都带 RPG，所以累计 2400 秒
	if counts[0].Seconds != 40*60 {
		t.Errorf("RPG 的时长应为 2400 秒，实际 %d", counts[0].Seconds)
	}

	// ④ 区间外：一天都查不到 → 空结果
	outside, err := s.ListPlayTagCounts(ctx, StatsRange{From: "2026-11-25", To: "2026-11-26"}, 0)
	if err != nil {
		t.Fatalf("查区间外标签分布失败: %v", err)
	}
	if len(outside) != 0 {
		t.Errorf("区间外不该有标签: %+v", outside)
	}

	// ⑤ limit 生效
	limited, err := s.ListPlayTagCounts(ctx, StatsRange{From: "2026-11-20", To: "2026-11-20"}, 1)
	if err != nil {
		t.Fatalf("带 limit 查标签分布失败: %v", err)
	}
	if len(limited) != 1 {
		t.Errorf("limit=1 应只返回 1 条，实际 %d", len(limited))
	}

	// ⑥ source 过滤：只查 steam 时一条都不该有
	steamOnly, err := s.ListPlayTagCounts(ctx, StatsRange{From: "2026-11-20", To: "2026-11-20", Source: SourceSteam}, 0)
	if err != nil {
		t.Fatalf("按来源查标签分布失败: %v", err)
	}
	if len(steamOnly) != 0 {
		t.Errorf("只看 steam 时不该有标签: %+v", steamOnly)
	}
}

// ===== 标签来源：抓取来的标签也要算（2026-12-13）=====
//
// 用户原话「当前标签统计是只有自己手动添加过标签的才统计 去除这条限制 其他保持现状」。
// 下面两条就是这条限制的两面：
//   - 从没整理过的作品，标签取自 raw_json（以前这种作品在饼图上完全不存在）；
//   - 整理过的作品只认 work_tags（用户删掉的抓取标签不能再冒出来）。
func TestStats_TagCountsFromRawJSON(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()

	// 从没手动整理过标签：work_tags 是空表，标签只在 raw_json 里。
	// tags 刻意做成 []any 形态：json.Unmarshal 进 map 后就是它，
	// 顺带带上空串 / 两头空白 / 重复，验证清洗（否则会多出切片或重复计作品）。
	scraped := sampleWork()
	scraped.WorkID = "RJ03333333"
	scraped.RawJSON = `{"id":"RJ03333333","name":"抓取来的标签","tags":["RPG"," RPG ",""," 汉化  ",7,{"name":"坏元素"}]}`
	if err := s.UpsertLibraryWork(ctx, ptrWork(scraped)); err != nil {
		t.Fatalf("入库失败: %v", err)
	}

	day := time.Date(2026, 11, 23, 20, 0, 0, 0, time.Local)
	seedSession(t, s, SourceDLsite, "RJ03333333", day, day.Add(20*time.Minute))

	counts, err := s.ListPlayTagCounts(ctx, StatsRange{From: "2026-11-23", To: "2026-11-23"}, 0)
	if err != nil {
		t.Fatalf("查标签分布失败: %v", err)
	}
	// 清洗后应只剩 RPG / 汉化：空白与空串丢掉、重复的按首次出现留一条、非字符串元素丢掉
	if len(counts) != 2 {
		t.Fatalf("应只统计清洗后的 2 个抓取标签，实际 %+v", counts)
	}
	byTag := make(map[string]model.PlayTagCount, len(counts))
	for _, item := range counts {
		byTag[item.Tag] = item
	}
	for _, tag := range []string{"RPG", "汉化"} {
		item, ok := byTag[tag]
		if !ok {
			t.Fatalf("缺少标签 %q：%+v", tag, counts)
		}
		// 作品数按作品计：raw_json 里重复的 RPG 只能算 1 部
		if item.Works != 1 {
			t.Errorf("标签 %q 应只有 1 部作品，实际 %d", tag, item.Works)
		}
		if item.Seconds != 20*60 {
			t.Errorf("标签 %q 的时长应为 1200 秒，实际 %d", tag, item.Seconds)
		}
	}
}

// 整理过的作品：抓取来的旧标签必须彻底消失 —— 用户删掉的就是删掉了。
//
// work_tag_edits 的语义是「这个作品的标签被用户整份改写过」（每作品一行），
// 所以它才是"以 work_tags 为准"的开关；光看 work_tags 有没有行分不清
// 「从没整理过」与「整理成空列表」，后者必须显示为没有标签。
func TestStats_TagCountsEditedWorkIgnoresRawJSON(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()

	edited := sampleWork()
	edited.WorkID = "RJ04444444"
	edited.RawJSON = `{"id":"RJ04444444","name":"整理过的作品","tags":["抓取标签A","抓取标签B"]}`
	if err := s.UpsertLibraryWork(ctx, ptrWork(edited)); err != nil {
		t.Fatalf("入库失败: %v", err)
	}
	// 只保留一个自建标签：抓取的 A / B 都被用户删掉了
	if err := s.SaveWorkTags(ctx, SourceDLsite, "RJ04444444", []string{"自建标签"}); err != nil {
		t.Fatalf("写标签失败: %v", err)
	}

	day := time.Date(2026, 11, 24, 20, 0, 0, 0, time.Local)
	seedSession(t, s, SourceDLsite, "RJ04444444", day, day.Add(15*time.Minute))

	counts, err := s.ListPlayTagCounts(ctx, StatsRange{From: "2026-11-24", To: "2026-11-24"}, 0)
	if err != nil {
		t.Fatalf("查标签分布失败: %v", err)
	}
	if len(counts) != 1 || counts[0].Tag != "自建标签" || counts[0].Works != 1 {
		t.Fatalf("整理过的作品应只算 work_tags 里的『自建标签』: %+v", counts)
	}
	if counts[0].Seconds != 15*60 {
		t.Errorf("『自建标签』的时长应为 900 秒，实际 %d", counts[0].Seconds)
	}

	// 整理成**空列表**同样要算"整理过"：这个作品一个标签都不贡献，
	// 绝不能因为它 work_tags 是空的就回落到抓取标签。
	cleared := sampleWork()
	cleared.WorkID = "RJ05555555"
	cleared.RawJSON = `{"id":"RJ05555555","name":"标签被清空的作品","tags":["抓取标签A"]}`
	if err := s.UpsertLibraryWork(ctx, ptrWork(cleared)); err != nil {
		t.Fatalf("入库失败: %v", err)
	}
	if err := s.SaveWorkTags(ctx, SourceDLsite, "RJ05555555", []string{}); err != nil {
		t.Fatalf("清空标签失败: %v", err)
	}
	seedSession(t, s, SourceDLsite, "RJ05555555", day, day.Add(10*time.Minute))

	counts, err = s.ListPlayTagCounts(ctx, StatsRange{From: "2026-11-24", To: "2026-11-24"}, 0)
	if err != nil {
		t.Fatalf("查标签分布失败: %v", err)
	}
	if len(counts) != 1 || counts[0].Tag != "自建标签" {
		t.Fatalf("标签被清空的作品不该贡献任何标签: %+v", counts)
	}
}

// 没整理过（work_tag_edits 没行）但 work_tags 里有行：那是旧版本「逐条加标签」
// 存下来的用户自建标签，详情页会把它和抓取标签合并显示，统计必须跟着这个口径 ——
// 既不能把它当成"整理过"（那样抓取标签会消失），也不能只看 raw_json（那样用户自己
// 加过的标签会从饼图上消失）。
func TestStats_TagCountsLegacyPerTagAddsStillCount(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()

	work := sampleWork()
	work.WorkID = "RJ06666666"
	work.RawJSON = `{"id":"RJ06666666","name":"旧版逐条加过标签","tags":["抓取标签A"]}`
	if err := s.UpsertLibraryWork(ctx, ptrWork(work)); err != nil {
		t.Fatalf("入库失败: %v", err)
	}
	// 直接往 work_tags 写一行、不写 edits 标记：复刻旧版本逐条添加留下的状态
	if err := s.ensureWorkTagsTable(ctx); err != nil {
		t.Fatalf("建表失败: %v", err)
	}
	if err := s.Execute(ctx,
		`INSERT INTO work_tags (source, work_id, tag) VALUES (?, ?, ?)`,
		SourceDLsite, "RJ06666666", "旧版自建标签"); err != nil {
		t.Fatalf("写旧标签失败: %v", err)
	}

	day := time.Date(2026, 11, 25, 20, 0, 0, 0, time.Local)
	seedSession(t, s, SourceDLsite, "RJ06666666", day, day.Add(5*time.Minute))

	counts, err := s.ListPlayTagCounts(ctx, StatsRange{From: "2026-11-25", To: "2026-11-25"}, 0)
	if err != nil {
		t.Fatalf("查标签分布失败: %v", err)
	}
	if len(counts) != 2 {
		t.Fatalf("抓取标签与旧版自建标签都应统计: %+v", counts)
	}
	byTag := make(map[string]model.PlayTagCount, len(counts))
	for _, item := range counts {
		byTag[item.Tag] = item
	}
	for _, tag := range []string{"抓取标签A", "旧版自建标签"} {
		item, ok := byTag[tag]
		if !ok {
			t.Fatalf("缺少标签 %q：%+v", tag, counts)
		}
		if item.Works != 1 || item.Seconds != 5*60 {
			t.Errorf("标签 %q 应为 1 部作品 / 300 秒，实际 %+v", tag, item)
		}
	}
}
