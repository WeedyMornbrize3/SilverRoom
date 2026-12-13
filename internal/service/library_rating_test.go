// internal/service/library_rating_test.go
//
// Steam 好评率「同一本地自然日只成功查一次」的测试（2026-12-10 用户口径）。
//
// 为什么必须测：这条规则全部落在一个闸门函数里（fetchSteamRatingGated），
// 而它有四个调用点（入库前补分、老记录 backfill、复用分支、刷新路径）。
// 一旦判据写反（比如失败也记日期、或者按滚动 24 小时算），症状是「评分永远
// 不更新」或「每次点开都打一次 GetItems」，两者都不好从界面上看出来。
//
// 用假 fetcher + 真临时库，不联网：只验证「该不该查、查到了记什么日期」。
package service

import (
	"context"
	"testing"
	"time"

	"SilverRoom/internal/database"
	"SilverRoom/internal/model"
)

// fakeReviewFetcher 造一个可数次的假 FetchSteamReviewSummary。
// 返回 percent <= 0 或 ok=false 就是「没查到」。
func fakeReviewFetcher(percent int, count int64, ok bool, calls *int) steamReviewFetcher {
	return func(ctx context.Context, appID string) (int, int64, bool) {
		if calls != nil {
			*calls = *calls + 1
		}
		return percent, count, ok
	}
}

// seedSteamWork 造一条已入库的 steam 作品，checkedDay 为空的表示"从没成功查过"。
func seedSteamWork(t *testing.T, db *database.SQLiteService, appID, checkedDay string) {
	t.Helper()
	seedSteamWorkWithRating(t, db, appID, checkedDay, 0, 0)
}

// seedSteamWorkWithRating 同上，但库里已经有分数 —— 用来复现"日期是今天、分也在"
// 与"日期是今天、分却是 0"这两种状态（后者就是 2026-12-13 那个 bug 的现场）。
func seedSteamWorkWithRating(t *testing.T, db *database.SQLiteService, appID, checkedDay string, rating float64, count int64) {
	t.Helper()
	if err := db.UpsertLibraryWork(context.Background(), &model.LibraryWork{
		Source:              database.SourceSteam,
		WorkID:              appID,
		Name:                "测试游戏",
		RawJSON:             `{"id":"` + appID + `","name":"测试游戏"}`,
		WebRating:           rating,
		WebRatingCount:      count,
		WebRatingCheckedDay: checkedDay,
	}); err != nil {
		t.Fatalf("准备已入库作品失败: %v", err)
	}
}

// skipNearLocalMidnight 挡住「跑测试时正好跨过本地零点」这一种假失败。
//
// 这些用例的判据是**当天**的日期，若测试执行跨过零点，第一次查询记的是昨天、
// 第二次问的是今天，「同一天不该再查」自然不成立。不是代码问题，
// 所以临近零点时直接跳过（正常时段一秒内就跑完，几乎不会触发）。
func skipNearLocalMidnight(t *testing.T) {
	t.Helper()
	now := time.Now().In(steamRatingLocation)
	next := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, steamRatingLocation).Add(24 * time.Hour)
	if next.Sub(now) < 2*time.Second {
		t.Skip("距离本地零点不足 2 秒，跨日会让日期断言失真，跳过")
	}
}

// 判据本身：只有「上次成功日期 == 今天」才不该查。
// 顺带钉住两条容易写反的边界：失败留下的空日期必须放行；日期不是滚动 24 小时，
// 昨天的日期（哪怕只差一两个小时）也算「该查」。
//
// 2026-12-13 收紧后多了一个入参 hasRating：「今天查过」还不够，**库里必须真有分**才跳过。
// 这是修「评分拉取成功后没保存、导致网络评分一整天不显示」那个 bug 的关键 ——
// 库里有 0 分 + 今天日期这种脏状态必须能自愈，不能再被日期挡住。
func TestShouldQuerySteamRating(t *testing.T) {
	cases := []struct {
		name      string
		lastDay   string
		today     string
		hasRating bool
		want      bool
	}{
		{"从没查过（老库空串）", "", "2026-12-10", false, true},
		{"今天已经成功查过且有分", "2026-12-10", "2026-12-10", true, false},
		{"昨天查过（跨零点就该重新查）", "2026-12-09", "2026-12-10", true, true},
		{"日期带空白也认成同一天", " 2026-12-10 ", "2026-12-10", true, false},
		{"算不出今天（时钟异常）时不要一直关着查询", "2026-12-10", "", true, true},
		// 关键的一条：日期写着今天、但库里没有分（旧 bug 留下的脏状态）→ 必须放行
		{"今天查过但库里没有分（脏状态要能自愈）", "2026-12-10", "2026-12-10", false, true},
	}
	for _, tc := range cases {
		if got := shouldQuerySteamRating(tc.lastDay, tc.today, tc.hasRating); got != tc.want {
			t.Errorf("%s: shouldQuerySteamRating(%q, %q, %v) = %v，期望 %v",
				tc.name, tc.lastDay, tc.today, tc.hasRating, got, tc.want)
		}
	}
}

// 同一天第二次必须判定为「不该查」：一个网络请求都不发，且库里日期不变。
func TestFetchSteamRatingGated_SecondCallSameDaySkipped(t *testing.T) {
	skipNearLocalMidnight(t)
	db := newTestDB(t)
	ctx := context.Background()
	const appID = "1229490"
	seedSteamWork(t, db, appID, "")

	calls := 0
	first, ok := fetchSteamRatingGated(ctx, db, appID, false, fakeReviewFetcher(98, 3190, true, &calls))
	if !ok {
		t.Fatal("第一次应该真的去查")
	}
	if calls != 1 {
		t.Fatalf("第一次应该只发 1 次请求，实际 %d 次", calls)
	}
	if first.Rating != 4.9 {
		t.Fatalf("好评率 98%% 应换算成 4.9 分，实际 %v", first.Rating)
	}
	if first.Day != localDay(time.Now()) {
		t.Fatalf("记录的日期应该是本地自然日 %s，实际 %s", localDay(time.Now()), first.Day)
	}
	// 成功之后库里应该已经把「今天的日期 + 分数」一起写进去了（2026-12-13：
	// 这两件事必须在同一次写里落地，否则就会出现"日期有了、分没有"的脏状态）
	stored, storedCount, storedDay, err := db.GetWebRatingState(ctx, database.SourceSteam, appID)
	if err != nil {
		t.Fatalf("读网上评分状态失败: %v", err)
	}
	if storedDay != first.Day {
		t.Fatalf("成功后库里应记下今天 %q，实际 %q", first.Day, storedDay)
	}
	if stored != first.Rating || storedCount != first.Count {
		t.Fatalf("成功一次就该把分数落库（用户原话「将第一次拉取成功的数据缓存到网络评分」），实际 %v/%d",
			stored, storedCount)
	}

	// 同一天的第二次
	second, ok := fetchSteamRatingGated(ctx, db, appID, false, fakeReviewFetcher(50, 1, true, &calls))
	if ok {
		t.Fatal("同一天第二次不该返回结果（应被闸门挡住）")
	}
	if calls != 1 {
		t.Fatalf("同一天第二次不该再发请求，累计应为 1 次，实际 %d 次", calls)
	}
	if second.Day != "" {
		t.Fatalf("被挡住时不该带日期，实际 %q", second.Day)
	}
}

// 失败不写日期：这次没查到（ok=false 或 percent=0）时库里仍是空，
// 紧接着的第二次照样能再试 —— 这是用户明确要的「失败下次还能试」。
func TestFetchSteamRatingGated_FailureKeepsDayUnset(t *testing.T) {
	skipNearLocalMidnight(t)
	db := newTestDB(t)
	ctx := context.Background()
	const appID = "1229490"
	seedSteamWork(t, db, appID, "")

	calls := 0
	if _, ok := fetchSteamRatingGated(ctx, db, appID, false, fakeReviewFetcher(0, 0, false, &calls)); ok {
		t.Fatal("ok=false 不该被当成查到了")
	}
	if day, err := db.GetWebRatingCheckedDay(ctx, database.SourceSteam, appID); err != nil || day != "" {
		t.Fatalf("失败时不该写查询日期，实际 %q（err=%v）", day, err)
	}

	// percent=0（有响应但没有评测）同样按失败处理
	if _, ok := fetchSteamRatingGated(ctx, db, appID, false, fakeReviewFetcher(0, 12, true, &calls)); ok {
		t.Fatal("percent=0 不该被当成查到了")
	}
	if day, _ := db.GetWebRatingCheckedDay(ctx, database.SourceSteam, appID); day != "" {
		t.Fatalf("percent=0 时不该写查询日期，实际 %q", day)
	}

	// 失败之后仍然可以再试：这一次查到了，才把日期落下
	if _, ok := fetchSteamRatingGated(ctx, db, appID, false, fakeReviewFetcher(88, 500, true, &calls)); !ok {
		t.Fatal("失败之后的第二次应该还能再查")
	}
	if calls != 3 {
		t.Fatalf("三次调用应该各发一次请求，实际 %d 次", calls)
	}
	if day, _ := db.GetWebRatingCheckedDay(ctx, database.SourceSteam, appID); day != localDay(time.Now()) {
		t.Fatalf("成功之后应记下今天，实际 %q", day)
	}
}

// 昨天成功查过的老记录，今天要重新查（比的是自然日，不是滚动 24 小时）。
func TestFetchSteamRatingGated_YesterdayIsStale(t *testing.T) {
	skipNearLocalMidnight(t)
	db := newTestDB(t)
	ctx := context.Background()
	const appID = "1229490"
	seedSteamWork(t, db, appID, "2026-12-09")

	calls := 0
	result, ok := fetchSteamRatingGated(ctx, db, appID, false, fakeReviewFetcher(96, 100, true, &calls))
	if !ok {
		t.Fatal("昨天查过的记录今天应该重新查")
	}
	if calls != 1 {
		t.Fatalf("应该发 1 次请求，实际 %d 次", calls)
	}
	if result.Day != localDay(time.Now()) {
		t.Fatalf("日期应更新为今天，实际 %q", result.Day)
	}
}

// 没挂库（db=nil，调试页/单测里常见）时不能因为节流把功能整个关掉：每次都真查。
func TestFetchSteamRatingGated_WithoutDBAlwaysQueries(t *testing.T) {
	calls := 0
	if _, ok := fetchSteamRatingGated(context.Background(), nil, "1229490", false, fakeReviewFetcher(90, 10, true, &calls)); !ok {
		t.Fatal("没有数据库时也应该去查")
	}
	if _, ok := fetchSteamRatingGated(context.Background(), nil, "1229490", false, fakeReviewFetcher(91, 11, true, &calls)); !ok {
		t.Fatal("没有数据库时第二次也应该去查（无从节流）")
	}
	if calls != 2 {
		t.Fatalf("应该发 2 次请求，实际 %d 次", calls)
	}
}

// ===== 2026-12-13 修 «评分拉取成功但没保存» 后补的用例 =====

// 「日期写着今天、库里却没有分」这种脏状态必须能自愈：
// 旧版实现把"记日期"和"落分数"分成两步，第二步没落地就会留下这种记录，
// 而闸门只看日期 → 这一整天都不再请求、界面上的网络评分永远是空的
// （用户原话：「评分拉取成功一次后没有重复拉取 但没有保存拉取数据 导致网络评分不显示」）。
func TestFetchSteamRatingGated_DirtyDayWithoutRatingSelfHeals(t *testing.T) {
	skipNearLocalMidnight(t)
	db := newTestDB(t)
	ctx := context.Background()
	const appID = "1229490"
	// 日期是今天、分数是 0：正是 bug 留下的现场
	seedSteamWorkWithRating(t, db, appID, localDay(time.Now()), 0, 0)

	calls := 0
	result, ok := fetchSteamRatingGated(ctx, db, appID, false, fakeReviewFetcher(94, 800, true, &calls))
	if !ok {
		t.Fatal("今天查过但库里没有分，应该再查一次把分补上")
	}
	if calls != 1 {
		t.Fatalf("应该发 1 次请求，实际 %d 次", calls)
	}
	if result.Rating <= 0 {
		t.Fatalf("应该拿到分数，实际 %v", result.Rating)
	}
	// 查到了就必须真的落库（这次是分数与日期一起写）
	rating, count, _, err := db.GetWebRatingState(ctx, database.SourceSteam, appID)
	if err != nil {
		t.Fatalf("读网上评分状态失败: %v", err)
	}
	if rating != result.Rating || count != result.Count {
		t.Fatalf("分数应落库为 %v/%d，实际 %v/%d", result.Rating, result.Count, rating, count)
	}
}

// 「日期是今天、分也在」→ 一个请求都不发，直接回报库里那份。
// 这是用户要的「今天都显示当日第一次拉取到的评分」：显示的是当天第一次拿到的分，
// 而不是每次都重查。
func TestFetchSteamRatingGated_TodayAlreadyCachedSkips(t *testing.T) {
	skipNearLocalMidnight(t)
	db := newTestDB(t)
	ctx := context.Background()
	const appID = "1229490"
	seedSteamWorkWithRating(t, db, appID, localDay(time.Now()), 4.85, 307833)

	calls := 0
	if _, ok := fetchSteamRatingGated(ctx, db, appID, false, fakeReviewFetcher(91, 1, true, &calls)); ok {
		t.Fatal("今天已经成功查过且有分，不该再查")
	}
	if calls != 0 {
		t.Fatalf("不该发请求，实际 %d 次", calls)
	}
	if rating, count, _, _ := db.GetWebRatingState(ctx, database.SourceSteam, appID); rating != 4.85 || count != 307833 {
		t.Fatalf("库里那份分不该被改动，实际 %v/%d", rating, count)
	}
}

// 显式「重新抓取元数据」时绕过闸门：用户口径「从新抓取元数据则再次拉取」。
// 这里同时钉住"强刷当天只打一次网络"——同一天第二次强刷直接回报库里那份。
func TestFetchSteamRatingGated_ForceBypassesDayGate(t *testing.T) {
	skipNearLocalMidnight(t)
	db := newTestDB(t)
	ctx := context.Background()
	const appID = "1229490"
	seedSteamWorkWithRating(t, db, appID, localDay(time.Now()), 4.85, 307833)

	calls := 0
	result, ok := fetchSteamRatingGated(ctx, db, appID, true, fakeReviewFetcher(80, 100, true, &calls))
	if !ok {
		t.Fatal("强刷应该绕过按日节流")
	}
	if calls != 1 {
		t.Fatalf("强刷应该真去查一次，实际 %d 次", calls)
	}
	if result.Rating != 4.0 {
		t.Fatalf("强刷应拿到新分 4.0，实际 %v", result.Rating)
	}
	if rating, _, _, _ := db.GetWebRatingState(ctx, database.SourceSteam, appID); rating != 4.0 {
		t.Fatalf("强刷拿到的新分应落库，实际 %v", rating)
	}
}

// 没查到分时**保持原来的评分**（用户原话「评分没成功拉取则保持原来的评分」）：
// 失败路径一个字段都不许写，库里那份旧分与旧日期都原样留着。
func TestFetchSteamRatingGated_FailureKeepsStoredRating(t *testing.T) {
	skipNearLocalMidnight(t)
	db := newTestDB(t)
	ctx := context.Background()
	const appID = "1229490"
	// 昨天的日期 + 有分：今天该去查，但这次网络失败
	seedSteamWorkWithRating(t, db, appID, "2026-12-09", 4.5, 1000)

	calls := 0
	if _, ok := fetchSteamRatingGated(ctx, db, appID, false, fakeReviewFetcher(0, 0, false, &calls)); ok {
		t.Fatal("网络失败不该被当成查到了")
	}
	rating, count, day, err := db.GetWebRatingState(ctx, database.SourceSteam, appID)
	if err != nil {
		t.Fatalf("读网上评分状态失败: %v", err)
	}
	if rating != 4.5 || count != 1000 {
		t.Fatalf("失败时旧分必须原样保留，实际 %v/%d", rating, count)
	}
	if day != "2026-12-09" {
		t.Fatalf("失败时不该改查询日期，实际 %q", day)
	}
}
