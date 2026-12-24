// internal/database/app_runtime.go
//
// 应用自身运行时长的持久化层：app_runtime_sessions 表（一次应用启动一行）与按天汇总查询。
// 表惰性创建（与 internal/database/library_repo.go 的 ensureLibraryTables 同一约定）；
// 会话生命周期编排见 internal/service/appruntime/app_runtime_service.go。

package database

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// AppRuntimeDay 是某一天的 SilverRoom 运行秒数。
type AppRuntimeDay struct {
	Day     string `json:"day"`
	Seconds int64  `json:"seconds"`
}

// appRuntimeSession 是查询回读的一行会话时间戳（unix 秒）。
type appRuntimeSession struct {
	StartedAt   int64
	EndedAt     int64
	HeartbeatAt int64
}

// ensureAppRuntimeTable 惰性建表（幂等）。
func (s *SQLiteService) ensureAppRuntimeTable(ctx context.Context) error {
	if s == nil || s.DB == nil {
		return fmt.Errorf("数据库未就绪")
	}
	return s.Execute(ctx, `CREATE TABLE IF NOT EXISTS app_runtime_sessions (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		started_at INTEGER NOT NULL,
		ended_at INTEGER NOT NULL DEFAULT 0,
		heartbeat_at INTEGER NOT NULL
	)`)
}

// CloseStaleAppRuntimeSessions 结算所有未结束会话（ended_at=0）：按 heartbeat_at 结束，
// heartbeat_at 早于 started_at 时按 started_at 结束。
func (s *SQLiteService) CloseStaleAppRuntimeSessions(ctx context.Context) error {
	if err := s.ensureAppRuntimeTable(ctx); err != nil {
		return err
	}
	if err := s.Execute(ctx, `UPDATE app_runtime_sessions
		SET ended_at = CASE WHEN heartbeat_at < started_at THEN started_at ELSE heartbeat_at END
		WHERE ended_at = 0`); err != nil {
		return fmt.Errorf("关闭过期的应用运行会话失败: %w", err)
	}
	return nil
}

// StartAppRuntimeSession 插入一段进行中的会话（heartbeat_at 初始化为 startedAt），返回会话编号。
func (s *SQLiteService) StartAppRuntimeSession(ctx context.Context, startedAt time.Time) (int64, error) {
	if err := s.ensureAppRuntimeTable(ctx); err != nil {
		return 0, err
	}
	ts := startedAt.Unix()
	if err := s.Execute(ctx,
		`INSERT INTO app_runtime_sessions (started_at, ended_at, heartbeat_at) VALUES (?, 0, ?)`,
		ts, ts); err != nil {
		return 0, fmt.Errorf("创建应用运行会话失败: %w", err)
	}
	row, err := s.QueryRow(ctx, `SELECT id FROM app_runtime_sessions WHERE rowid = last_insert_rowid()`)
	if err != nil {
		return 0, fmt.Errorf("读取应用运行会话编号失败: %w", err)
	}
	return intOf(row["id"]), nil
}

// TouchAppRuntimeSession 刷新进行中会话的心跳时间；已结束的会话不更新。
func (s *SQLiteService) TouchAppRuntimeSession(ctx context.Context, id int64, at time.Time) error {
	if err := s.ensureAppRuntimeTable(ctx); err != nil {
		return err
	}
	if err := s.Execute(ctx,
		`UPDATE app_runtime_sessions SET heartbeat_at = ? WHERE id = ? AND ended_at = 0`,
		at.Unix(), id); err != nil {
		return fmt.Errorf("更新应用运行心跳失败: %w", err)
	}
	return nil
}

// EndAppRuntimeSession 结算会话：ended_at 取 at 与 started_at 的较大值；已结束的会话不覆盖。
func (s *SQLiteService) EndAppRuntimeSession(ctx context.Context, id int64, at time.Time) error {
	if err := s.ensureAppRuntimeTable(ctx); err != nil {
		return err
	}
	ts := at.Unix()
	if err := s.Execute(ctx, `UPDATE app_runtime_sessions
		SET ended_at = CASE WHEN ? < started_at THEN started_at ELSE ? END
		WHERE id = ? AND ended_at = 0`, ts, ts, id); err != nil {
		return fmt.Errorf("结算应用运行会话失败: %w", err)
	}
	return nil
}

// ListAppRuntimeDays 返回 [from, to] 内每天的应用运行秒数（按 day 升序，只含有秒数的天）。
// from / to 是本地日期 YYYY-MM-DD，闭区间，空串表示该侧不限；日期无效返回错误。
// 每个会话按本地日历日切分；未结束会话以 heartbeat_at 为终点，早于起点时按起点算。
func (s *SQLiteService) ListAppRuntimeDays(ctx context.Context, from, to string) ([]AppRuntimeDay, error) {
	fromDay, err := normalizeRuntimeDay(from)
	if err != nil {
		return nil, err
	}
	toDay, err := normalizeRuntimeDay(to)
	if err != nil {
		return nil, err
	}
	if fromDay != "" && toDay != "" && fromDay > toDay {
		return []AppRuntimeDay{}, nil
	}
	if s == nil || s.DB == nil {
		return []AppRuntimeDay{}, nil
	}
	if err := s.ensureAppRuntimeTable(ctx); err != nil {
		return nil, err
	}

	rows, err := s.Query(ctx,
		`SELECT started_at, ended_at, heartbeat_at FROM app_runtime_sessions ORDER BY started_at ASC`)
	if err != nil {
		return nil, fmt.Errorf("读取应用运行会话失败: %w", err)
	}

	totals := make(map[string]int64, len(rows))
	for _, row := range rows {
		sess := appRuntimeSession{
			StartedAt:   intOf(row["started_at"]),
			EndedAt:     intOf(row["ended_at"]),
			HeartbeatAt: intOf(row["heartbeat_at"]),
		}
		for day, seconds := range splitRuntimeSeconds(sess) {
			if fromDay != "" && day < fromDay {
				continue
			}
			if toDay != "" && day > toDay {
				continue
			}
			totals[day] += seconds
		}
	}

	days := make([]string, 0, len(totals))
	for day, seconds := range totals {
		if seconds > 0 {
			days = append(days, day)
		}
	}
	sort.Strings(days)

	out := make([]AppRuntimeDay, 0, len(days))
	for _, day := range days {
		out = append(out, AppRuntimeDay{Day: day, Seconds: totals[day]})
	}
	return out, nil
}

// normalizeRuntimeDay 校验并归一化本地日期文本（空串原样返回）。
func normalizeRuntimeDay(day string) (string, error) {
	day = strings.TrimSpace(day)
	if day == "" {
		return "", nil
	}
	t, err := time.ParseInLocation("2006-01-02", day, time.Local)
	if err != nil {
		return "", fmt.Errorf("日期格式无效（应为 YYYY-MM-DD）: %s", day)
	}
	return t.Format("2006-01-02"), nil
}

// splitRuntimeSeconds 把一次会话按本地日历日切分成 date → 秒数。
// 终点（ended_at 或 heartbeat_at）早于起点时按起点算，不产生负时长。
func splitRuntimeSeconds(sess appRuntimeSession) map[string]int64 {
	endUnix := sess.EndedAt
	if endUnix <= 0 {
		endUnix = sess.HeartbeatAt
	}
	if endUnix < sess.StartedAt {
		endUnix = sess.StartedAt
	}
	start := time.Unix(sess.StartedAt, 0).In(time.Local)
	end := time.Unix(endUnix, 0).In(time.Local)
	if !end.After(start) {
		return nil
	}

	out := make(map[string]int64, 2)
	cursor := start
	for cursor.Before(end) {
		midnight := time.Date(cursor.Year(), cursor.Month(), cursor.Day(), 0, 0, 0, 0, time.Local).AddDate(0, 0, 1)
		segmentEnd := end
		if midnight.Before(end) {
			segmentEnd = midnight
		}
		seconds := int64(math.Round(segmentEnd.Sub(cursor).Seconds()))
		if seconds > 0 {
			out[cursor.Format("2006-01-02")] += seconds
		}
		if !segmentEnd.After(cursor) {
			break
		}
		cursor = segmentEnd
	}
	return out
}
