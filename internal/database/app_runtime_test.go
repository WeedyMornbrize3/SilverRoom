// internal/database/app_runtime_test.go
//
// 应用运行时长持久化层的约定：跨本地日切分、心跳结算、关闭过期会话与区间过滤。

package database

import (
	"context"
	"testing"
	"time"
)

func TestAppRuntime_CrossMidnightSplit(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()

	start := time.Date(2026, 1, 1, 23, 50, 0, 0, time.Local)
	end := time.Date(2026, 1, 2, 0, 10, 0, 0, time.Local)
	id, err := s.StartAppRuntimeSession(ctx, start)
	if err != nil {
		t.Fatalf("开启会话失败: %v", err)
	}
	if id == 0 {
		t.Fatal("新会话编号不应为 0")
	}
	if err := s.EndAppRuntimeSession(ctx, id, end); err != nil {
		t.Fatalf("结算会话失败: %v", err)
	}

	days, err := s.ListAppRuntimeDays(ctx, "", "")
	if err != nil {
		t.Fatalf("读取每日时长失败: %v", err)
	}
	if len(days) != 2 {
		t.Fatalf("跨午夜应切成两天，实际 %+v", days)
	}
	if days[0].Day != "2026-01-01" || days[0].Seconds != 600 {
		t.Errorf("第一天应为 2026-01-01 / 600 秒，实际 %+v", days[0])
	}
	if days[1].Day != "2026-01-02" || days[1].Seconds != 600 {
		t.Errorf("第二天应为 2026-01-02 / 600 秒，实际 %+v", days[1])
	}
}

func TestAppRuntime_HeartbeatSettlement(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()

	start := time.Date(2026, 2, 1, 10, 0, 0, 0, time.Local)
	id, err := s.StartAppRuntimeSession(ctx, start)
	if err != nil {
		t.Fatalf("开启会话失败: %v", err)
	}
	if err := s.TouchAppRuntimeSession(ctx, id, start.Add(30*time.Minute)); err != nil {
		t.Fatalf("刷新心跳失败: %v", err)
	}

	// 未结束会话按 heartbeat_at 结算
	days, err := s.ListAppRuntimeDays(ctx, "", "")
	if err != nil {
		t.Fatalf("读取每日时长失败: %v", err)
	}
	if len(days) != 1 || days[0].Day != "2026-02-01" || days[0].Seconds != 1800 {
		t.Fatalf("心跳结算应为 1800 秒，实际 %+v", days)
	}

	// 结束会话以 ended_at 为准
	if err := s.EndAppRuntimeSession(ctx, id, start.Add(45*time.Minute)); err != nil {
		t.Fatalf("结算会话失败: %v", err)
	}
	days, err = s.ListAppRuntimeDays(ctx, "", "")
	if err != nil {
		t.Fatalf("读取每日时长失败: %v", err)
	}
	if len(days) != 1 || days[0].Seconds != 2700 {
		t.Fatalf("结算后应为 2700 秒，实际 %+v", days)
	}

	// 已结束会话再刷新心跳不应生效
	if err := s.TouchAppRuntimeSession(ctx, id, start.Add(2*time.Hour)); err != nil {
		t.Fatalf("刷新已结束会话心跳失败: %v", err)
	}
	days, _ = s.ListAppRuntimeDays(ctx, "", "")
	if len(days) != 1 || days[0].Seconds != 2700 {
		t.Fatalf("已结束会话的心跳不应改变时长，实际 %+v", days)
	}
}

func TestAppRuntime_CloseStale(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()

	start := time.Date(2026, 3, 1, 9, 0, 0, 0, time.Local)
	id, err := s.StartAppRuntimeSession(ctx, start)
	if err != nil {
		t.Fatalf("开启会话失败: %v", err)
	}
	if err := s.TouchAppRuntimeSession(ctx, id, start.Add(10*time.Minute)); err != nil {
		t.Fatalf("刷新心跳失败: %v", err)
	}
	// 异常数据：heartbeat_at 早于 started_at，结算时应按 started_at
	weirdStart, weirdHeartbeat := int64(2000), int64(1000)
	if err := s.Execute(ctx,
		`INSERT INTO app_runtime_sessions (started_at, ended_at, heartbeat_at) VALUES (?, 0, ?)`,
		weirdStart, weirdHeartbeat); err != nil {
		t.Fatalf("插入异常会话失败: %v", err)
	}

	if err := s.CloseStaleAppRuntimeSessions(ctx); err != nil {
		t.Fatalf("关闭过期会话失败: %v", err)
	}

	rows, err := s.Query(ctx, `SELECT id, started_at, ended_at, heartbeat_at FROM app_runtime_sessions ORDER BY id ASC`)
	if err != nil {
		t.Fatalf("读取会话失败: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("应有 2 条会话，实际 %d", len(rows))
	}
	if got := intOf(rows[0]["ended_at"]); got != start.Add(10*time.Minute).Unix() {
		t.Errorf("正常会话应按 heartbeat_at 结束，实际 ended_at=%d", got)
	}
	if got := intOf(rows[1]["ended_at"]); got != weirdStart {
		t.Errorf("心跳早于起点时应按 started_at 结束，实际 ended_at=%d", got)
	}

	// 再次关闭幂等：已结束会话不再变化
	if err := s.CloseStaleAppRuntimeSessions(ctx); err != nil {
		t.Fatalf("重复关闭过期会话失败: %v", err)
	}
	rows, _ = s.Query(ctx, `SELECT id, ended_at FROM app_runtime_sessions ORDER BY id ASC`)
	if intOf(rows[0]["ended_at"]) != start.Add(10*time.Minute).Unix() || intOf(rows[1]["ended_at"]) != weirdStart {
		t.Errorf("重复关闭不应改写已结束会话: %+v", rows)
	}
}

func TestAppRuntime_RangeFilter(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()

	type span struct {
		start time.Time
		end   time.Time
	}
	spans := []span{
		{time.Date(2026, 4, 1, 10, 0, 0, 0, time.Local), time.Date(2026, 4, 1, 10, 10, 0, 0, time.Local)}, // 600
		{time.Date(2026, 4, 2, 11, 0, 0, 0, time.Local), time.Date(2026, 4, 2, 11, 10, 0, 0, time.Local)}, // 600
		{time.Date(2026, 4, 2, 12, 0, 0, 0, time.Local), time.Date(2026, 4, 2, 12, 5, 0, 0, time.Local)},  // 300
		{time.Date(2026, 4, 3, 13, 0, 0, 0, time.Local), time.Date(2026, 4, 3, 13, 10, 0, 0, time.Local)}, // 600
	}
	for _, sp := range spans {
		id, err := s.StartAppRuntimeSession(ctx, sp.start)
		if err != nil {
			t.Fatalf("开启会话失败: %v", err)
		}
		if err := s.EndAppRuntimeSession(ctx, id, sp.end); err != nil {
			t.Fatalf("结算会话失败: %v", err)
		}
	}

	days, err := s.ListAppRuntimeDays(ctx, "2026-04-02", "2026-04-03")
	if err != nil {
		t.Fatalf("按区间读取失败: %v", err)
	}
	if len(days) != 2 {
		t.Fatalf("区间内应有 2 天，实际 %+v", days)
	}
	if days[0].Day != "2026-04-02" || days[0].Seconds != 900 {
		t.Errorf("2026-04-02 应为 900 秒，实际 %+v", days[0])
	}
	if days[1].Day != "2026-04-03" || days[1].Seconds != 600 {
		t.Errorf("2026-04-03 应为 600 秒，实际 %+v", days[1])
	}

	// 只限下界
	days, err = s.ListAppRuntimeDays(ctx, "2026-04-02", "")
	if err != nil {
		t.Fatalf("只限下界读取失败: %v", err)
	}
	if len(days) != 2 || days[0].Day != "2026-04-02" || days[1].Day != "2026-04-03" {
		t.Errorf("只限下界结果不对: %+v", days)
	}

	// 只限上界
	days, err = s.ListAppRuntimeDays(ctx, "", "2026-04-01")
	if err != nil {
		t.Fatalf("只限上界读取失败: %v", err)
	}
	if len(days) != 1 || days[0].Day != "2026-04-01" || days[0].Seconds != 600 {
		t.Errorf("只限上界结果不对: %+v", days)
	}

	// 区间内没有数据：返回空，不编造 0 秒的行
	days, err = s.ListAppRuntimeDays(ctx, "2026-04-05", "2026-04-06")
	if err != nil {
		t.Fatalf("空区间读取失败: %v", err)
	}
	if len(days) != 0 {
		t.Errorf("空区间应返回空结果，实际 %+v", days)
	}

	// 起止颠倒：返回空
	days, err = s.ListAppRuntimeDays(ctx, "2026-04-03", "2026-04-01")
	if err != nil || len(days) != 0 {
		t.Errorf("起止颠倒应返回空结果，实际 days=%+v err=%v", days, err)
	}

	// 无效日期
	for _, bad := range []string{"2026-4-1", "2026-13-01", "abc", "2026-04-01x"} {
		if _, err := s.ListAppRuntimeDays(ctx, bad, ""); err == nil {
			t.Errorf("from=%q 应返回日期错误", bad)
		}
		if _, err := s.ListAppRuntimeDays(ctx, "", bad); err == nil {
			t.Errorf("to=%q 应返回日期错误", bad)
		}
	}
}

func TestAppRuntime_EndNotBeforeStart(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()

	start := time.Date(2026, 5, 1, 10, 0, 0, 0, time.Local)
	id, err := s.StartAppRuntimeSession(ctx, start)
	if err != nil {
		t.Fatalf("开启会话失败: %v", err)
	}
	if err := s.EndAppRuntimeSession(ctx, id, start.Add(-time.Hour)); err != nil {
		t.Fatalf("结算会话失败: %v", err)
	}
	row, err := s.QueryRow(ctx, `SELECT ended_at FROM app_runtime_sessions WHERE id = ?`, id)
	if err != nil {
		t.Fatalf("读取会话失败: %v", err)
	}
	if got := intOf(row["ended_at"]); got != start.Unix() {
		t.Errorf("ended_at 不应早于 started_at，实际 %d", got)
	}
	days, err := s.ListAppRuntimeDays(ctx, "", "")
	if err != nil {
		t.Fatalf("读取每日时长失败: %v", err)
	}
	if len(days) != 0 {
		t.Errorf("零时长会话不应产生天数，实际 %+v", days)
	}
}
