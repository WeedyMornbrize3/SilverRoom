// internal/service/appruntime/app_runtime_service_test.go
//
// 应用运行时长服务的生命周期约定：启动开会话、定时心跳、退出结算、重复启停幂等与空库保护。

package appruntime

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"SilverRoom/internal/database"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/sqlite"
)

func newTestRuntimeService(t *testing.T, heartbeat time.Duration) (*AppRuntimeService, *database.SQLiteService) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "runtime.db")
	raw := sqlite.NewWithConfig(&sqlite.Config{DBSource: path})
	if err := raw.Open(); err != nil {
		t.Fatalf("打开测试数据库失败: %v", err)
	}
	t.Cleanup(func() { _ = raw.Close() })
	db := &database.SQLiteService{DB: raw}
	return &AppRuntimeService{DB: db, heartbeatInterval: heartbeat}, db
}

func runtimeSessionRows(t *testing.T, db *database.SQLiteService) []map[string]interface{} {
	t.Helper()
	rows, err := db.Query(context.Background(),
		`SELECT id, started_at, ended_at, heartbeat_at FROM app_runtime_sessions ORDER BY id ASC`)
	if err != nil {
		t.Fatalf("读取会话失败: %v", err)
	}
	return rows
}

func runtimeDaySum(days []AppRuntimeDay) int64 {
	var sum int64
	for _, d := range days {
		sum += d.Seconds
	}
	return sum
}

func TestServiceStartupHeartbeatShutdown(t *testing.T) {
	svc, db := newTestRuntimeService(t, 20*time.Millisecond)
	ctx := context.Background()

	if err := svc.ServiceStartup(ctx, application.ServiceOptions{}); err != nil {
		t.Fatalf("启动服务失败: %v", err)
	}
	rows := runtimeSessionRows(t, db)
	if len(rows) != 1 {
		t.Fatalf("启动后应有 1 条进行中会话，实际 %d", len(rows))
	}
	startedAt := int64Of(rows[0]["started_at"])
	if int64Of(rows[0]["ended_at"]) != 0 {
		t.Fatalf("启动后 ended_at 应为 0，实际 %v", rows[0]["ended_at"])
	}
	if int64Of(rows[0]["heartbeat_at"]) != startedAt {
		t.Fatalf("启动后 heartbeat_at 应等于 started_at，实际 %d vs %d", int64Of(rows[0]["heartbeat_at"]), startedAt)
	}

	// 等心跳跨过 1 秒：heartbeat_at 必须前进，且未结束会话可按心跳读出时长
	time.Sleep(1300 * time.Millisecond)
	rows = runtimeSessionRows(t, db)
	if got := int64Of(rows[0]["heartbeat_at"]); got <= startedAt {
		t.Fatalf("心跳未推进: heartbeat_at=%d started_at=%d", got, startedAt)
	}
	days, err := svc.DayTotals(ctx, "", "")
	if err != nil {
		t.Fatalf("读取每日时长失败: %v", err)
	}
	if runtimeDaySum(days) <= 0 {
		t.Fatalf("心跳推进后应能读出正时长，实际 %+v", days)
	}

	if err := svc.ServiceShutdown(ctx, application.ServiceOptions{}); err != nil {
		t.Fatalf("关闭服务失败: %v", err)
	}
	rows = runtimeSessionRows(t, db)
	if len(rows) != 1 {
		t.Fatalf("关闭后仍应只有 1 条会话，实际 %d", len(rows))
	}
	endedAt := int64Of(rows[0]["ended_at"])
	if endedAt <= 0 || endedAt < startedAt {
		t.Fatalf("关闭后 ended_at 应已结算且不早于 started_at: ended_at=%d started_at=%d", endedAt, startedAt)
	}
	days, err = svc.DayTotals(ctx, "", "")
	if err != nil {
		t.Fatalf("关闭后读取每日时长失败: %v", err)
	}
	if got, want := runtimeDaySum(days), endedAt-startedAt; got != want {
		t.Errorf("关闭后总时长 %d 应等于 ended_at-started_at=%d", got, want)
	}

	// 重复关闭幂等
	if err := svc.ServiceShutdown(ctx, application.ServiceOptions{}); err != nil {
		t.Fatalf("重复关闭失败: %v", err)
	}
	rows = runtimeSessionRows(t, db)
	if int64Of(rows[0]["ended_at"]) != endedAt {
		t.Errorf("重复关闭不应改写 ended_at: %d vs %d", int64Of(rows[0]["ended_at"]), endedAt)
	}
}

func TestServiceStartupIdempotentAndClosesStale(t *testing.T) {
	svc, db := newTestRuntimeService(t, 20*time.Millisecond)
	ctx := context.Background()

	// 模拟上次进程异常退出留下的未结束会话
	staleStart := time.Now().Add(-time.Hour)
	if _, err := db.StartAppRuntimeSession(ctx, staleStart); err != nil {
		t.Fatalf("预置过期会话失败: %v", err)
	}

	if err := svc.ServiceStartup(ctx, application.ServiceOptions{}); err != nil {
		t.Fatalf("第一次启动失败: %v", err)
	}
	rows := runtimeSessionRows(t, db)
	if len(rows) != 2 {
		t.Fatalf("应有关闭的旧会话 + 新会话共 2 条，实际 %d", len(rows))
	}
	if got := int64Of(rows[0]["ended_at"]); got <= 0 {
		t.Errorf("过期会话应被关闭，实际 ended_at=%d", got)
	}
	if got := int64Of(rows[1]["ended_at"]); got != 0 {
		t.Errorf("新会话应为进行中，实际 ended_at=%d", got)
	}
	firstID := int64Of(rows[1]["id"])

	// 重复启动：先结算旧会话再开新会话，仍只有一个进行中会话
	if err := svc.ServiceStartup(ctx, application.ServiceOptions{}); err != nil {
		t.Fatalf("重复启动失败: %v", err)
	}
	rows = runtimeSessionRows(t, db)
	if len(rows) != 3 {
		t.Fatalf("重复启动后应有 3 条会话，实际 %d", len(rows))
	}
	openCount := 0
	for _, row := range rows {
		if int64Of(row["ended_at"]) == 0 {
			openCount++
		}
	}
	if openCount != 1 {
		t.Fatalf("任意时刻只应有 1 条进行中会话，实际 %d", openCount)
	}
	if got := int64Of(rows[1]["ended_at"]); got <= 0 || int64Of(rows[1]["id"]) != firstID {
		t.Errorf("重复启动应结算上一次服务启动的会话: %+v", rows[1])
	}

	if err := svc.ServiceShutdown(ctx, application.ServiceOptions{}); err != nil {
		t.Fatalf("关闭服务失败: %v", err)
	}
	rows = runtimeSessionRows(t, db)
	for _, row := range rows {
		if int64Of(row["ended_at"]) <= 0 {
			t.Errorf("关闭后不应有未结束会话: %+v", row)
		}
	}
	svc.mu.Lock()
	stopChNil := svc.stopCh == nil
	sessionCleared := svc.sessionID == 0
	svc.mu.Unlock()
	if !stopChNil || !sessionCleared {
		t.Errorf("关闭后应清理心跳状态: stopChNil=%v sessionCleared=%v", stopChNil, sessionCleared)
	}
}

func TestServiceNilAndEmptyDB(t *testing.T) {
	ctx := context.Background()

	empty := &AppRuntimeService{}
	if err := empty.ServiceStartup(ctx, application.ServiceOptions{}); err != nil {
		t.Fatalf("无数据库时启动应返回 nil: %v", err)
	}
	days, err := empty.DayTotals(ctx, "", "")
	if err != nil || len(days) != 0 {
		t.Fatalf("无数据库时 DayTotals 应返回空结果: days=%+v err=%v", days, err)
	}
	if err := empty.ServiceShutdown(ctx, application.ServiceOptions{}); err != nil {
		t.Fatalf("无数据库时关闭应返回 nil: %v", err)
	}

	var nilSvc *AppRuntimeService
	if err := nilSvc.ServiceStartup(ctx, application.ServiceOptions{}); err != nil {
		t.Fatalf("nil 服务启动应返回 nil: %v", err)
	}
	if err := nilSvc.ServiceShutdown(ctx, application.ServiceOptions{}); err != nil {
		t.Fatalf("nil 服务关闭应返回 nil: %v", err)
	}
	if days, err := nilSvc.DayTotals(ctx, "", ""); err != nil || len(days) != 0 {
		t.Fatalf("nil 服务 DayTotals 应返回空结果: days=%+v err=%v", days, err)
	}
}

func TestServiceDayTotalsReusesDBQuery(t *testing.T) {
	svc, db := newTestRuntimeService(t, time.Second)
	ctx := context.Background()

	start := time.Date(2026, 6, 1, 8, 0, 0, 0, time.Local)
	end := time.Date(2026, 6, 1, 8, 30, 0, 0, time.Local)
	id, err := db.StartAppRuntimeSession(ctx, start)
	if err != nil {
		t.Fatalf("开启会话失败: %v", err)
	}
	if err := db.EndAppRuntimeSession(ctx, id, end); err != nil {
		t.Fatalf("结算会话失败: %v", err)
	}

	days, err := svc.DayTotals(ctx, "2026-06-01", "2026-06-01")
	if err != nil {
		t.Fatalf("读取每日时长失败: %v", err)
	}
	if len(days) != 1 || days[0].Day != "2026-06-01" || days[0].Seconds != 1800 {
		t.Fatalf("服务层应透传数据库按天结果，实际 %+v", days)
	}

	if _, err := svc.DayTotals(ctx, "bad-date", ""); err == nil {
		t.Fatal("无效日期应返回错误")
	}
}

func int64Of(v interface{}) int64 {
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
